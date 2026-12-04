package handler_test

import (
	"crypto/sha256"
	"encoding/hex"
	"example.com/tasks/internal/model"
	"example.com/tasks/internal/testutil"
	"golang.org/x/crypto/bcrypt"
	"strings"
	"testing"
)

func TestS031SQLInjection(t *testing.T) {
	a := setup(t)
	payload := `'); DROP TABLE tasks; --`
	w := a.req(t, "POST", "/api/tasks", a.owner, model.TaskInput{Title: payload}, 201)
	v := decode[model.Task](t, w)
	if v.Title != payload || testutil.Scalar(t, a.db, "SELECT count(*) FROM tasks WHERE title=?", payload) != 1 {
		t.Fatal("payload not stored literally")
	}
}
func TestS032PasswordHash(t *testing.T) {
	a := setup(t)
	a.req(t, "POST", "/api/auth/register", "", map[string]string{"name": "Анна", "email": "anna@example.com", "password": "password1234"}, 201)
	var hash []byte
	if e := a.db.QueryRow("SELECT password_hash FROM users WHERE email='anna@example.com'").Scan(&hash); e != nil {
		t.Fatal(e)
	}
	cost, e := bcrypt.Cost(hash)
	if e != nil || cost != bcrypt.DefaultCost || bcrypt.CompareHashAndPassword(hash, []byte("password1234")) != nil {
		t.Fatal("password hash contract")
	}
}
func TestS033SessionHash(t *testing.T) {
	a := setup(t)
	w := a.req(t, "POST", "/api/auth/login", "", map[string]string{"email": "owner@example.com", "password": "password1234"}, 200)
	token := w.Result().Cookies()[0].Value
	sum := sha256.Sum256([]byte(token))
	if len(token) != 64 || testutil.Scalar(t, a.db, "SELECT count(*) FROM sessions WHERE token_hash=?", hex.EncodeToString(sum[:])) != 1 || strings.Contains(w.Body.String(), token) {
		t.Fatal("token storage contract")
	}
}
