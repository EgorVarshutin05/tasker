package handler_test

import (
	"example.com/tasks/internal/model"
	"example.com/tasks/internal/testutil"
	"testing"
)

func TestI100CreatePersonal(t *testing.T) {
	a := setup(t)
	w := a.req(t, "POST", "/api/tasks", a.owner, model.TaskInput{Title: "  Отчёт  ", Description: "Детали", Priority: "high", DueDate: "2027-01-15"}, 201)
	_ = w
	v := decode[model.Task](t, w)
	if v.ID != 1 || v.OwnerID != 1 || v.Title != "Отчёт" || v.Status != "new" || v.CreatedAt == "" || v.ProjectID != nil {
		t.Fatalf("%+v", v)
	}
	if testutil.Scalar(t, a.db, "SELECT count(*) FROM tasks WHERE id=1 AND title=?", v.Title) != 1 {
		t.Fatal("not saved")
	}
}

func TestI101GetPersonal(t *testing.T) {
	a := setup(t)
	privateTask(t, a)
	w := a.req(t, "GET", "/api/tasks/1", a.owner, nil, 200)
	_ = w
	v := decode[model.Task](t, w)
	if v.ID != 1 || v.Title != "Отчёт" {
		t.Fatal(v)
	}
}

func TestI102ForeignGET(t *testing.T) {
	a := setup(t)
	privateTask(t, a)
	w := a.req(t, "GET", "/api/tasks/1", a.other, nil, 404)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "not_found" {
		t.Fatal(errBody)
	}
}

func TestI103ForeignPUT(t *testing.T) {
	a := setup(t)
	privateTask(t, a)
	w := a.req(t, "PUT", "/api/tasks/1", a.other, newTaskInput(), 404)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "not_found" {
		t.Fatal(errBody)
	}
}

func TestI104ForeignDELETE(t *testing.T) {
	a := setup(t)
	privateTask(t, a)
	w := a.req(t, "DELETE", "/api/tasks/1", a.other, nil, 404)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "not_found" {
		t.Fatal(errBody)
	}
}

func TestI105EmptyList(t *testing.T) {
	a := setup(t)
	w := a.req(t, "GET", "/api/tasks", a.owner, nil, 200)
	_ = w
	v := decode[model.TaskPage](t, w)
	if v.Total != 0 || v.Items == nil || len(v.Items) != 0 {
		t.Fatal(v)
	}
}

func TestI106PrivateListIsolation(t *testing.T) {
	a := setup(t)
	privateTask(t, a)
	w := a.req(t, "GET", "/api/tasks", a.other, nil, 200)
	_ = w
	v := decode[model.TaskPage](t, w)
	if v.Total != 0 || len(v.Items) != 0 {
		t.Fatal(v)
	}
}

func TestI107UpdateInProgress(t *testing.T) {
	a := setup(t)
	privateTask(t, a)
	w := a.req(t, "PUT", "/api/tasks/1", a.owner, model.TaskInput{Title: "Изменена", Status: "in_progress", Priority: "high"}, 200)
	_ = w
	v := decode[model.Task](t, w)
	if v.Status != "in_progress" || v.CreatedAt != "2026-12-01T10:00:00.000000000Z" || v.UpdatedAt == v.CreatedAt {
		t.Fatal(v)
	}
}

func TestI108UpdateDone(t *testing.T) {
	a := setup(t)
	privateTask(t, a)
	w := a.req(t, "PUT", "/api/tasks/1", a.owner, model.TaskInput{Title: "Изменена", Status: "done", Priority: "high"}, 200)
	_ = w
	v := decode[model.Task](t, w)
	if v.Status != "done" || v.CreatedAt != "2026-12-01T10:00:00.000000000Z" || v.UpdatedAt == v.CreatedAt {
		t.Fatal(v)
	}
}

func TestI109UpdateNew(t *testing.T) {
	a := setup(t)
	privateTask(t, a)
	w := a.req(t, "PUT", "/api/tasks/1", a.owner, model.TaskInput{Title: "Изменена", Status: "new", Priority: "high"}, 200)
	_ = w
	v := decode[model.Task](t, w)
	if v.Status != "new" || v.CreatedAt != "2026-12-01T10:00:00.000000000Z" || v.UpdatedAt == v.CreatedAt {
		t.Fatal(v)
	}
}

