package handler_test

import (
	"example.com/tasks/internal/testutil"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestI185LeadingZero(t *testing.T) {
	a := setup(t)
	w := a.req(t, "GET", "/api/tasks/01", a.owner, nil, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "validation" {
		t.Fatal(errBody)
	}
}

func TestI186NegativeID(t *testing.T) {
	a := setup(t)
	w := a.req(t, "GET", "/api/tasks/-1", a.owner, nil, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "validation" {
		t.Fatal(errBody)
	}
}

func TestI187OverflowID(t *testing.T) {
	a := setup(t)
	w := a.req(t, "GET", "/api/tasks/9223372036854775808", a.owner, nil, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "validation" {
		t.Fatal(errBody)
	}
}

func TestI188CommentZero(t *testing.T) {
	a := setup(t)
	w := a.req(t, "GET", "/api/tasks/0/comments", a.owner, nil, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "validation" {
		t.Fatal(errBody)
	}
}

func TestI189ProjectZero(t *testing.T) {
	a := setup(t)
	w := a.req(t, "GET", "/api/projects/0/members", a.owner, nil, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "validation" {
		t.Fatal(errBody)
	}
}

func TestI190DeleteZero(t *testing.T) {
	a := setup(t)
	w := a.req(t, "DELETE", "/api/tasks/0", a.owner, nil, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "validation" {
		t.Fatal(errBody)
	}
}

func TestI191UpdateZero(t *testing.T) {
	a := setup(t)
	w := a.req(t, "PUT", "/api/tasks/0", a.owner, nil, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "validation" {
		t.Fatal(errBody)
	}
}

func TestI192AddMemberZero(t *testing.T) {
	a := setup(t)
	w := a.req(t, "POST", "/api/projects/0/members", a.owner, nil, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "validation" {
		t.Fatal(errBody)
	}
}

func TestI193RemoveProjectZero(t *testing.T) {
	a := setup(t)
	w := a.req(t, "DELETE", "/api/projects/0/members/2", a.owner, nil, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "validation" {
		t.Fatal(errBody)
	}
}

func TestI194RemoveMemberZero(t *testing.T) {
	a := setup(t)
	w := a.req(t, "DELETE", "/api/projects/1/members/0", a.owner, nil, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "validation" {
		t.Fatal(errBody)
	}
}

func TestI195CommentPostZero(t *testing.T) {
	a := setup(t)
	w := a.req(t, "POST", "/api/tasks/0/comments", a.owner, nil, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "validation" {
		t.Fatal(errBody)
	}
}

func TestI196UnknownField0(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	w := a.req(t, "POST", "/api/auth/register", a.owner, map[string]string{"unknown": "x"}, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "bad_json" {
		t.Fatal(errBody)
	}
}

func TestI197UnknownField1(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	w := a.req(t, "POST", "/api/auth/login", a.owner, map[string]string{"unknown": "x"}, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "bad_json" {
		t.Fatal(errBody)
	}
}

func TestI198UnknownField2(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	w := a.req(t, "POST", "/api/projects", a.owner, map[string]string{"unknown": "x"}, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "bad_json" {
		t.Fatal(errBody)
	}
}

func TestI199UnknownField3(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	w := a.req(t, "POST", "/api/projects/1/members", a.owner, map[string]string{"unknown": "x"}, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "bad_json" {
		t.Fatal(errBody)
	}
}

func TestI200UnknownField4(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	w := a.req(t, "POST", "/api/tasks/1/comments", a.owner, map[string]string{"unknown": "x"}, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "bad_json" {
		t.Fatal(errBody)
	}
}

func TestI201UnknownField5(t *testing.T) {
	a := setup(t)
	sharedTask(t, a)
	w := a.req(t, "POST", "/api/tasks", a.owner, map[string]string{"unknown": "x"}, 400)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "bad_json" {
		t.Fatal(errBody)
	}
}

func TestI202Asset0(t *testing.T) {
	a := setup(t)
	w := a.req(t, "GET", "/", "", nil, 200)
	_ = w
	if w.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("CSP missing")
	}
}

func TestI203Asset1(t *testing.T) {
	a := setup(t)
	w := a.req(t, "GET", "/app.js", "", nil, 200)
	_ = w
	if w.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("CSP missing")
	}
}

func TestI204Asset2(t *testing.T) {
	a := setup(t)
	w := a.req(t, "GET", "/style.css", "", nil, 200)
	_ = w
	if w.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("CSP missing")
	}
}

func TestI205ExtraField(t *testing.T) {
	a := setup(t)
	r := httptest.NewRequest("POST", "/api/tasks", strings.NewReader("{\"title\":\"a\",\"extra\":1}"))
	r.Header.Set("Cookie", a.owner)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-CSRF-Protection", "1")
	r.Header.Set("Origin", "")
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
func TestI206Null(t *testing.T) {
	a := setup(t)
	r := httptest.NewRequest("POST", "/api/tasks", strings.NewReader("null"))
	r.Header.Set("Cookie", a.owner)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-CSRF-Protection", "1")
	r.Header.Set("Origin", "")
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
func TestI207BadUTF8(t *testing.T) {
	a := setup(t)
	r := httptest.NewRequest("POST", "/api/tasks", strings.NewReader(string([]byte{255})))
	r.Header.Set("Cookie", a.owner)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-CSRF-Protection", "1")
	r.Header.Set("Origin", "")
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
func TestI208NumberTitle(t *testing.T) {
	a := setup(t)
	r := httptest.NewRequest("POST", "/api/tasks", strings.NewReader("{\"title\":1}"))
	r.Header.Set("Cookie", a.owner)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-CSRF-Protection", "1")
	r.Header.Set("Origin", "")
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
func TestI209SecondValue(t *testing.T) {
	a := setup(t)
	r := httptest.NewRequest("POST", "/api/tasks", strings.NewReader("{\"title\":\"a\"}{}"))
	r.Header.Set("Cookie", a.owner)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-CSRF-Protection", "1")
	r.Header.Set("Origin", "")
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
func TestI210TextPlain(t *testing.T) {
	a := setup(t)
	r := httptest.NewRequest("POST", "/api/tasks", strings.NewReader("{\"title\":\"a\"}"))
	r.Header.Set("Cookie", a.owner)
	r.Header.Set("Content-Type", "text/plain")
	r.Header.Set("X-CSRF-Protection", "1")
	r.Header.Set("Origin", "")
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, r)
	if w.Code != 415 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
func TestI211MissingCSRF(t *testing.T) {
	a := setup(t)
	r := httptest.NewRequest("POST", "/api/tasks", strings.NewReader("{\"title\":\"a\"}"))
	r.Header.Set("Cookie", a.owner)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-CSRF-Protection", "")
	r.Header.Set("Origin", "")
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
func TestI212ForeignOrigin(t *testing.T) {
	a := setup(t)
	r := httptest.NewRequest("POST", "/api/tasks", strings.NewReader("{\"title\":\"a\"}"))
	r.Header.Set("Cookie", a.owner)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-CSRF-Protection", "1")
	r.Header.Set("Origin", "https://evil.example")
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
func TestI213Oversized(t *testing.T) {
	a := setup(t)
	r := httptest.NewRequest("POST", "/api/tasks", strings.NewReader(strings.Repeat(" ", 33000)))
	r.Header.Set("Cookie", a.owner)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-CSRF-Protection", "1")
	r.Header.Set("Origin", "")
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
func TestI214StorageListTasks(t *testing.T) {
	a := setup(t)
	testutil.Exec(t, a.db, "DROP TABLE tasks")
	w := a.req(t, "GET", "/api/tasks", a.owner, nil, 500)
	_ = w
	if w.Body.String() != "{\"error\":\"storage\"}\n" || strings.Contains(w.Body.String(), "no such table") {
		t.Fatal(w.Body.String())
	}

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "storage" {
		t.Fatal(errBody)
	}
}

func TestI215StorageProjects(t *testing.T) {
	a := setup(t)
	testutil.Exec(t, a.db, "DROP TABLE projects")
	w := a.req(t, "GET", "/api/projects", a.owner, nil, 500)
	_ = w
	if w.Body.String() != "{\"error\":\"storage\"}\n" || strings.Contains(w.Body.String(), "no such table") {
		t.Fatal(w.Body.String())
	}

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "storage" {
		t.Fatal(errBody)
	}
}

func TestI216StorageLogout(t *testing.T) {
	a := setup(t)
	a.db.Close()
	w := a.req(t, "POST", "/api/auth/logout", a.owner, nil, 500)
	_ = w
	if w.Body.String() != "{\"error\":\"storage\"}\n" || strings.Contains(w.Body.String(), "no such table") {
		t.Fatal(w.Body.String())
	}

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "storage" {
		t.Fatal(errBody)
	}
}

func TestI217StorageMe(t *testing.T) {
	a := setup(t)
	a.db.Close()
	w := a.req(t, "GET", "/api/me", a.owner, nil, 500)
	_ = w
	if w.Body.String() != "{\"error\":\"storage\"}\n" || strings.Contains(w.Body.String(), "no such table") {
		t.Fatal(w.Body.String())
	}

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "storage" {
		t.Fatal(errBody)
	}
}
