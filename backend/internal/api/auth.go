package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gr-tech/grt-cms/internal/auth"
	"github.com/gr-tech/grt-cms/internal/store"
)

type ctxKey struct{}

func (s *Server) cookieName() string {
	if s.cfg.SecureCookies {
		return "__Host-grt_cms_session"
	}
	return "grt_cms_session"
}

func (s *Server) sessionHash(r *http.Request) []byte {
	c, err := r.Cookie(s.cookieName())
	if err != nil || c.Value == "" || len(c.Value) > 100 {
		return nil
	}
	return auth.HashToken(c.Value)
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: s.cookieName(), Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: s.cfg.SecureCookies, SameSite: http.SameSiteStrictMode,
	})
}

type userHandler func(http.ResponseWriter, *http.Request, store.User)

func (s *Server) withUser(h userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hash := s.sessionHash(r)
		if hash == nil {
			fail(w, http.StatusUnauthorized, "Silakan login terlebih dahulu.")
			return
		}
		u, err := s.store.SessionUser(r.Context(), hash, s.cfg.IdleTimeout)
		if errors.Is(err, store.ErrNotFound) {
			s.setSessionCookie(w, "", -1)
			fail(w, http.StatusUnauthorized, "Sesi berakhir. Silakan login kembali.")
			return
		}
		if err != nil {
			internal(w, r, err)
			return
		}
		h(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, hash)), u)
	}
}

func (s *Server) withAdmin(h userHandler) http.HandlerFunc {
	return s.withUser(func(w http.ResponseWriter, r *http.Request, u store.User) {
		if u.Role != "admin" {
			fail(w, http.StatusForbidden, "Hanya Admin yang dapat mengakses ini.")
			return
		}
		h(w, r, u)
	})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(body.Email))
	ip := s.clientIP(r)
	if !s.ipLimit.allow(ip) || !s.emailLimit.allow(email) {
		fail(w, http.StatusTooManyRequests, "Terlalu banyak percobaan login. Coba lagi dalam 15 menit.")
		return
	}
	if email == "" || body.Password == "" || len(body.Password) > 256 {
		fail(w, http.StatusBadRequest, "Email dan password wajib diisi.")
		return
	}
	u, err := s.store.UserByEmail(r.Context(), email)
	switch {
	case errors.Is(err, store.ErrNotFound):
		auth.VerifyDummy(body.Password)
		fail(w, http.StatusUnauthorized, "Email atau password salah.")
		return
	case err != nil:
		internal(w, r, err)
		return
	}
	if auth.VerifyPassword(body.Password, u.PasswordHash) != nil || !u.Active {
		fail(w, http.StatusUnauthorized, "Email atau password salah.")
		return
	}
	token, hash, err := auth.NewToken()
	if err != nil {
		internal(w, r, err)
		return
	}
	if err := s.store.CreateSession(r.Context(), hash, u.ID, s.cfg.SessionTTL, ip, r.UserAgent()); err != nil {
		internal(w, r, err)
		return
	}
	s.emailLimit.reset(email)
	_ = s.store.TouchLogin(r.Context(), u.ID)
	s.store.Audit(r.Context(), &u, "login", "", ip)
	s.setSessionCookie(w, token, int(s.cfg.SessionTTL.Seconds()))
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if hash := s.sessionHash(r); hash != nil {
		_ = s.store.DeleteSession(r.Context(), hash)
	}
	s.setSessionCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request, u store.User) {
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request, u store.User) {
	var body struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if auth.VerifyPassword(body.Current, u.PasswordHash) != nil {
		writeJSON(w, http.StatusUnprocessableEntity, apiError{Error: "Password saat ini salah.", Fields: map[string]string{"current": "Password saat ini salah."}})
		return
	}
	if msg := auth.CheckPasswordPolicy(body.New); msg != "" {
		writeJSON(w, http.StatusUnprocessableEntity, apiError{Error: msg, Fields: map[string]string{"new": msg}})
		return
	}
	hash, err := auth.HashPassword(body.New)
	if err != nil {
		internal(w, r, err)
		return
	}
	if err := s.store.UpdateUser(r.Context(), u.ID, store.UserUpdate{Hash: &hash}); err != nil {
		internal(w, r, err)
		return
	}
	// Sign out other devices, keep this one.
	keep, _ := r.Context().Value(ctxKey{}).([]byte)
	_ = s.store.DeleteUserSessions(r.Context(), u.ID, keep)
	s.store.Audit(r.Context(), &u, "password.change", u.Email, "")
	w.WriteHeader(http.StatusNoContent)
}

// limiter allows n attempts per key within a window.
type limiter struct {
	mu     sync.Mutex
	n      int
	window time.Duration
	hits   map[string][]time.Time
}

func newLimiter(n int, window time.Duration) *limiter {
	return &limiter{n: n, window: window, hits: map[string][]time.Time{}}
}

func (l *limiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	recent := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if now.Sub(t) < l.window {
			recent = append(recent, t)
		}
	}
	if len(recent) >= l.n {
		l.hits[key] = recent
		return false
	}
	l.hits[key] = append(recent, now)
	if len(l.hits) > 10000 { // bound memory under a flood of distinct keys
		for k, v := range l.hits {
			if len(v) == 0 || now.Sub(v[len(v)-1]) >= l.window {
				delete(l.hits, k)
			}
		}
	}
	return true
}

func (l *limiter) reset(key string) {
	l.mu.Lock()
	delete(l.hits, key)
	l.mu.Unlock()
}
