package handler_test

import (
	"example.com/tasks/internal/model"
	"example.com/tasks/internal/testutil"
	"testing"
)

func TestI175EmptyComments(t *testing.T) {
	a := setup(t)
	privateTask(t, a)
	w := a.req(t, "GET", "/api/tasks/1/comments", a.owner, nil, 200)
	_ = w
	v := decode[[]model.Comment](t, w)
	if v == nil || len(v) != 0 {
		t.Fatal(v)
	}
}

func TestI176AddComment(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	w := a.req(t, "POST", "/api/tasks/1/comments", a.member, map[string]string{"body": "  Готово  "}, 201)
	_ = w
	v := decode[model.Comment](t, w)
	if v.Body != "Готово" || v.AuthorID != 2 || v.AuthorName != "Участник" || v.CreatedAt == "" {
		t.Fatal(v)
	}
}

func TestI177ReadComment(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	comment(t, a)
	w := a.req(t, "GET", "/api/tasks/1/comments", a.owner, nil, 200)
	_ = w
	v := decode[[]model.Comment](t, w)
	if len(v) != 1 || v[0].Body != "Приступаю" || v[0].AuthorID != 2 {
		t.Fatal(v)
	}
}

func TestI178ForeignPrivateCommentGET(t *testing.T) {
	a := setup(t)
	privateTask(t, a)
	w := a.req(t, "GET", "/api/tasks/1/comments", a.other, nil, 404)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "not_found" {
		t.Fatal(errBody)
	}
}

func TestI179ForeignPrivateCommentPOST(t *testing.T) {
	a := setup(t)
	privateTask(t, a)
	w := a.req(t, "POST", "/api/tasks/1/comments", a.other, map[string]string{"body": "secret"}, 404)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "not_found" {
		t.Fatal(errBody)
	}
}

func TestI180ForeignSharedCommentGET(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	w := a.req(t, "GET", "/api/tasks/1/comments", a.other, nil, 404)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "not_found" {
		t.Fatal(errBody)
	}
}

func TestI181ForeignSharedCommentPOST(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	w := a.req(t, "POST", "/api/tasks/1/comments", a.other, map[string]string{"body": "secret"}, 404)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "not_found" {
		t.Fatal(errBody)
	}
}

func TestI182RemovedCommentGET(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	testutil.Exec(t, a.db, "DELETE FROM members WHERE project_id=1 AND user_id=2")
	w := a.req(t, "GET", "/api/tasks/1/comments", a.member, nil, 404)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "not_found" {
		t.Fatal(errBody)
	}
}

func TestI183RemovedCommentPOST(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	testutil.Exec(t, a.db, "DELETE FROM members WHERE project_id=1 AND user_id=2")
	w := a.req(t, "POST", "/api/tasks/1/comments", a.member, map[string]string{"body": "secret"}, 404)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "not_found" {
		t.Fatal(errBody)
	}
}

func TestI184CascadeComments(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	comment(t, a)
	w := a.req(t, "DELETE", "/api/tasks/1", a.owner, nil, 204)
	_ = w
	if testutil.Scalar(t, a.db, "SELECT count(*) FROM comments WHERE task_id=1") != 0 {
		t.Fatal("orphaned comment")
	}
}
