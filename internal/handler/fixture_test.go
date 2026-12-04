package handler_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"example.com/tasks/internal/handler"
	"example.com/tasks/internal/model"
	"example.com/tasks/internal/repository"
	"example.com/tasks/internal/service"
	"example.com/tasks/internal/testutil"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

type app struct {
	h                    http.Handler
	db                   *sql.DB
	owner, member, other string
	svc                  *service.Service
}

func setup(t *testing.T) *app {
	t.Helper()
	db, _ := testutil.Fixture(t)
	svc := service.New(repository.New(db))
	_, o := testutil.Account(t, db, 1, "owner@example.com", "Владелец")
	_, m := testutil.Account(t, db, 2, "member@example.com", "Участник")
	_, x := testutil.Account(t, db, 3, "other@example.com", "Посторонний")
	return &app{h: handler.New(svc), db: db, owner: o, member: m, other: x, svc: svc}
}
func privateTask(t *testing.T, a *app) {
	t.Helper()
	testutil.Exec(t, a.db, `INSERT INTO tasks(id,owner_id,title,description,status,priority,due_date,created_at,updated_at) VALUES(1,1,'Отчёт','Детали','new','high','2027-01-15','2026-12-01T10:00:00.000000000Z','2026-12-01T10:00:00.000000000Z')`)
}
func project(t *testing.T, a *app) {
	t.Helper()
	testutil.Exec(t, a.db, `INSERT INTO projects VALUES(1,'Запуск',1); INSERT INTO members VALUES(1,1,'owner'),(1,2,'member')`)
}
func sharedTask(t *testing.T, a *app) {
	t.Helper()
	project(t, a)
	privateTask(t, a)
	testutil.Exec(t, a.db, "UPDATE tasks SET project_id=1,assignee_id=2 WHERE id=1")
}
func comment(t *testing.T, a *app) {
	t.Helper()
	testutil.Exec(t, a.db, `INSERT INTO comments VALUES(1,1,2,'Приступаю','2026-12-01T11:00:00Z')`)
}
func filterTasks(t *testing.T, a *app) {
	t.Helper()
	for i := 0; i < 5; i++ {
		testutil.Exec(t, a.db, `INSERT INTO tasks(owner_id,title,description,status,priority,due_date,created_at,updated_at) VALUES(1,?,'100%_ SQL','new',?,?,'2026-12-01T10:00:00Z','2026-12-01T10:00:00Z')`, fmt.Sprintf("Task %d", i), []string{"low", "high"}[i%2], fmt.Sprintf("2027-01-%02d", i+1))
	}
}
func (a *app) req(t *testing.T, method, path, cookie string, body any, status int) *httptest.ResponseRecorder {
	t.Helper()
	var data []byte
	if body != nil {
		var e error
		data, e = json.Marshal(body)
		if e != nil {
			t.Fatal(e)
		}
	}
	r := httptest.NewRequest(method, path, bytes.NewReader(data))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-CSRF-Protection", "1")
	if cookie != "" {
		r.Header.Set("Cookie", cookie)
	}
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, r)
	if w.Code != status {
		t.Fatalf("%s %s: %d want %d %s", method, path, w.Code, status, w.Body.String())
	}
	if status == 204 && w.Body.Len() != 0 {
		t.Fatal("204 has body")
	}
	return w
}
func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if e := json.Unmarshal(w.Body.Bytes(), &v); e != nil {
		t.Fatal(e)
	}
	return v
}
func newTaskInput() model.TaskInput {
	return model.TaskInput{Title: "Изменена", Description: "Детали", Status: "new", Priority: "high", DueDate: "2027-01-15"}
}
func ref(v int64) *int64 { return &v }
