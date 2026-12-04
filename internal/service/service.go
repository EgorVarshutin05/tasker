package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"example.com/tasks/internal/model"
	"golang.org/x/crypto/bcrypt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"
)

// Unit groups operations in one transaction. Authorization and writes share it.
type Unit interface {
	UserByEmail(string) (model.User, error)
	AddUser(model.User) (model.User, error)
	AddSession(string, int64, int64) error
	Session(string, int64) (model.User, error)
	DeleteSession(string) error
	Projects(int64) ([]model.Project, error)
	Project(int64) (model.Project, error)
	Role(int64, int64) (string, error)
	AddProject(string, int64) (model.Project, error)
	Members(int64) ([]model.Member, error)
	AddMember(int64, int64) error
	RemoveMember(int64, int64) error
	Task(int64) (model.Task, error)
	SaveTask(model.Task) (model.Task, error)
	DeleteTask(int64) error
	Tasks(int64, model.TaskFilter) (model.TaskPage, error)
	Comments(int64) ([]model.Comment, error)
	AddComment(model.Comment) (model.Comment, error)
}
type Repository interface {
	Within(context.Context, func(Unit) error) error
}
type Service struct {
	repo Repository
	now  func() time.Time
}

func New(repo Repository) *Service { return &Service{repo: repo, now: time.Now} }
func text(v string, min, max int) bool {
	return utf8.ValidString(v) && !strings.ContainsRune(v, 0) && utf8.RuneCountInString(v) >= min && utf8.RuneCountInString(v) <= max
}
func email(v string) (string, error) {
	v = strings.ToLower(strings.TrimSpace(v))
	a, err := mail.ParseAddress(v)
	if err != nil || a.Address != v || len(v) > 254 {
		return "", model.ErrInput
	}
	return v, nil
}
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
func (s *Service) Authenticate(ctx context.Context, token string) (v model.User, err error) {
	if len(token) != 64 {
		return v, model.ErrAuth
	}
	err = s.repo.Within(ctx, func(u Unit) error { var e error; v, e = u.Session(hashToken(token), s.now().Unix()); return e })
	if errors.Is(err, model.ErrNotFound) {
		err = model.ErrAuth
	}
	return
}
func (s *Service) Register(ctx context.Context, name, address, password string) (v model.User, err error) {
	name = strings.TrimSpace(name)
	address, err = email(address)
	if err != nil || !text(name, 1, 80) || len(password) < 10 || len(password) > 72 || !utf8.ValidString(password) {
		return v, model.ErrInput
	}
	hash, e := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if e != nil {
		return v, e
	}
	err = s.repo.Within(ctx, func(u Unit) error {
		_, e := u.UserByEmail(address)
		if e == nil {
			return model.ErrConflict
		}
		if !errors.Is(e, model.ErrNotFound) {
			return e
		}
		v, e = u.AddUser(model.User{Name: name, Email: address, PasswordHash: hash})
		return e
	})
	return
}

var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("unused-password"), bcrypt.DefaultCost)

