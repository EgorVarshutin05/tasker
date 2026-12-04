package service

import (
	"context"
	"errors"
	"example.com/tasks/internal/model"
	"strings"
	"testing"
)

type repoStub struct {
	unit  Unit
	calls int
	err   error
}

func (r *repoStub) Within(_ context.Context, fn func(Unit) error) error {
	r.calls++
	if r.err != nil {
		return r.err
	}
	return fn(r.unit)
}

type unavailableUnit struct{ Unit }

func (unavailableUnit) UserByEmail(string) (model.User, error) { return model.User{}, model.ErrStorage }
func (unavailableUnit) Role(int64, int64) (string, error)      { return "", model.ErrStorage }
func (unavailableUnit) Task(int64) (model.Task, error)         { return model.Task{}, model.ErrStorage }
func ptr(v int64) *int64                                       { return &v }
func TestU001MinimumTitle(t *testing.T) {
	v := model.TaskInput{Title: "Я"}
	original := v
	err := ValidateTask(&v)
	if err != nil {
		t.Fatal(err)
	}
	if v.Title != strings.TrimSpace(original.Title) || v.Description != strings.TrimSpace(original.Description) || v.DueDate != original.DueDate || v.Status != "new" || v.Priority != "medium" {
		t.Fatalf("%+v", v)
	}
}

func TestU002MaximumTitle(t *testing.T) {
	v := model.TaskInput{Title: strings.Repeat("Я", 100)}
	original := v
	err := ValidateTask(&v)
	if err != nil {
		t.Fatal(err)
	}
	if v.Title != strings.TrimSpace(original.Title) || v.Description != strings.TrimSpace(original.Description) || v.DueDate != original.DueDate || v.Status != "new" || v.Priority != "medium" {
		t.Fatalf("%+v", v)
	}
}

func TestU003TrimTitle(t *testing.T) {
	v := model.TaskInput{Title: "  Отчёт  "}
	original := v
	err := ValidateTask(&v)
	if err != nil {
		t.Fatal(err)
	}
	if v.Title != strings.TrimSpace(original.Title) || v.Description != strings.TrimSpace(original.Description) || v.DueDate != original.DueDate || v.Status != "new" || v.Priority != "medium" {
		t.Fatalf("%+v", v)
	}
}

func TestU004EmptyTitle(t *testing.T) {
	v := model.TaskInput{Title: ""}
	err := ValidateTask(&v)
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
}

func TestU005WhitespaceTitle(t *testing.T) {
	v := model.TaskInput{Title: " \n "}
	err := ValidateTask(&v)
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
}

func TestU006LongTitle(t *testing.T) {
	v := model.TaskInput{Title: strings.Repeat("Я", 101)}
	err := ValidateTask(&v)
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
}

func TestU007MaximumDescription(t *testing.T) {
	v := model.TaskInput{Title: "Я", Description: strings.Repeat("я", 5000)}
	original := v
	err := ValidateTask(&v)
	if err != nil {
		t.Fatal(err)
	}
	if v.Title != strings.TrimSpace(original.Title) || v.Description != strings.TrimSpace(original.Description) || v.DueDate != original.DueDate || v.Status != "new" || v.Priority != "medium" {
		t.Fatalf("%+v", v)
	}
}

func TestU008LongDescription(t *testing.T) {
	v := model.TaskInput{Title: "Я", Description: strings.Repeat("я", 5001)}
	err := ValidateTask(&v)
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
}

func TestU009LeapDate(t *testing.T) {
	v := model.TaskInput{Title: "Я", DueDate: "2028-02-29"}
	original := v
	err := ValidateTask(&v)
	if err != nil {
		t.Fatal(err)
	}
	if v.Title != strings.TrimSpace(original.Title) || v.Description != strings.TrimSpace(original.Description) || v.DueDate != original.DueDate || v.Status != "new" || v.Priority != "medium" {
		t.Fatalf("%+v", v)
	}
}

func TestU010ImpossibleDate(t *testing.T) {
	v := model.TaskInput{Title: "Я", DueDate: "2027-02-29"}
	err := ValidateTask(&v)
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
}

func TestU011MalformedDate(t *testing.T) {
	v := model.TaskInput{Title: "Я", DueDate: "2026-1-01"}
	err := ValidateTask(&v)
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
}

