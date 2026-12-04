package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"example.com/tasks/internal/model"
	"example.com/tasks/internal/service"
	"example.com/tasks/web"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type Handler struct {
	service *service.Service
	secure  bool
	mux     *http.ServeMux
}

func New(s *service.Service, secure ...bool) *Handler {
	h := &Handler{service: s, mux: http.NewServeMux()}
	h.secure = len(secure) > 0 && secure[0]
	h.mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, web.Index)
	})
	h.mux.HandleFunc("GET /app.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		io.WriteString(w, web.Script)
	})
	h.mux.HandleFunc("GET /style.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		io.WriteString(w, web.Style)
	})
	h.mux.HandleFunc("POST /api/auth/register", h.register)
	h.mux.HandleFunc("POST /api/auth/login", h.login)
	h.mux.HandleFunc("POST /api/auth/logout", h.logout)
	h.mux.HandleFunc("GET /api/me", h.auth(h.me))
	h.mux.HandleFunc("GET /api/tasks", h.auth(h.tasks))
	h.mux.HandleFunc("POST /api/tasks", h.auth(h.createTask))
	h.mux.HandleFunc("GET /api/tasks/{id}", h.auth(h.task))
	h.mux.HandleFunc("PUT /api/tasks/{id}", h.auth(h.updateTask))
	h.mux.HandleFunc("DELETE /api/tasks/{id}", h.auth(h.deleteTask))
	h.mux.HandleFunc("GET /api/tasks/{id}/comments", h.auth(h.comments))
	h.mux.HandleFunc("POST /api/tasks/{id}/comments", h.auth(h.addComment))
	h.mux.HandleFunc("GET /api/projects", h.auth(h.projects))
	h.mux.HandleFunc("POST /api/projects", h.auth(h.createProject))
	h.mux.HandleFunc("GET /api/projects/{id}/members", h.auth(h.members))
	h.mux.HandleFunc("POST /api/projects/{id}/members", h.auth(h.addMember))
	h.mux.HandleFunc("DELETE /api/projects/{id}/members/{member}", h.auth(h.removeMember))
	return h
}
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	if r.Method != "GET" && r.Method != "HEAD" {
		if r.Header.Get("X-CSRF-Protection") != "1" {
			failure(w, model.ErrForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, e := url.Parse(origin)
			scheme := "http"
			if r.TLS != nil || h.secure {
				scheme = "https"
			}
			if e != nil || u.Host != r.Host || u.Scheme != scheme {
				failure(w, model.ErrForbidden)
				return
			}
		}
	}
	h.mux.ServeHTTP(w, r)
}
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if status != 204 {
		json.NewEncoder(w).Encode(v)
	}
}
func failure(w http.ResponseWriter, err error) {
	status, code := 500, "storage"
	switch {
	case errors.Is(err, model.ErrInput):
		status, code = 400, "validation"
	case errors.Is(err, model.ErrAuth):
		status, code = 401, "unauthorized"
	case errors.Is(err, model.ErrForbidden):
		status, code = 403, "forbidden"
	case errors.Is(err, model.ErrNotFound):
		status, code = 404, "not_found"
	case errors.Is(err, model.ErrConflict):
		status, code = 409, "conflict"
	case errors.Is(err, model.ErrTransition):
		status, code = 409, "transition"
	default:
		log.Printf("request failed: %v", err)
	}
	writeJSON(w, status, map[string]string{"error": code})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	media, params, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || media != "application/json" || len(params) > 1 || len(params) == 1 && !strings.EqualFold(params["charset"], "utf-8") {
		writeJSON(w, 415, map[string]string{"error": "media_type"})
		return false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32768))
	if err != nil || !utf8.Valid(raw) {
		writeJSON(w, 400, map[string]string{"error": "bad_json"})
		return false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(&struct{}{}) != io.EOF {
		writeJSON(w, 400, map[string]string{"error": "bad_json"})
		return false
	}
	return true
}
func token(r *http.Request) string {
	c, e := r.Cookie("session")
	if e != nil {
		return ""
	}
	return c.Value
}
func (h *Handler) cookie(w http.ResponseWriter, value string) {
	c := &http.Cookie{Name: "session", Value: value, Path: "/", HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteStrictMode, MaxAge: 604800}
	if value == "" {
		c.MaxAge = -1
		c.Expires = time.Unix(1, 0)
	}
	http.SetCookie(w, c)
}
func (h *Handler) auth(next func(http.ResponseWriter, *http.Request, model.User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, e := h.service.Authenticate(r.Context(), token(r))
		if e != nil {
			failure(w, e)
			return
		}
		next(w, r, u)
	}
}
func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	u, e := h.service.Register(r.Context(), in.Name, in.Email, in.Password)
	if e != nil {
		failure(w, e)
		return
	}
	writeJSON(w, 201, u)
}
func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	u, t, e := h.service.Login(r.Context(), in.Email, in.Password)
	if e != nil {
		failure(w, e)
		return
	}
	h.cookie(w, t)
	writeJSON(w, 200, u)
}
func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if e := h.service.Logout(r.Context(), token(r)); e != nil {
		failure(w, e)
		return
	}
	h.cookie(w, "")
	writeJSON(w, 204, nil)
}
func (h *Handler) me(w http.ResponseWriter, r *http.Request, u model.User) { writeJSON(w, 200, u) }
func id(w http.ResponseWriter, r *http.Request, key string) (int64, bool) {
	raw := r.PathValue(key)
	n, e := strconv.ParseInt(raw, 10, 64)
	if e != nil || n < 1 || strconv.FormatInt(n, 10) != raw {
		failure(w, model.ErrInput)
		return 0, false
	}
	return n, true
}
func (h *Handler) tasks(w http.ResponseWriter, r *http.Request, u model.User) {
	q := r.URL.Query()
	f := model.TaskFilter{Query: q.Get("q"), Status: q.Get("status"), Priority: q.Get("priority"), DueAfter: q.Get("due_after"), DueBefore: q.Get("due_before"), Sort: q.Get("sort"), Direction: q.Get("direction")}
	var e error
	for _, p := range []struct {
		k   string
		dst *int
	}{{"page", &f.Page}, {"limit", &f.Limit}} {
		if q.Has(p.k) {
			*p.dst, e = strconv.Atoi(q.Get(p.k))
			if e != nil || *p.dst < 1 {
				failure(w, model.ErrInput)
				return
			}
		}
	}
	if p := q.Get("project_id"); p == "personal" {
		f.Personal = true
	} else if q.Has("project_id") {
		f.ProjectID, e = strconv.ParseInt(p, 10, 64)
		if e != nil || f.ProjectID < 1 {
			failure(w, model.ErrInput)
			return
		}
	}
	v, e := h.service.Tasks(r.Context(), u.ID, f)
	if e != nil {
		failure(w, e)
		return
	}
	writeJSON(w, 200, v)
}
func (h *Handler) createTask(w http.ResponseWriter, r *http.Request, u model.User) {
	h.saveTask(w, r, u, 0)
}
func (h *Handler) updateTask(w http.ResponseWriter, r *http.Request, u model.User) {
	n, ok := id(w, r, "id")
	if ok {
		h.saveTask(w, r, u, n)
	}
}
func (h *Handler) saveTask(w http.ResponseWriter, r *http.Request, u model.User, n int64) {
	var in model.TaskInput
	if !decode(w, r, &in) {
		return
	}
	v, e := h.service.SaveTask(r.Context(), u.ID, n, in)
	if e != nil {
		failure(w, e)
		return
	}
	status := 200
	if n == 0 {
		status = 201
	}
	writeJSON(w, status, v)
}
func (h *Handler) task(w http.ResponseWriter, r *http.Request, u model.User) {
	n, ok := id(w, r, "id")
	if !ok {
		return
	}
	v, e := h.service.Task(r.Context(), u.ID, n)
	if e != nil {
		failure(w, e)
		return
	}
	writeJSON(w, 200, v)
}
func (h *Handler) deleteTask(w http.ResponseWriter, r *http.Request, u model.User) {
	n, ok := id(w, r, "id")
	if !ok {
		return
	}
	if e := h.service.DeleteTask(r.Context(), u.ID, n); e != nil {
		failure(w, e)
		return
	}
	writeJSON(w, 204, nil)
}
func (h *Handler) projects(w http.ResponseWriter, r *http.Request, u model.User) {
	v, e := h.service.Projects(r.Context(), u.ID)
	if e != nil {
		failure(w, e)
		return
	}
	writeJSON(w, 200, v)
}
func (h *Handler) createProject(w http.ResponseWriter, r *http.Request, u model.User) {
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	v, e := h.service.CreateProject(r.Context(), u.ID, in.Name)
	if e != nil {
		failure(w, e)
		return
	}
	writeJSON(w, 201, v)
}
func (h *Handler) members(w http.ResponseWriter, r *http.Request, u model.User) {
	n, ok := id(w, r, "id")
	if !ok {
		return
	}
	v, e := h.service.Members(r.Context(), u.ID, n)
	if e != nil {
		failure(w, e)
		return
	}
	writeJSON(w, 200, v)
}
func (h *Handler) addMember(w http.ResponseWriter, r *http.Request, u model.User) {
	n, ok := id(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		Email string `json:"email"`
	}
	if !decode(w, r, &in) {
		return
	}
	if e := h.service.AddMember(r.Context(), u.ID, n, in.Email); e != nil {
		failure(w, e)
		return
	}
	writeJSON(w, 204, nil)
}
func (h *Handler) removeMember(w http.ResponseWriter, r *http.Request, u model.User) {
	n, ok := id(w, r, "id")
	if !ok {
		return
	}
	m, ok := id(w, r, "member")
	if !ok {
		return
	}
	if e := h.service.RemoveMember(r.Context(), u.ID, n, m); e != nil {
		failure(w, e)
		return
	}
	writeJSON(w, 204, nil)
}
func (h *Handler) comments(w http.ResponseWriter, r *http.Request, u model.User) {
	n, ok := id(w, r, "id")
	if !ok {
		return
	}
	v, e := h.service.Comments(r.Context(), u.ID, n)
	if e != nil {
		failure(w, e)
		return
	}
	writeJSON(w, 200, v)
}
func (h *Handler) addComment(w http.ResponseWriter, r *http.Request, u model.User) {
	n, ok := id(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		Body string `json:"body"`
	}
	if !decode(w, r, &in) {
		return
	}
	v, e := h.service.AddComment(r.Context(), u, n, in.Body)
	if e != nil {
		failure(w, e)
		return
	}
	writeJSON(w, 201, v)
}
