package api

import (
	"errors"
	"net/http"
	"net/mail"
	"strconv"
	"strings"

	"github.com/gr-tech/grt-cms/internal/auth"
	"github.com/gr-tech/grt-cms/internal/revalidate"
	"github.com/gr-tech/grt-cms/internal/schema"
	"github.com/gr-tech/grt-cms/internal/store"
)

type collectionStats struct {
	Key       string `json:"key"`
	Total     int    `json:"total"`
	Published int    `json:"published"`
	Draft     int    `json:"draft"`
	Changed   int    `json:"changed"`
}

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request, u store.User) {
	entries, err := s.store.AllEntries(r.Context())
	if err != nil {
		internal(w, r, err)
		return
	}
	stats := map[string]*collectionStats{}
	order := []*collectionStats{}
	for _, c := range schema.Definition.Collections {
		st := &collectionStats{Key: c.Key}
		stats[c.Key] = st
		order = append(order, st)
	}
	pending := 0
	for _, e := range entries {
		st, ok := stats[e.Collection]
		if !ok {
			continue
		}
		if e.Pending {
			pending++
		}
		st.Total++
		switch e.Status {
		case "published":
			st.Published++
		case "draft":
			st.Draft++
		case "changed":
			st.Changed++
		}
	}
	media, err := s.store.ListMedia(r.Context(), "", "", 1, 0)
	if err != nil {
		internal(w, r, err)
		return
	}
	resp := struct {
		Collections []*collectionStats `json:"collections"`
		MediaCount  int                `json:"mediaCount"`
		Storage     string             `json:"storage"`
		Pending     int                `json:"pending"` // entries that differ between development and production
		Revalidate  revalidate.Status  `json:"revalidate"`
		Development revalidate.Status  `json:"development"`
		DevEnabled  bool               `json:"developmentEnabled"`
		Recent      []store.AuditEntry `json:"recent"`
	}{Collections: order, MediaCount: media.Total, Storage: s.cfg.StorageDriver, Pending: pending,
		Revalidate: s.notify.Status(), Development: s.notifyDev.Status(), DevEnabled: s.cfg.DevToken != ""}
	if u.Role == "admin" {
		if resp.Recent, err = s.store.ListAudit(r.Context(), 0, 8); err != nil {
			internal(w, r, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) listAudit(w http.ResponseWriter, r *http.Request, _ store.User) {
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	items, err := s.store.ListAudit(r.Context(), before, 50)
	if err != nil {
		internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

// Users

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request, _ store.User) {
	users, err := s.store.ListUsers(r.Context())
	if err != nil {
		internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func validRole(role string) bool { return role == "admin" || role == "editor" }

func (s *Server) createUser(w http.ResponseWriter, r *http.Request, admin store.User) {
	var body struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Role     string `json:"role"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	body.Email = strings.ToLower(strings.TrimSpace(body.Email))
	body.Name = strings.TrimSpace(body.Name)
	errs := schema.Errors{}
	if a, err := mail.ParseAddress(body.Email); err != nil || a.Address != body.Email {
		errs["email"] = "Email tidak valid."
	}
	if body.Name == "" || len(body.Name) > 100 {
		errs["name"] = "Nama wajib diisi (maks. 100 karakter)."
	}
	if !validRole(body.Role) {
		errs["role"] = "Pilih peran Admin atau Editor."
	}
	if msg := auth.CheckPasswordPolicy(body.Password); msg != "" {
		errs["password"] = msg
	}
	if len(errs) > 0 {
		failFields(w, errs)
		return
	}
	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		internal(w, r, err)
		return
	}
	u, err := s.store.CreateUser(r.Context(), body.Email, body.Name, body.Role, hash)
	if errors.Is(err, store.ErrConflict) {
		failFields(w, schema.Errors{"email": "Email sudah terdaftar."})
		return
	}
	if err != nil {
		internal(w, r, err)
		return
	}
	s.store.Audit(r.Context(), &admin, "user.create", u.Email, u.Role)
	writeJSON(w, http.StatusCreated, u)
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request, admin store.User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	target, err := s.store.UserByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusNotFound, "Pengguna tidak ditemukan.")
		return
	} else if err != nil {
		internal(w, r, err)
		return
	}
	var body struct {
		Name     *string `json:"name"`
		Role     *string `json:"role"`
		Active   *bool   `json:"active"`
		Password *string `json:"password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	upd := store.UserUpdate{Active: body.Active}
	errs := schema.Errors{}
	if body.Name != nil {
		n := strings.TrimSpace(*body.Name)
		if n == "" || len(n) > 100 {
			errs["name"] = "Nama wajib diisi (maks. 100 karakter)."
		}
		upd.Name = &n
	}
	if body.Role != nil && !validRole(*body.Role) {
		errs["role"] = "Pilih peran Admin atau Editor."
	}
	upd.Role = body.Role
	if body.Password != nil && *body.Password != "" {
		if msg := auth.CheckPasswordPolicy(*body.Password); msg != "" {
			errs["password"] = msg
		} else if hash, err := auth.HashPassword(*body.Password); err == nil {
			upd.Hash = &hash
		} else {
			internal(w, r, err)
			return
		}
	}
	if len(errs) > 0 {
		failFields(w, errs)
		return
	}
	demoting := (upd.Role != nil && *upd.Role != "admin") || (upd.Active != nil && !*upd.Active)
	if target.ID == admin.ID && demoting {
		fail(w, http.StatusBadRequest, "Anda tidak bisa menurunkan peran atau menonaktifkan akun sendiri.")
		return
	}
	if target.Role == "admin" && target.Active && demoting {
		if n, err := s.store.CountActiveAdmins(r.Context()); err != nil {
			internal(w, r, err)
			return
		} else if n <= 1 {
			fail(w, http.StatusBadRequest, "Minimal harus ada satu Admin aktif.")
			return
		}
	}
	if err := s.store.UpdateUser(r.Context(), id, upd); err != nil {
		internal(w, r, err)
		return
	}
	if upd.Hash != nil || (upd.Active != nil && !*upd.Active) || (upd.Role != nil && *upd.Role != target.Role) {
		_ = s.store.DeleteUserSessions(r.Context(), id, nil)
	}
	s.store.Audit(r.Context(), &admin, "user.update", target.Email, "")
	u, err := s.store.UserByID(r.Context(), id)
	if err != nil {
		internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request, admin store.User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if id == admin.ID {
		fail(w, http.StatusBadRequest, "Anda tidak bisa menghapus akun sendiri.")
		return
	}
	target, err := s.store.UserByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusNotFound, "Pengguna tidak ditemukan.")
		return
	} else if err != nil {
		internal(w, r, err)
		return
	}
	if target.Role == "admin" && target.Active {
		if n, err := s.store.CountActiveAdmins(r.Context()); err != nil {
			internal(w, r, err)
			return
		} else if n <= 1 {
			fail(w, http.StatusBadRequest, "Minimal harus ada satu Admin aktif.")
			return
		}
	}
	if err := s.store.DeleteUser(r.Context(), id); err != nil {
		internal(w, r, err)
		return
	}
	s.store.Audit(r.Context(), &admin, "user.delete", target.Email, "")
	w.WriteHeader(http.StatusNoContent)
}
