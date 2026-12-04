package repository

import (
	"context"
	"database/sql"
	"errors"
	"example.com/tasks/internal/model"
	"example.com/tasks/internal/service"
	"fmt"
	"github.com/mattn/go-sqlite3"
	"strings"
)

func init() {
	sql.Register("tasker-sqlite", &sqlite3.SQLiteDriver{ConnectHook: func(c *sqlite3.SQLiteConn) error { return c.RegisterFunc("unicode_lower", strings.ToLower, true) }})
}

// Open upgrades the database in a single transaction before serving requests.
func Open(path string) (*sql.DB, error) {
	db, err := sql.Open("tasker-sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	for _, q := range []string{"PRAGMA foreign_keys=ON", "PRAGMA busy_timeout=5000", "PRAGMA journal_mode=WAL"} {
		if _, err = db.Exec(q); err != nil {
			db.Close()
			return nil, err
		}
	}
	if err = migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}
func migrate(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err = tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > 1 {
		return fmt.Errorf("unsupported schema version %d", version)
	}
	if version == 1 {
		return tx.Commit()
	}
	var legacy int
	if err = tx.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='tasks'").Scan(&legacy); err != nil {
		return err
	}
	if legacy == 1 {
		if _, err = tx.Exec("ALTER TABLE tasks RENAME TO legacy_tasks"); err != nil {
			return err
		}
	}
	_, err = tx.Exec(`
 CREATE TABLE users(id INTEGER PRIMARY KEY AUTOINCREMENT, email TEXT NOT NULL UNIQUE COLLATE NOCASE, name TEXT NOT NULL, password_hash BLOB NOT NULL);
 CREATE TABLE sessions(token_hash TEXT PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, expires_at INTEGER NOT NULL);
 CREATE INDEX sessions_expiry ON sessions(expires_at);
 CREATE TABLE projects(id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, owner_id INTEGER NOT NULL REFERENCES users(id));
 CREATE TABLE members(project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE, user_id INTEGER NOT NULL REFERENCES users(id), role TEXT NOT NULL CHECK(role IN ('owner','member')), PRIMARY KEY(project_id,user_id));
 CREATE TABLE tasks(id INTEGER PRIMARY KEY AUTOINCREMENT, owner_id INTEGER REFERENCES users(id), project_id INTEGER REFERENCES projects(id) ON DELETE CASCADE, assignee_id INTEGER REFERENCES users(id), title TEXT NOT NULL CHECK(length(title) BETWEEN 1 AND 100), description TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'new' CHECK(status IN ('new','in_progress','done')), priority TEXT NOT NULL DEFAULT 'medium' CHECK(priority IN ('low','medium','high')), due_date TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
 CREATE INDEX tasks_owner ON tasks(owner_id,id);
 CREATE INDEX tasks_project ON tasks(project_id,id);
 CREATE INDEX tasks_due ON tasks(due_date,id);
 CREATE TABLE comments(id INTEGER PRIMARY KEY AUTOINCREMENT, task_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE, author_id INTEGER NOT NULL REFERENCES users(id), body TEXT NOT NULL CHECK(length(body) BETWEEN 1 AND 2000), created_at TEXT NOT NULL);
 CREATE INDEX comments_task ON comments(task_id,id);
 PRAGMA user_version=1;`)
	if err != nil {
		return err
	}
	if legacy == 1 {
		_, err = tx.Exec(`INSERT INTO tasks(id,title,status,created_at,updated_at) SELECT id,title,CASE WHEN done=1 THEN 'done' ELSE 'new' END,strftime('%Y-%m-%dT%H:%M:%f','now') || '000000Z',strftime('%Y-%m-%dT%H:%M:%f','now') || '000000Z' FROM legacy_tasks`)
		if err != nil {
			return err
		}
		if _, err = tx.Exec("UPDATE sqlite_sequence SET seq=MAX(seq,COALESCE((SELECT seq FROM sqlite_sequence WHERE name='legacy_tasks'),0)) WHERE name='tasks'"); err != nil {
			return err
		}
		if _, err = tx.Exec("DROP TABLE legacy_tasks"); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type SQLiteRepository struct{ db *sql.DB }

func New(db *sql.DB) *SQLiteRepository { return &SQLiteRepository{db} }

type unit struct{ tx *sql.Tx }

func (r *SQLiteRepository) Within(ctx context.Context, fn func(service.Unit) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = fn(&unit{tx}); err != nil {
		return err
	}
	return tx.Commit()
}
func found(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return model.ErrNotFound
	}
	return err
}
func (u *unit) UserByEmail(email string) (model.User, error) {
	var v model.User
	err := u.tx.QueryRow("SELECT id,email,name,password_hash FROM users WHERE email=?", email).Scan(&v.ID, &v.Email, &v.Name, &v.PasswordHash)
	return v, found(err)
}
func (u *unit) AddUser(v model.User) (model.User, error) {
	var n int
	if err := u.tx.QueryRow("SELECT count(*) FROM users").Scan(&n); err != nil {
		return v, err
	}
	res, err := u.tx.Exec("INSERT INTO users(email,name,password_hash) VALUES(?,?,?)", v.Email, v.Name, v.PasswordHash)
	if err != nil {
		return v, err
	}
	v.ID, err = res.LastInsertId()
	if err != nil {
		return v, err
	}
	if n == 0 {
		_, err = u.tx.Exec("UPDATE tasks SET owner_id=? WHERE owner_id IS NULL", v.ID)
	}
	return v, err
}
func (u *unit) AddSession(hash string, id, expires int64) error {
	if _, err := u.tx.Exec("DELETE FROM sessions WHERE expires_at<=?", expires-604800); err != nil {
		return err
	}
	_, err := u.tx.Exec("INSERT INTO sessions VALUES(?,?,?)", hash, id, expires)
	return err
}
func (u *unit) Session(hash string, now int64) (model.User, error) {
	var v model.User
	err := u.tx.QueryRow("SELECT u.id,u.email,u.name FROM users u JOIN sessions s ON s.user_id=u.id WHERE s.token_hash=? AND s.expires_at>?", hash, now).Scan(&v.ID, &v.Email, &v.Name)
	return v, found(err)
}
func (u *unit) DeleteSession(hash string) error {
	_, err := u.tx.Exec("DELETE FROM sessions WHERE token_hash=?", hash)
	return err
}
func (u *unit) Projects(uid int64) ([]model.Project, error) {
	rows, err := u.tx.Query("SELECT p.id,p.name,p.owner_id,m.role FROM projects p JOIN members m ON m.project_id=p.id WHERE m.user_id=? ORDER BY p.id", uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Project{}
	for rows.Next() {
		var v model.Project
		if err = rows.Scan(&v.ID, &v.Name, &v.OwnerID, &v.Role); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (u *unit) Project(id int64) (model.Project, error) {
	var v model.Project
	err := u.tx.QueryRow("SELECT id,name,owner_id FROM projects WHERE id=?", id).Scan(&v.ID, &v.Name, &v.OwnerID)
	return v, found(err)
}
func (u *unit) Role(pid, uid int64) (string, error) {
	var role string
	err := u.tx.QueryRow("SELECT role FROM members WHERE project_id=? AND user_id=?", pid, uid).Scan(&role)
	return role, found(err)
}
func (u *unit) AddProject(name string, uid int64) (model.Project, error) {
	v := model.Project{Name: name, OwnerID: uid, Role: "owner"}
	res, err := u.tx.Exec("INSERT INTO projects(name,owner_id) VALUES(?,?)", name, uid)
	if err != nil {
		return v, err
	}
	v.ID, err = res.LastInsertId()
	if err != nil {
		return v, err
	}
	err = u.AddMember(v.ID, uid)
	if err != nil {
		return v, err
	}
	_, err = u.tx.Exec("UPDATE members SET role='owner' WHERE project_id=? AND user_id=?", v.ID, uid)
	return v, err
}
func (u *unit) Members(pid int64) ([]model.Member, error) {
	rows, err := u.tx.Query("SELECT u.id,u.name,u.email,m.role FROM members m JOIN users u ON u.id=m.user_id WHERE m.project_id=? ORDER BY u.id", pid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Member{}
	for rows.Next() {
		var v model.Member
		if err = rows.Scan(&v.UserID, &v.Name, &v.Email, &v.Role); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (u *unit) AddMember(pid, uid int64) error {
	_, err := u.tx.Exec("INSERT INTO members(project_id,user_id,role) VALUES(?,?,'member') ON CONFLICT DO NOTHING", pid, uid)
	return err
}
func (u *unit) RemoveMember(pid, uid int64) error {
	if _, err := u.tx.Exec("UPDATE tasks SET assignee_id=NULL WHERE project_id=? AND assignee_id=?", pid, uid); err != nil {
		return err
	}
	res, err := u.tx.Exec("DELETE FROM members WHERE project_id=? AND user_id=?", pid, uid)
	return affected(res, err)
}
func affected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return model.ErrNotFound
	}
	return nil
}

const taskCols = "id,owner_id,project_id,assignee_id,title,description,status,priority,due_date,created_at,updated_at"

type scanner interface{ Scan(...any) error }

func scanTask(row scanner) (model.Task, error) {
	var v model.Task
	err := row.Scan(&v.ID, &v.OwnerID, &v.ProjectID, &v.AssigneeID, &v.Title, &v.Description, &v.Status, &v.Priority, &v.DueDate, &v.CreatedAt, &v.UpdatedAt)
	return v, found(err)
}
func (u *unit) Task(id int64) (model.Task, error) {
	return scanTask(u.tx.QueryRow("SELECT "+taskCols+" FROM tasks WHERE id=? AND owner_id IS NOT NULL", id))
}
func (u *unit) SaveTask(v model.Task) (model.Task, error) {
	if v.ID == 0 {
		res, err := u.tx.Exec("INSERT INTO tasks(owner_id,project_id,assignee_id,title,description,status,priority,due_date,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)", v.OwnerID, v.ProjectID, v.AssigneeID, v.Title, v.Description, v.Status, v.Priority, v.DueDate, v.CreatedAt, v.UpdatedAt)
		if err != nil {
			return v, err
		}
		v.ID, err = res.LastInsertId()
		return v, err
	}
	res, err := u.tx.Exec("UPDATE tasks SET assignee_id=?,title=?,description=?,status=?,priority=?,due_date=?,updated_at=? WHERE id=?", v.AssigneeID, v.Title, v.Description, v.Status, v.Priority, v.DueDate, v.UpdatedAt, v.ID)
	return v, affected(res, err)
}
func (u *unit) DeleteTask(id int64) error {
	res, err := u.tx.Exec("DELETE FROM tasks WHERE id=?", id)
	return affected(res, err)
}
func (u *unit) Tasks(uid int64, f model.TaskFilter) (model.TaskPage, error) {
	where := []string{"(project_id IS NULL AND owner_id=? OR project_id IN (SELECT project_id FROM members WHERE user_id=?))"}
	args := []any{uid, uid}
	if f.Personal {
		where = append(where, "project_id IS NULL")
	}
	if f.ProjectID > 0 {
		where = append(where, "project_id=?")
		args = append(args, f.ProjectID)
	}
	if f.Query != "" {
		where = append(where, "(instr(unicode_lower(title),unicode_lower(?))>0 OR instr(unicode_lower(description),unicode_lower(?))>0)")
		args = append(args, f.Query, f.Query)
	}
	for _, p := range []struct{ col, value string }{{"status", f.Status}, {"priority", f.Priority}, {"due_date>=", f.DueAfter}, {"due_date<=", f.DueBefore}} {
		if p.value != "" {
			if strings.HasPrefix(p.col, "due_date") {
				where = append(where, "due_date<>'' AND "+p.col+"?")
			} else {
				where = append(where, p.col+"=?")
			}
			args = append(args, p.value)
		}
	}
	base := " FROM tasks WHERE " + strings.Join(where, " AND ")
	out := model.TaskPage{Items: []model.Task{}, Page: f.Page, Limit: f.Limit}
	if err := u.tx.QueryRow("SELECT count(*)"+base, args...).Scan(&out.Total); err != nil {
		return out, err
	}
	sorts := map[string]string{"id": "id", "created_at": "created_at", "updated_at": "updated_at", "due_date": "(due_date=''),due_date", "priority": "CASE priority WHEN 'high' THEN 3 WHEN 'medium' THEN 2 ELSE 1 END"}
	order := sorts[f.Sort]
	if order == "" {
		order = "id"
	}
	dir := " ASC"
	if f.Direction == "desc" {
		dir = " DESC"
	}
	args = append(args, f.Limit, (f.Page-1)*f.Limit)
	rows, err := u.tx.Query("SELECT "+taskCols+base+" ORDER BY "+order+dir+",id"+dir+" LIMIT ? OFFSET ?", args...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		v, err := scanTask(rows)
		if err != nil {
			return out, err
		}
		out.Items = append(out.Items, v)
	}
	return out, rows.Err()
}
func (u *unit) Comments(tid int64) ([]model.Comment, error) {
	rows, err := u.tx.Query("SELECT c.id,c.task_id,c.author_id,u.name,c.body,c.created_at FROM comments c JOIN users u ON u.id=c.author_id WHERE task_id=? ORDER BY c.id", tid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Comment{}
	for rows.Next() {
		var v model.Comment
		if err = rows.Scan(&v.ID, &v.TaskID, &v.AuthorID, &v.AuthorName, &v.Body, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (u *unit) AddComment(v model.Comment) (model.Comment, error) {
	res, err := u.tx.Exec("INSERT INTO comments(task_id,author_id,body,created_at) VALUES(?,?,?,?)", v.TaskID, v.AuthorID, v.Body, v.CreatedAt)
	if err != nil {
		return v, err
	}
	v.ID, err = res.LastInsertId()
	return v, err
}