func (s *Service) Login(ctx context.Context, address, password string) (v model.User, token string, err error) {
	address = strings.ToLower(strings.TrimSpace(address))
	err = s.repo.Within(ctx, func(u Unit) error { var e error; v, e = u.UserByEmail(address); return e })
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return v, "", err
	}
	hash := v.PasswordHash
	if err != nil {
		hash = dummyHash
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil || err != nil {
		return model.User{}, "", model.ErrAuth
	}
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return v, "", err
	}
	token = hex.EncodeToString(b)
	err = s.repo.Within(ctx, func(u Unit) error { return u.AddSession(hashToken(token), v.ID, s.now().Add(7*24*time.Hour).Unix()) })
	return
}
func (s *Service) Logout(ctx context.Context, token string) error {
	return s.repo.Within(ctx, func(u Unit) error { return u.DeleteSession(hashToken(token)) })
}
func role(u Unit, pid, uid int64, owner bool) error {
	r, err := u.Role(pid, uid)
	if errors.Is(err, model.ErrNotFound) {
		return model.ErrNotFound
	}
	if err != nil {
		return err
	}
	if owner && r != "owner" {
		return model.ErrForbidden
	}
	return nil
}
func access(u Unit, t model.Task, uid int64) error {
	if t.ProjectID != nil {
		return role(u, *t.ProjectID, uid, false)
	}
	if t.OwnerID != uid {
		return model.ErrNotFound
	}
	return nil
}
func date(v string) bool {
	if v == "" {
		return true
	}
	d, e := time.Parse("2006-01-02", v)
	return e == nil && d.Year() >= 1 && d.Format("2006-01-02") == v
}
func oneOf(v string, values ...string) bool {
	for _, x := range values {
		if v == x {
			return true
		}
	}
	return false
}
func ValidateTask(v *model.TaskInput) error {
	v.Title = strings.TrimSpace(v.Title)
	v.Description = strings.TrimSpace(v.Description)
	if v.Status == "" {
		v.Status = "new"
	}
	if v.Priority == "" {
		v.Priority = "medium"
	}
	if !text(v.Title, 1, 100) || !text(v.Description, 0, 5000) || !oneOf(v.Status, "new", "in_progress", "done") || !oneOf(v.Priority, "low", "medium", "high") || !date(v.DueDate) {
		return model.ErrInput
	}
	if v.ProjectID != nil && *v.ProjectID < 1 || v.AssigneeID != nil && *v.AssigneeID < 1 {
		return model.ErrInput
	}
	return nil
}