func TestI110ReopenDone(t *testing.T) {
	a := setup(t)
	privateTask(t, a)
	testutil.Exec(t, a.db, "UPDATE tasks SET status='done' WHERE id=1")
	w := a.req(t, "PUT", "/api/tasks/1", a.owner, newTaskInput(), 200)
	_ = w
	v := decode[model.Task](t, w)
	if v.Status != "new" {
		t.Fatal(v)
	}
}

func TestI111DeletePersonal(t *testing.T) {
	a := setup(t)
	privateTask(t, a)
	w := a.req(t, "DELETE", "/api/tasks/1", a.owner, nil, 204)
	_ = w
	if testutil.Scalar(t, a.db, "SELECT count(*) FROM tasks WHERE id=1") != 0 {
		t.Fatal("row remains")
	}
}

func TestI112MissingGet(t *testing.T) {
	a := setup(t)
	w := a.req(t, "GET", "/api/tasks/999", a.owner, nil, 404)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "not_found" {
		t.Fatal(errBody)
	}
}

func TestI113MissingDelete(t *testing.T) {
	a := setup(t)
	w := a.req(t, "DELETE", "/api/tasks/999", a.owner, nil, 404)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "not_found" {
		t.Fatal(errBody)
	}
}

func TestI114AssigneeSelf(t *testing.T) {
	a := setup(t)
	w := a.req(t, "POST", "/api/tasks", a.owner, model.TaskInput{Title: "Моя", AssigneeID: ref(1)}, 201)
	_ = w
	v := decode[model.Task](t, w)
	if v.AssigneeID == nil || *v.AssigneeID != 1 {
		t.Fatal(v)
	}
}