func TestU012UnknownStatus(t *testing.T) {
	v := model.TaskInput{Title: "Я", Status: "unknown"}
	err := ValidateTask(&v)
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
}

func TestU013UnknownPriority(t *testing.T) {
	v := model.TaskInput{Title: "Я", Priority: "urgent"}
	err := ValidateTask(&v)
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
}

func TestU014BrokenUTF8(t *testing.T) {
	v := model.TaskInput{Title: string([]byte{255})}
	err := ValidateTask(&v)
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
}

func TestU015NULTitle(t *testing.T) {
	v := model.TaskInput{Title: "a\x00b"}
	err := ValidateTask(&v)
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
}

func TestU016NegativeProject(t *testing.T) {
	v := model.TaskInput{Title: "Я", ProjectID: ptr(-1)}
	err := ValidateTask(&v)
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
}

func TestU017NegativeAssignee(t *testing.T) {
	v := model.TaskInput{Title: "Я", AssigneeID: ptr(-1)}
	err := ValidateTask(&v)
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
}

func TestU018TransitionNewNew(t *testing.T) {
	if got := Transition("new", "new"); got != true {
		t.Fatalf("transition=%v", got)
	}
}

func TestU019TransitionNewInProgress(t *testing.T) {
	if got := Transition("new", "in_progress"); got != true {
		t.Fatalf("transition=%v", got)
	}
}

func TestU020TransitionNewDone(t *testing.T) {
	if got := Transition("new", "done"); got != true {
		t.Fatalf("transition=%v", got)
	}
}

func TestU021TransitionNewUnknown(t *testing.T) {
	if got := Transition("new", "unknown"); got != false {
		t.Fatalf("transition=%v", got)
	}
}

func TestU022TransitionInProgressNew(t *testing.T) {
	if got := Transition("in_progress", "new"); got != true {
		t.Fatalf("transition=%v", got)
	}
}

func TestU023TransitionInProgressInProgress(t *testing.T) {
	if got := Transition("in_progress", "in_progress"); got != true {
		t.Fatalf("transition=%v", got)
	}
}

func TestU024TransitionInProgressDone(t *testing.T) {
	if got := Transition("in_progress", "done"); got != true {
		t.Fatalf("transition=%v", got)
	}
}

func TestU025TransitionInProgressUnknown(t *testing.T) {
	if got := Transition("in_progress", "unknown"); got != false {
		t.Fatalf("transition=%v", got)
	}
}

func TestU026TransitionDoneNew(t *testing.T) {
	if got := Transition("done", "new"); got != true {
		t.Fatalf("transition=%v", got)
	}
}

func TestU027TransitionDoneInProgress(t *testing.T) {
	if got := Transition("done", "in_progress"); got != true {
		t.Fatalf("transition=%v", got)
	}
}

func TestU028TransitionDoneDone(t *testing.T) {
	if got := Transition("done", "done"); got != true {
		t.Fatalf("transition=%v", got)
	}
}

func TestU029TransitionDoneUnknown(t *testing.T) {
	if got := Transition("done", "unknown"); got != false {
		t.Fatalf("transition=%v", got)
	}
}

func TestU030TransitionUnknownNew(t *testing.T) {
	if got := Transition("unknown", "new"); got != false {
		t.Fatalf("transition=%v", got)
	}
}

func TestU031TransitionUnknownInProgress(t *testing.T) {
	if got := Transition("unknown", "in_progress"); got != false {
		t.Fatalf("transition=%v", got)
	}
}

func TestU032TransitionUnknownDone(t *testing.T) {
	if got := Transition("unknown", "done"); got != false {
		t.Fatalf("transition=%v", got)
	}
}

func TestU033TransitionUnknownUnknown(t *testing.T) {
	if got := Transition("unknown", "unknown"); got != false {
		t.Fatalf("transition=%v", got)
	}
}

func TestU034BlankTask(t *testing.T) {
	r := &repoStub{}
	s := New(r)
	ctx := context.Background()
	_, err := s.SaveTask(ctx, 1, 0, model.TaskInput{Title: " "})
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
	if r.calls != 0 {
		t.Fatal("storage called")
	}
}

