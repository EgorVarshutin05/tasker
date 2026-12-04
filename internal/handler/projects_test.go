package handler_test

import (
	"example.com/tasks/internal/model"
	"example.com/tasks/internal/testutil"
	"testing"
)

func TestI157EmptyProjects(t *testing.T) {
	a := setup(t)
	w := a.req(t, "GET", "/api/projects", a.owner, nil, 200)
	_ = w
	v := decode[[]model.Project](t, w)
	if v == nil || len(v) != 0 {
		t.Fatal(v)
	}
}

func TestI158CreateProject(t *testing.T) {
	a := setup(t)
	w := a.req(t, "POST", "/api/projects", a.owner, map[string]string{"name": "  Запуск  "}, 201)
	_ = w
	v := decode[model.Project](t, w)
	if v.ID != 1 || v.Name != "Запуск" || v.Role != "owner" {
		t.Fatal(v)
	}
	if testutil.Scalar(t, a.db, "SELECT count(*) FROM members WHERE project_id=1 AND user_id=1 AND role='owner'") != 1 {
		t.Fatal("owner missing")
	}
}

func TestI159OwnProjects(t *testing.T) {
	a := setup(t)
	project(t, a)
	w := a.req(t, "GET", "/api/projects", a.owner, nil, 200)
	_ = w
	v := decode[[]model.Project](t, w)
	if len(v) != 1 || v[0].Role != "owner" {
		t.Fatal(v)
	}
}

func TestI160ForeignProjects(t *testing.T) {
	a := setup(t)
	project(t, a)
	w := a.req(t, "GET", "/api/projects", a.other, nil, 200)
	_ = w
	v := decode[[]model.Project](t, w)
	if len(v) != 0 {
		t.Fatal(v)
	}
}

func TestI161BlankProject(t *testing.T) {
	a := setup(t)
	w := a.req(t, "POST", "/api/projects", a.owner, map[string]string{"name": " "}, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "validation" {
		t.Fatal(errBody)
	}
}

func TestI162ReadMembers(t *testing.T) {
	a := setup(t)
	project(t, a)
	w := a.req(t, "GET", "/api/projects/1/members", a.member, nil, 200)
	_ = w
	v := decode[[]model.Member](t, w)
	if len(v) != 2 || v[0].Role != "owner" || v[1].Role != "member" {
		t.Fatal(v)
	}
}

func TestI163ForeignMembers(t *testing.T) {
	a := setup(t)
	project(t, a)
	w := a.req(t, "GET", "/api/projects/1/members", a.other, nil, 404)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "not_found" {
		t.Fatal(errBody)
	}
}

func TestI164AddMember(t *testing.T) {
	a := setup(t)
	project(t, a)
	w := a.req(t, "POST", "/api/projects/1/members", a.owner, map[string]string{"email": "other@example.com"}, 204)
	_ = w
	if testutil.Scalar(t, a.db, "SELECT count(*) FROM members WHERE project_id=1 AND user_id=3 AND role='member'") != 1 {
		t.Fatal("not added")
	}
}

func TestI165AddExistingMember(t *testing.T) {
	a := setup(t)
	project(t, a)
	w := a.req(t, "POST", "/api/projects/1/members", a.owner, map[string]string{"email": "member@example.com"}, 204)
	_ = w
	if testutil.Scalar(t, a.db, "SELECT count(*) FROM members WHERE project_id=1") != 2 {
		t.Fatal("duplicate member")
	}
}

func TestI166MemberCannotAdd(t *testing.T) {
	a := setup(t)
	project(t, a)
	w := a.req(t, "POST", "/api/projects/1/members", a.member, map[string]string{"email": "other@example.com"}, 403)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "forbidden" {
		t.Fatal(errBody)
	}
}

func TestI167MissingEmail(t *testing.T) {
	a := setup(t)
	project(t, a)
	w := a.req(t, "POST", "/api/projects/1/members", a.owner, map[string]string{"email": "missing@example.com"}, 404)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "not_found" {
		t.Fatal(errBody)
	}
}

func TestI168DeleteOwner(t *testing.T) {
	a := setup(t)
	project(t, a)
	w := a.req(t, "DELETE", "/api/projects/1/members/1", a.owner, nil, 403)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "forbidden" {
		t.Fatal(errBody)
	}
}

func TestI169DeleteMissingMember(t *testing.T) {
	a := setup(t)
	project(t, a)
	w := a.req(t, "DELETE", "/api/projects/1/members/999", a.owner, nil, 404)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "not_found" {
		t.Fatal(errBody)
	}
}

func TestI170MemberCannotDelete(t *testing.T) {
	a := setup(t)
	project(t, a)
	w := a.req(t, "DELETE", "/api/projects/1/members/2", a.member, nil, 403)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "forbidden" {
		t.Fatal(errBody)
	}
}

func TestI171DeleteMember(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	comment(t, a)
	w := a.req(t, "DELETE", "/api/projects/1/members/2", a.owner, nil, 204)
	_ = w
	if testutil.Scalar(t, a.db, "SELECT count(*) FROM members WHERE project_id=1 AND user_id=2") != 0 || testutil.Scalar(t, a.db, "SELECT count(*) FROM tasks WHERE id=1 AND assignee_id IS NULL") != 1 || testutil.Scalar(t, a.db, "SELECT count(*) FROM comments WHERE author_id=2") != 1 {
		t.Fatal("removal contract")
	}
}
