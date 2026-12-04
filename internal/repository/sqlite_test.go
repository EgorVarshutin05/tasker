package repository_test

import (
	"context"
	"database/sql"
	"example.com/tasks/internal/model"
	"example.com/tasks/internal/repository"
	"example.com/tasks/internal/service"
	"example.com/tasks/internal/testutil"
	"path/filepath"
	"sync"
	"testing"
)

func legacyPath(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "old.db")
	db, e := sql.Open("sqlite3", p)
	if e != nil {
		t.Fatal(e)
	}
	testutil.Exec(t, db, "CREATE TABLE tasks(id INTEGER PRIMARY KEY AUTOINCREMENT,title TEXT NOT NULL,done INTEGER NOT NULL); INSERT INTO tasks VALUES(3,'Прежняя',1); INSERT INTO tasks VALUES(10,'Удалённая',0); DELETE FROM tasks WHERE id=10")
	db.Close()
	return p
}
func migrated(t *testing.T) (*sql.DB, *service.Service) {
	t.Helper()
	db, e := repository.Open(legacyPath(t))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	return db, service.New(repository.New(db))
}
func TestI001MigrateFields(t *testing.T) {
	p := legacyPath(t)
	db, e := repository.Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	var title, status string
	if e = db.QueryRow("SELECT title,status FROM tasks WHERE id=3").Scan(&title, &status); e != nil {
		t.Fatal(e)
	}
	if title != "Прежняя" || status != "done" || testutil.Scalar(t, db, "PRAGMA user_version") != 1 {
		t.Fatal("migration fields")
	}
}

func TestI002MigrateSequence(t *testing.T) {
	p := legacyPath(t)
	db, e := repository.Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if testutil.Scalar(t, db, "SELECT seq FROM sqlite_sequence WHERE name='tasks'") != 10 {
		t.Fatal("sequence reset")
	}
}

func TestI003ReopenSchema(t *testing.T) {
	db, s := migrated(t)
	_ = s
	p := ""
	if e := db.QueryRow("SELECT file FROM pragma_database_list WHERE name='main'").Scan(&p); e != nil {
		t.Fatal(e)
	}
	db.Close()
	again, e := repository.Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer again.Close()
	if testutil.Scalar(t, again, "SELECT count(*) FROM tasks") != 1 || testutil.Scalar(t, again, "PRAGMA user_version") != 1 {
		t.Fatal("schema repeated")
	}
}

func TestI004FirstOwner(t *testing.T) {
	db, s := migrated(t)
	u, e := s.Register(context.Background(), "Анна", "anna@example.com", "password1234")
	if e != nil {
		t.Fatal(e)
	}
	if testutil.Scalar(t, db, "SELECT count(*) FROM tasks WHERE id=3 AND owner_id=?", u.ID) != 1 {
		t.Fatal("owner not assigned")
	}
}

func TestI005SecondOwner(t *testing.T) {
	db, s := migrated(t)
	testutil.Account(t, db, 1, "owner@example.com", "Владелец")
	testutil.Exec(t, db, "UPDATE tasks SET owner_id=1 WHERE id=3")
	u, e := s.Register(context.Background(), "Коллега", "other@example.com", "password1234")
	if e != nil {
		t.Fatal(e)
	}
	if testutil.Scalar(t, db, "SELECT owner_id FROM tasks WHERE id=3") != 1 || testutil.Scalar(t, db, "SELECT count(*) FROM tasks WHERE owner_id=?", u.ID) != 0 {
		t.Fatal("ownership changed")
	}
}

func TestI006Rollback(t *testing.T) {
	db, _ := testutil.Fixture(t)
	r := repository.New(db)
	e := r.Within(context.Background(), func(u service.Unit) error {
		if _, e := u.AddUser(model.User{Name: "a", Email: "a@b.com", PasswordHash: []byte("hash")}); e != nil {
			return e
		}
		return model.ErrInput
	})
	if e != model.ErrInput || testutil.Scalar(t, db, "SELECT count(*) FROM users") != 0 {
		t.Fatal("transaction committed")
	}
}

func TestI007ForeignKey(t *testing.T) {
	db, _ := testutil.Fixture(t)
	if _, e := db.Exec("INSERT INTO members VALUES(1,1,'member')"); e == nil {
		t.Fatal("foreign key accepted")
	}
}

func TestI008ForeignKeysEnabled(t *testing.T) {
	db, _ := testutil.Fixture(t)
	if n := testutil.Scalar(t, db, "PRAGMA foreign_keys"); n != 1 {
		t.Fatal(n)
	}
}

func TestI009ClosedTransaction(t *testing.T) {
	db, _ := testutil.Fixture(t)
	r := repository.New(db)
	db.Close()
	if e := r.Within(context.Background(), func(service.Unit) error { return nil }); e == nil {
		t.Fatal("closed database accepted")
	}
}

func TestI010FutureSchema(t *testing.T) {
	p := filepath.Join(t.TempDir(), "future.db")
	db, e := sql.Open("sqlite3", p)
	if e != nil {
		t.Fatal(e)
	}
	testutil.Exec(t, db, "PRAGMA user_version=9")
	db.Close()
	if db, e := repository.Open(p); e == nil {
		db.Close()
		t.Fatal("future schema accepted")
	}
}

func TestI011ConcurrentIDs(t *testing.T) {
	db, _ := testutil.Fixture(t)
	testutil.Account(t, db, 1, "owner@example.com", "Владелец")
	s := service.New(repository.New(db))
	var wg sync.WaitGroup
	results := make(chan model.Task, 12)
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := s.SaveTask(context.Background(), 1, 0, model.TaskInput{Title: "Parallel"})
			results <- v
			errs <- e
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	ids := map[int64]bool{}
	for v := range results {
		if ids[v.ID] {
			t.Fatal("duplicate ID")
		}
		ids[v.ID] = true
	}
	if len(ids) != 12 || testutil.Scalar(t, db, "SELECT count(*) FROM tasks") != 12 {
		t.Fatal("lost row")
	}
}

func TestI012RemovalRollback(t *testing.T) {
	db, _ := testutil.Fixture(t)
	testutil.Account(t, db, 1, "owner@example.com", "Владелец")
	testutil.Account(t, db, 2, "member@example.com", "Участник")
	testutil.Exec(t, db, `INSERT INTO projects VALUES(1,'Запуск',1);INSERT INTO members VALUES(1,1,'owner'),(1,2,'member');INSERT INTO tasks(owner_id,project_id,assignee_id,title,created_at,updated_at) VALUES(1,1,2,'Общая','2026-12-01T10:00:00Z','2026-12-01T10:00:00Z');CREATE TRIGGER reject_member BEFORE DELETE ON members BEGIN SELECT RAISE(ABORT,'test failure');END;`)
	s := service.New(repository.New(db))
	if e := s.RemoveMember(context.Background(), 1, 1, 2); e == nil {
		t.Fatal("trigger ignored")
	}
	if testutil.Scalar(t, db, "SELECT assignee_id FROM tasks WHERE id=1") != 2 || testutil.Scalar(t, db, "SELECT count(*) FROM members WHERE user_id=2") != 1 {
		t.Fatal("partial write")
	}
}