func TestU035NegativePage(t *testing.T) {
	r := &repoStub{}
	s := New(r)
	ctx := context.Background()
	_, err := s.Tasks(ctx, 1, model.TaskFilter{Page: -1})
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
	if r.calls != 0 {
		t.Fatal("storage called")
	}
}

func TestU036LargePage(t *testing.T) {
	r := &repoStub{}
	s := New(r)
	ctx := context.Background()
	_, err := s.Tasks(ctx, 1, model.TaskFilter{Page: 1000001})
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
	if r.calls != 0 {
		t.Fatal("storage called")
	}
}

func TestU037LargeLimit(t *testing.T) {
	r := &repoStub{}
	s := New(r)
	ctx := context.Background()
	_, err := s.Tasks(ctx, 1, model.TaskFilter{Limit: 101})
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
	if r.calls != 0 {
		t.Fatal("storage called")
	}
}

func TestU038InjectedSort(t *testing.T) {
	r := &repoStub{}
	s := New(r)
	ctx := context.Background()
	_, err := s.Tasks(ctx, 1, model.TaskFilter{Sort: "id; DROP TABLE tasks"})
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
	if r.calls != 0 {
		t.Fatal("storage called")
	}
}

func TestU039UpperDirection(t *testing.T) {
	r := &repoStub{}
	s := New(r)
	ctx := context.Background()
	_, err := s.Tasks(ctx, 1, model.TaskFilter{Direction: "DESC"})
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
	if r.calls != 0 {
		t.Fatal("storage called")
	}
}

func TestU040FilterStatus(t *testing.T) {
	r := &repoStub{}
	s := New(r)
	ctx := context.Background()
	_, err := s.Tasks(ctx, 1, model.TaskFilter{Status: "x"})
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
	if r.calls != 0 {
		t.Fatal("storage called")
	}
}

func TestU041FilterPriority(t *testing.T) {
	r := &repoStub{}
	s := New(r)
	ctx := context.Background()
	_, err := s.Tasks(ctx, 1, model.TaskFilter{Priority: "x"})
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
	if r.calls != 0 {
		t.Fatal("storage called")
	}
}

func TestU042FilterDate(t *testing.T) {
	r := &repoStub{}
	s := New(r)
	ctx := context.Background()
	_, err := s.Tasks(ctx, 1, model.TaskFilter{DueBefore: "today"})
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
	if r.calls != 0 {
		t.Fatal("storage called")
	}
}

func TestU043ReverseDates(t *testing.T) {
	r := &repoStub{}
	s := New(r)
	ctx := context.Background()
	_, err := s.Tasks(ctx, 1, model.TaskFilter{DueAfter: "2026-12-05", DueBefore: "2026-12-04"})
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
	if r.calls != 0 {
		t.Fatal("storage called")
	}
}

func TestU044FilterProject(t *testing.T) {
	r := &repoStub{}
	s := New(r)
	ctx := context.Background()
	_, err := s.Tasks(ctx, 1, model.TaskFilter{ProjectID: -1})
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
	if r.calls != 0 {
		t.Fatal("storage called")
	}
}

func TestU045LongQuery(t *testing.T) {
	r := &repoStub{}
	s := New(r)
	ctx := context.Background()
	_, err := s.Tasks(ctx, 1, model.TaskFilter{Query: strings.Repeat("a", 101)})
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
	if r.calls != 0 {
		t.Fatal("storage called")
	}
}

func TestU046InvalidEmail(t *testing.T) {
	r := &repoStub{}
	s := New(r)
	ctx := context.Background()
	_, err := s.Register(ctx, "a", "bad", "1234567890")
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
	if r.calls != 0 {
		t.Fatal("storage called")
	}
}

func TestU047ShortPassword(t *testing.T) {
	r := &repoStub{}
	s := New(r)
	ctx := context.Background()
	_, err := s.Register(ctx, "a", "a@example.com", "short")
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
	if r.calls != 0 {
		t.Fatal("storage called")
	}
}

func TestU048BlankProject(t *testing.T) {
	r := &repoStub{}
	s := New(r)
	ctx := context.Background()
	_, err := s.CreateProject(ctx, 1, " ")
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
	if r.calls != 0 {
		t.Fatal("storage called")
	}
}

func TestU049BlankComment(t *testing.T) {
	r := &repoStub{}
	s := New(r)
	ctx := context.Background()
	_, err := s.AddComment(ctx, model.User{ID: 1}, 1, " ")
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
	if r.calls != 0 {
		t.Fatal("storage called")
	}
}