// All distinct statuses are connected: a task can be reopened or completed directly.
func Transition(from, to string) bool {
	return oneOf(from, "new", "in_progress", "done") && oneOf(to, "new", "in_progress", "done")
}
func assignee(u Unit, v model.TaskInput, uid int64) error {
	if v.AssigneeID == nil {
		return nil
	}
	if v.ProjectID == nil {
		if *v.AssigneeID != uid {
			return model.ErrInput
		}
		return nil
	}
	if err := role(u, *v.ProjectID, *v.AssigneeID, false); err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return model.ErrInput
		}
		return err
	}
	return nil
}
func (s *Service) SaveTask(ctx context.Context, uid, id int64, in model.TaskInput) (v model.Task, err error) {
	if err = ValidateTask(&in); err != nil {
		return
	}
	err = s.repo.Within(ctx, func(u Unit) error {
		now := s.now().UTC().Format("2006-01-02T15:04:05.000000000Z")
		if id == 0 {
			v = model.Task{OwnerID: uid, ProjectID: in.ProjectID, CreatedAt: now}
			if in.ProjectID != nil {
				if e := role(u, *in.ProjectID, uid, false); e != nil {
					return e
				}
			}
		} else {
			var e error
			v, e = u.Task(id)
			if e != nil {
				return e
			}
			if e = access(u, v, uid); e != nil {
				return e
			}
			if (v.ProjectID == nil) != (in.ProjectID == nil) || v.ProjectID != nil && *v.ProjectID != *in.ProjectID {
				return model.ErrInput
			}
			if !Transition(v.Status, in.Status) {
				return model.ErrTransition
			}
		}
		if e := assignee(u, in, uid); e != nil {
			return e
		}
		v.Title = in.Title
		v.Description = in.Description
		v.Status = in.Status
		v.Priority = in.Priority
		v.DueDate = in.DueDate
		v.AssigneeID = in.AssigneeID
		v.UpdatedAt = now
		var e error
		v, e = u.SaveTask(v)
		return e
	})
	return
}
func (s *Service) Task(ctx context.Context, uid, id int64) (v model.Task, err error) {
	err = s.repo.Within(ctx, func(u Unit) error {
		var e error
		v, e = u.Task(id)
		if e != nil {
			return e
		}
		return access(u, v, uid)
	})
	return
}
func (s *Service) DeleteTask(ctx context.Context, uid, id int64) error {
	return s.repo.Within(ctx, func(u Unit) error {
		v, e := u.Task(id)
		if e != nil {
			return e
		}
		if e = access(u, v, uid); e != nil {
			return e
		}
		return u.DeleteTask(id)
	})
}
func (s *Service) Tasks(ctx context.Context, uid int64, f model.TaskFilter) (v model.TaskPage, err error) {
	if f.Page == 0 {
		f.Page = 1
	}
	if f.Limit == 0 {
		f.Limit = 20
	}
	if f.Sort == "" {
		f.Sort = "id"
	}
	if f.Direction == "" {
		f.Direction = "desc"
	}
	if f.Page < 1 || f.Page > 1000000 || f.Limit < 1 || f.Limit > 100 || f.ProjectID < 0 || f.ProjectID > 0 && f.Personal || !text(f.Query, 0, 100) || !date(f.DueAfter) || !date(f.DueBefore) || f.DueAfter != "" && f.DueBefore != "" && f.DueAfter > f.DueBefore || !oneOf(f.Sort, "id", "created_at", "updated_at", "due_date", "priority") || !oneOf(f.Direction, "asc", "desc") || f.Status != "" && !oneOf(f.Status, "new", "in_progress", "done") || f.Priority != "" && !oneOf(f.Priority, "low", "medium", "high") {
		return v, model.ErrInput
	}
	err = s.repo.Within(ctx, func(u Unit) error {
		if f.ProjectID > 0 {
			if e := role(u, f.ProjectID, uid, false); e != nil {
				return e
			}
		}
		var e error
		v, e = u.Tasks(uid, f)
		return e
	})
	return
}
func (s *Service) Projects(ctx context.Context, uid int64) (v []model.Project, err error) {
	err = s.repo.Within(ctx, func(u Unit) error { var e error; v, e = u.Projects(uid); return e })
	return
}
func (s *Service) CreateProject(ctx context.Context, uid int64, name string) (v model.Project, err error) {
	name = strings.TrimSpace(name)
	if !text(name, 1, 100) {
		return v, model.ErrInput
	}
	err = s.repo.Within(ctx, func(u Unit) error { var e error; v, e = u.AddProject(name, uid); return e })
	return
}
func (s *Service) Members(ctx context.Context, uid, pid int64) (v []model.Member, err error) {
	err = s.repo.Within(ctx, func(u Unit) error {
		if e := role(u, pid, uid, false); e != nil {
			return e
		}
		var e error
		v, e = u.Members(pid)
		return e
	})
	return
}
func (s *Service) AddMember(ctx context.Context, uid, pid int64, address string) error {
	address, e := email(address)
	if e != nil {
		return e
	}
	return s.repo.Within(ctx, func(u Unit) error {
		if e := role(u, pid, uid, true); e != nil {
			return e
		}
		v, e := u.UserByEmail(address)
		if e != nil {
			return e
		}
		return u.AddMember(pid, v.ID)
	})
}
func (s *Service) RemoveMember(ctx context.Context, uid, pid, memberID int64) error {
	return s.repo.Within(ctx, func(u Unit) error {
		if e := role(u, pid, uid, true); e != nil {
			return e
		}
		p, e := u.Project(pid)
		if e != nil {
			return e
		}
		if p.OwnerID == memberID {
			return model.ErrForbidden
		}
		return u.RemoveMember(pid, memberID)
	})
}
func (s *Service) Comments(ctx context.Context, uid, tid int64) (v []model.Comment, err error) {
	err = s.repo.Within(ctx, func(u Unit) error {
		t, e := u.Task(tid)
		if e != nil {
			return e
		}
		if e = access(u, t, uid); e != nil {
			return e
		}
		v, e = u.Comments(tid)
		return e
	})
	return
}
func (s *Service) AddComment(ctx context.Context, user model.User, tid int64, body string) (v model.Comment, err error) {
	body = strings.TrimSpace(body)
	if !text(body, 1, 2000) {
		return v, model.ErrInput
	}
	err = s.repo.Within(ctx, func(u Unit) error {
		t, e := u.Task(tid)
		if e != nil {
			return e
		}
		if e = access(u, t, user.ID); e != nil {
			return e
		}
		v, e = u.AddComment(model.Comment{TaskID: tid, AuthorID: user.ID, AuthorName: user.Name, Body: body, CreatedAt: s.now().UTC().Format("2006-01-02T15:04:05.000000000Z")})
		return e
	})
	return
}
