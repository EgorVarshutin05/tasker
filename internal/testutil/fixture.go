// Package testutil provides isolated database fixtures for integration tests.
package testutil

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"example.com/tasks/internal/model"
	"example.com/tasks/internal/repository"
	"fmt"
	"golang.org/x/crypto/bcrypt"
	"path/filepath"
	"testing"
)

func Fixture(t *testing.T) (*sql.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tasks.db")
	db, err := repository.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db, path
}
func Exec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, e := db.Exec(q, args...); e != nil {
		t.Fatal(e)
	}
}
func Scalar(t *testing.T, db *sql.DB, q string, args ...any) int64 {
	t.Helper()
	var n int64
	if e := db.QueryRow(q, args...).Scan(&n); e != nil {
		t.Fatal(e)
	}
	return n
}

// Account inserts a known test account and a deterministic session without HTTP.
func Account(t *testing.T, db *sql.DB, id int64, email, name string) (model.User, string) {
	t.Helper()
	Exec(t, db, "INSERT INTO users(id,email,name,password_hash) VALUES(?,?,?,?)", id, email, name, fixturePasswordHash)
	token := fmt.Sprintf("%064x", id)
	sum := sha256.Sum256([]byte(token))
	Exec(t, db, "INSERT INTO sessions(token_hash,user_id,expires_at) VALUES(?,?,4102444800)", hex.EncodeToString(sum[:]), id)
	return model.User{ID: id, Email: email, Name: name}, "session=" + token
}

var fixturePasswordHash, _ = bcrypt.GenerateFromPassword([]byte("password1234"), bcrypt.MinCost)