func TestU050InvalidMemberEmail(t *testing.T) {
	r := &repoStub{}
	s := New(r)
	ctx := context.Background()
	err := s.AddMember(ctx, 1, 1, "bad")
	if !errors.Is(err, model.ErrInput) {
		t.Fatal(err)
	}
	if r.calls != 0 {
		t.Fatal("storage called")
	}
}

func TestU051BeginFailure(t *testing.T) {
	sentinel := errors.New("offline")
	s := New(&repoStub{err: sentinel})
	_, err := s.Tasks(context.Background(), 1, model.TaskFilter{})
	if !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
}

func TestU052StorageRegister(t *testing.T) {
	s := New(&repoStub{unit: unavailableUnit{}})
	ctx := context.Background()
	_, err := s.Register(ctx, "a", "a@example.com", "password1234")
	if !errors.Is(err, model.ErrStorage) {
		t.Fatal(err)
	}
}

func TestU053StorageLogin(t *testing.T) {
	s := New(&repoStub{unit: unavailableUnit{}})
	ctx := context.Background()
	_, _, err := s.Login(ctx, "a@example.com", "password1234")
	if !errors.Is(err, model.ErrStorage) {
		t.Fatal(err)
	}
}

func TestU054StorageCreateProjectTask(t *testing.T) {
	s := New(&repoStub{unit: unavailableUnit{}})
	ctx := context.Background()
	_, err := s.SaveTask(ctx, 1, 0, model.TaskInput{Title: "a", ProjectID: ptr(1)})
	if !errors.Is(err, model.ErrStorage) {
		t.Fatal(err)
	}
}

func TestU055StorageUpdateTask(t *testing.T) {
	s := New(&repoStub{unit: unavailableUnit{}})
	ctx := context.Background()
	_, err := s.SaveTask(ctx, 1, 1, model.TaskInput{Title: "a"})
	if !errors.Is(err, model.ErrStorage) {
		t.Fatal(err)
	}
}

func TestU056StorageGetTask(t *testing.T) {
	s := New(&repoStub{unit: unavailableUnit{}})
	ctx := context.Background()
	_, err := s.Task(ctx, 1, 1)
	if !errors.Is(err, model.ErrStorage) {
		t.Fatal(err)
	}
}

func TestU057StorageDeleteTask(t *testing.T) {
	s := New(&repoStub{unit: unavailableUnit{}})
	ctx := context.Background()
	err := s.DeleteTask(ctx, 1, 1)
	if !errors.Is(err, model.ErrStorage) {
		t.Fatal(err)
	}
}

func TestU058StorageListTasks(t *testing.T) {
	s := New(&repoStub{unit: unavailableUnit{}})
	ctx := context.Background()
	_, err := s.Tasks(ctx, 1, model.TaskFilter{ProjectID: 1})
	if !errors.Is(err, model.ErrStorage) {
		t.Fatal(err)
	}
}

func TestU059StorageListComments(t *testing.T) {
	s := New(&repoStub{unit: unavailableUnit{}})
	ctx := context.Background()
	_, err := s.Comments(ctx, 1, 1)
	if !errors.Is(err, model.ErrStorage) {
		t.Fatal(err)
	}
}

func TestU060StorageAddComment(t *testing.T) {
	s := New(&repoStub{unit: unavailableUnit{}})
	ctx := context.Background()
	_, err := s.AddComment(ctx, model.User{ID: 1}, 1, "text")
	if !errors.Is(err, model.ErrStorage) {
		t.Fatal(err)
	}
}

func TestU061StorageAddMember(t *testing.T) {
	s := New(&repoStub{unit: unavailableUnit{}})
	ctx := context.Background()
	err := s.AddMember(ctx, 1, 1, "a@example.com")
	if !errors.Is(err, model.ErrStorage) {
		t.Fatal(err)
	}
}

func TestU062StorageRemoveMember(t *testing.T) {
	s := New(&repoStub{unit: unavailableUnit{}})
	ctx := context.Background()
	err := s.RemoveMember(ctx, 1, 1, 2)
	if !errors.Is(err, model.ErrStorage) {
		t.Fatal(err)
	}
}
