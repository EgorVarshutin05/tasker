package handler_test

import (
	"example.com/tasks/internal/handler"
	"example.com/tasks/internal/model"
	"example.com/tasks/internal/testutil"
	"net/http"
	"strings"
	"testing"
)

func TestI146Register(t *testing.T) {
	a := setup(t)
	w := a.req(t, "POST", "/api/auth/register", "", map[string]string{"name": "Анна", "email": "ANNA@example.com", "password": "password1234"}, 201)
	_ = w
	v := decode[model.User](t, w)
	if v.ID != 4 || v.Name != "Анна" || v.Email != "anna@example.com" || strings.Contains(w.Body.String(), "password") {
		t.Fatal(w.Body.String())
	}
}

func TestI147DuplicateEmail(t *testing.T) {
	a := setup(t)
	w := a.req(t, "POST", "/api/auth/register", "", map[string]string{"name": "a", "email": "OWNER@example.com", "password": "password1234"}, 409)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "conflict" {
		t.Fatal(errBody)
	}
}

func TestI148Login(t *testing.T) {
	a := setup(t)
	w := a.req(t, "POST", "/api/auth/login", "", map[string]string{"email": "owner@example.com", "password": "password1234"}, 200)
	_ = w
	v := decode[model.User](t, w)
	c := w.Result().Cookies()
	if v.ID != 1 || len(c) != 1 || !c[0].HttpOnly || c[0].SameSite != http.SameSiteStrictMode || c[0].MaxAge != 604800 {
		t.Fatal("login contract")
	}
}

func TestI149WrongPassword(t *testing.T) {
	a := setup(t)
	w := a.req(t, "POST", "/api/auth/login", "", map[string]string{"email": "owner@example.com", "password": "wrong"}, 401)
	_ = w
	if w.Body.String() != "{\"error\":\"unauthorized\"}\n" {
		t.Fatal(w.Body.String())
	}

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "unauthorized" {
		t.Fatal(errBody)
	}
}

func TestI150UnknownAccount(t *testing.T) {
	a := setup(t)
	w := a.req(t, "POST", "/api/auth/login", "", map[string]string{"email": "missing@example.com", "password": "password1234"}, 401)
	_ = w
	if w.Body.String() != "{\"error\":\"unauthorized\"}\n" {
		t.Fatal(w.Body.String())
	}

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "unauthorized" {
		t.Fatal(errBody)
	}
}

func TestI151Me(t *testing.T) {
	a := setup(t)
	w := a.req(t, "GET", "/api/me", a.owner, nil, 200)
	_ = w
	v := decode[model.User](t, w)
	if v.ID != 1 {
		t.Fatal(v)
	}
}

func TestI152NoSession(t *testing.T) {
	a := setup(t)
	w := a.req(t, "GET", "/api/tasks", "", nil, 401)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "unauthorized" {
		t.Fatal(errBody)
	}
}

func TestI153ExpiredSession(t *testing.T) {
	a := setup(t)
	testutil.Exec(t, a.db, "UPDATE sessions SET expires_at=0 WHERE user_id=1")
	w := a.req(t, "GET", "/api/me", a.owner, nil, 401)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "unauthorized" {
		t.Fatal(errBody)
	}
}

func TestI154Logout(t *testing.T) {
	a := setup(t)
	w := a.req(t, "POST", "/api/auth/logout", a.owner, nil, 204)
	_ = w
	if testutil.Scalar(t, a.db, "SELECT count(*) FROM sessions WHERE user_id=1") != 0 {
		t.Fatal("session remains")
	}
	c := w.Result().Cookies()
	if len(c) != 1 || c[0].MaxAge != -1 {
		t.Fatal("cookie remains")
	}
}

func TestI155RevokedSession(t *testing.T) {
	a := setup(t)
	testutil.Exec(t, a.db, "DELETE FROM sessions WHERE user_id=1")
	w := a.req(t, "GET", "/api/me", a.owner, nil, 401)
	_ = w

	errBody := decode[map[string]string](t, w)
	if errBody["error"] != "unauthorized" {
		t.Fatal(errBody)
	}
}

func TestI156SecureCookie(t *testing.T) {
	a := setup(t)
	a.h = handler.New(a.svc, true)
	w := a.req(t, "POST", "/api/auth/login", "", map[string]string{"email": "owner@example.com", "password": "password1234"}, 200)
	_ = w
	if !w.Result().Cookies()[0].Secure {
		t.Fatal("Secure missing")
	}
}