func TestI115AssigneeStranger(t *testing.T) {
	a := setup(t)
	w := a.req(t, "POST", "/api/tasks", a.owner, model.TaskInput{Title: "Моя", AssigneeID: ref(3)}, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "validation" {
		t.Fatal(errBody)
	}
}

func TestI116MoveForbidden(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	w := a.req(t, "PUT", "/api/tasks/1", a.owner, newTaskInput(), 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "validation" {
		t.Fatal(errBody)
	}
}

func TestI117CreateShared(t *testing.T) {
	a := setup(t)
	project(t, a)
	w := a.req(t, "POST", "/api/tasks", a.member, model.TaskInput{Title: "Общая", ProjectID: ref(1), AssigneeID: ref(2)}, 201)
	_ = w
	v := decode[model.Task](t, w)
	if v.ProjectID == nil || *v.ProjectID != 1 || v.OwnerID != 2 || v.AssigneeID == nil || *v.AssigneeID != 2 {
		t.Fatal(v)
	}
}

func TestI118SharedGetOwner(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	w := a.req(t, "GET", "/api/tasks/1", a.owner, nil, 200)
	_ = w
	v := decode[model.Task](t, w)
	if v.ID != 1 {
		t.Fatal(v)
	}
}

func TestI119SharedPutOwner(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	w := a.req(t, "PUT", "/api/tasks/1", a.owner, model.TaskInput{Title: "Готово", Status: "done", ProjectID: ref(1), AssigneeID: ref(2)}, 200)
	_ = w
	v := decode[model.Task](t, w)
	if v.Status != "done" || v.Title != "Готово" {
		t.Fatal(v)
	}
}

func TestI120SharedDeleteOwner(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	w := a.req(t, "DELETE", "/api/tasks/1", a.owner, nil, 204)
	_ = w
	if testutil.Scalar(t, a.db, "SELECT count(*) FROM tasks") != 0 {
		t.Fatal("row remains")
	}
}

func TestI121SharedGetMember(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	w := a.req(t, "GET", "/api/tasks/1", a.member, nil, 200)
	_ = w
	v := decode[model.Task](t, w)
	if v.ID != 1 {
		t.Fatal(v)
	}
}

func TestI122SharedPutMember(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	w := a.req(t, "PUT", "/api/tasks/1", a.member, model.TaskInput{Title: "Готово", Status: "done", ProjectID: ref(1), AssigneeID: ref(2)}, 200)
	_ = w
	v := decode[model.Task](t, w)
	if v.Status != "done" || v.Title != "Готово" {
		t.Fatal(v)
	}
}

func TestI123SharedDeleteMember(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	w := a.req(t, "DELETE", "/api/tasks/1", a.member, nil, 204)
	_ = w
	if testutil.Scalar(t, a.db, "SELECT count(*) FROM tasks") != 0 {
		t.Fatal("row remains")
	}
}

func TestI124SharedForeignGET(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	w := a.req(t, "GET", "/api/tasks/1", a.other, nil, 404)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "not_found" {
		t.Fatal(errBody)
	}
}

func TestI125SharedForeignPUT(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	w := a.req(t, "PUT", "/api/tasks/1", a.other, model.TaskInput{Title: "a", ProjectID: ref(1)}, 404)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "not_found" {
		t.Fatal(errBody)
	}
}

func TestI126SharedForeignDELETE(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	w := a.req(t, "DELETE", "/api/tasks/1", a.other, nil, 404)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "not_found" {
		t.Fatal(errBody)
	}
}

func TestI127WrongSharedAssignee(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	w := a.req(t, "PUT", "/api/tasks/1", a.owner, model.TaskInput{Title: "a", ProjectID: ref(1), AssigneeID: ref(3)}, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "validation" {
		t.Fatal(errBody)
	}
}

func TestI128SecondPage(t *testing.T) {
	a := setup(t)
	filterTasks(t, a)
	w := a.req(t, "GET", "/api/tasks?limit=2&page=2&sort=id&direction=asc", a.owner, nil, 200)
	_ = w
	v := decode[model.TaskPage](t, w)
	if len(v.Items) != 2 || v.Total != 5 {
		t.Fatal(v)
	}
	if v.Items[0].Title != "Task 2" {
		t.Fatal(v.Items)
	}
}

func TestI129LiteralSearch(t *testing.T) {
	a := setup(t)
	filterTasks(t, a)
	w := a.req(t, "GET", "/api/tasks?q=100%25_", a.owner, nil, 200)
	_ = w
	v := decode[model.TaskPage](t, w)
	if len(v.Items) != 5 || v.Total != 5 {
		t.Fatal(v)
	}
}

func TestI130HighPriority(t *testing.T) {
	a := setup(t)
	filterTasks(t, a)
	w := a.req(t, "GET", "/api/tasks?priority=high", a.owner, nil, 200)
	_ = w
	v := decode[model.TaskPage](t, w)
	if len(v.Items) != 2 || v.Total != 2 {
		t.Fatal(v)
	}
}

func TestI131DueRange(t *testing.T) {
	a := setup(t)
	filterTasks(t, a)
	w := a.req(t, "GET", "/api/tasks?due_after=2027-01-02&due_before=2027-01-04", a.owner, nil, 200)
	_ = w
	v := decode[model.TaskPage](t, w)
	if len(v.Items) != 3 || v.Total != 3 {
		t.Fatal(v)
	}
}

func TestI132AbsentQuery(t *testing.T) {
	a := setup(t)
	filterTasks(t, a)
	w := a.req(t, "GET", "/api/tasks?q=absent", a.owner, nil, 200)
	_ = w
	v := decode[model.TaskPage](t, w)
	if len(v.Items) != 0 || v.Total != 0 {
		t.Fatal(v)
	}
}

func TestI133BeyondLastPage(t *testing.T) {
	a := setup(t)
	filterTasks(t, a)
	w := a.req(t, "GET", "/api/tasks?page=10", a.owner, nil, 200)
	_ = w
	v := decode[model.TaskPage](t, w)
	if len(v.Items) != 0 || v.Total != 5 {
		t.Fatal(v)
	}
}

func TestI134DoneFilter(t *testing.T) {
	a := setup(t)
	filterTasks(t, a)
	w := a.req(t, "GET", "/api/tasks?status=done", a.owner, nil, 200)
	_ = w
	v := decode[model.TaskPage](t, w)
	if len(v.Items) != 0 || v.Total != 0 {
		t.Fatal(v)
	}
}

func TestI135PersonalFilter(t *testing.T) {
	a := setup(t)
	filterTasks(t, a)
	w := a.req(t, "GET", "/api/tasks?project_id=personal", a.owner, nil, 200)
	_ = w
	v := decode[model.TaskPage](t, w)
	if len(v.Items) != 5 || v.Total != 5 {
		t.Fatal(v)
	}
}

func TestI136PrioritySort(t *testing.T) {
	a := setup(t)
	filterTasks(t, a)
	w := a.req(t, "GET", "/api/tasks?sort=priority&direction=desc", a.owner, nil, 200)
	_ = w
	v := decode[model.TaskPage](t, w)
	if len(v.Items) != 5 || v.Total != 5 {
		t.Fatal(v)
	}
	if v.Items[0].Title != "Task 3" {
		t.Fatal(v.Items)
	}
}

func TestI137DueSort(t *testing.T) {
	a := setup(t)
	filterTasks(t, a)
	w := a.req(t, "GET", "/api/tasks?sort=due_date&direction=asc", a.owner, nil, 200)
	_ = w
	v := decode[model.TaskPage](t, w)
	if len(v.Items) != 5 || v.Total != 5 {
		t.Fatal(v)
	}
	if v.Items[0].Title != "Task 0" {
		t.Fatal(v.Items)
	}
}

func TestI138UnicodeQuery(t *testing.T) {
	a := setup(t)
	privateTask(t, a)
	testutil.Exec(t, a.db, "UPDATE tasks SET title='ПрИвЕт' WHERE id=1")
	w := a.req(t, "GET", "/api/tasks?q=привет", a.owner, nil, 200)
	_ = w
	v := decode[model.TaskPage](t, w)
	if v.Total != 1 || v.Items[0].Title != "ПрИвЕт" {
		t.Fatal(v)
	}
}

func TestI139ProjectFilter(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	w := a.req(t, "GET", "/api/tasks?project_id=1", a.owner, nil, 200)
	_ = w
	v := decode[model.TaskPage](t, w)
	if v.Total != 1 {
		t.Fatal(v)
	}
}

func TestI140ForeignProjectFilter(t *testing.T) {
	a := setup(t)
	project(t, a)
	w := a.req(t, "GET", "/api/tasks?project_id=1", a.other, nil, 404)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "not_found" {
		t.Fatal(errBody)
	}
}

func TestI141QueryZeroLimit(t *testing.T) {
	a := setup(t)
	w := a.req(t, "GET", "/api/tasks?limit=0", a.owner, nil, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "validation" {
		t.Fatal(errBody)
	}
}

func TestI142QueryNegativePage(t *testing.T) {
	a := setup(t)
	w := a.req(t, "GET", "/api/tasks?page=-1", a.owner, nil, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "validation" {
		t.Fatal(errBody)
	}
}

func TestI143QueryUnknownSort(t *testing.T) {
	a := setup(t)
	w := a.req(t, "GET", "/api/tasks?sort=evil", a.owner, nil, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "validation" {
		t.Fatal(errBody)
	}
}

func TestI144QueryZeroProject(t *testing.T) {
	a := setup(t)
	w := a.req(t, "GET", "/api/tasks?project_id=0", a.owner, nil, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "validation" {
		t.Fatal(errBody)
	}
}

func TestI145QueryBadDate(t *testing.T) {
	a := setup(t)
	w := a.req(t, "GET", "/api/tasks?due_before=bad", a.owner, nil, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "validation" {
		t.Fatal(errBody)
	}
}

func TestI172RemovedMemberGET(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	testutil.Exec(t, a.db, "DELETE FROM members WHERE project_id=1 AND user_id=2")
	w := a.req(t, "GET", "/api/tasks/1", a.member, nil, 404)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "not_found" {
		t.Fatal(errBody)
	}
}

func TestI173RemovedMemberPUT(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	testutil.Exec(t, a.db, "DELETE FROM members WHERE project_id=1 AND user_id=2")
	w := a.req(t, "PUT", "/api/tasks/1", a.member, model.TaskInput{Title: "a", ProjectID: ref(1)}, 404)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "not_found" {
		t.Fatal(errBody)
	}
}

func TestI174RemovedMemberDELETE(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	testutil.Exec(t, a.db, "DELETE FROM members WHERE project_id=1 AND user_id=2")
	w := a.req(t, "DELETE", "/api/tasks/1", a.member, nil, 404)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "not_found" {
		t.Fatal(errBody)
	}
}
