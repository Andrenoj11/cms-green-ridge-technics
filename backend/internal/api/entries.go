package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/gr-tech/grt-cms/internal/schema"
	"github.com/gr-tech/grt-cms/internal/store"
)

func (s *Server) getSchema(w http.ResponseWriter, r *http.Request, _ store.User) {
	writeJSON(w, http.StatusOK, schema.Definition)
}

func collectionOf(w http.ResponseWriter, key string, kind schema.Kind) (schema.Collection, bool) {
	c, ok := schema.Find(key)
	if !ok || (kind != "" && c.Kind != kind) {
		fail(w, http.StatusNotFound, "Koleksi tidak ditemukan.")
		return c, false
	}
	return c, true
}

// jakarta is the time zone in which expiry dates end (UTC+7, no daylight saving).
var jakarta = time.FixedZone("WIB", 7*3600)

type entrySummary struct {
	ID        int64   `json:"id"`
	Slug      string  `json:"slug"`
	Title     string  `json:"title"`
	Image     string  `json:"image"`
	Status    string  `json:"status"`
	Position  int     `json:"position"`
	UpdatedAt string  `json:"updatedAt"`
	UpdatedBy string  `json:"updatedBy"`
	Published *string `json:"publishedAt"`
	Expired   bool    `json:"expired,omitempty"`
}

func (s *Server) listEntries(w http.ResponseWriter, r *http.Request, _ store.User) {
	c, ok := collectionOf(w, r.PathValue("collection"), schema.KindCollection)
	if !ok {
		return
	}
	entries, err := s.store.ListEntries(r.Context(), c.Key)
	if err != nil {
		internal(w, r, err)
		return
	}
	out := make([]entrySummary, 0, len(entries))
	today := time.Now().In(jakarta).Format(time.DateOnly)
	for _, e := range entries {
		out = append(out, entrySummary{
			ID: e.ID, Slug: e.Slug, Title: schema.Title(c, e.Data), Image: schema.ImageOf(c, e.Data),
			Status: e.Status, Position: e.Position, UpdatedAt: e.UpdatedAt, UpdatedBy: e.UpdatedBy, Published: e.PublishedAt,
			Expired: schema.Expired(c, e.Data, today),
		})
	}
	writeJSON(w, http.StatusOK, out)
}

type entryBody struct {
	Slug string         `json:"slug"`
	Data map[string]any `json:"data"`
}

// validate normalises the body for the collection. strict enforces required fields (publishing).
func validate(c schema.Collection, b entryBody, strict bool) (map[string]any, schema.Errors) {
	data, errs := schema.Normalize(c, b.Data, strict)
	if c.HasSlug {
		if msg := schema.ValidateSlug(b.Slug); msg != "" {
			errs["slug"] = msg
		}
	}
	return data, errs
}

func slugFor(c schema.Collection, slug string) string {
	if c.HasSlug {
		return slug
	}
	return ""
}

func (s *Server) createEntry(w http.ResponseWriter, r *http.Request, u store.User) {
	c, ok := collectionOf(w, r.PathValue("collection"), schema.KindCollection)
	if !ok {
		return
	}
	var body entryBody
	if !readJSON(w, r, &body) {
		return
	}
	data, errs := validate(c, body, false)
	if len(errs) > 0 {
		failFields(w, errs)
		return
	}
	e, err := s.store.CreateEntry(r.Context(), c.Key, slugFor(c, body.Slug), data, u.ID)
	if errors.Is(err, store.ErrConflict) {
		failFields(w, schema.Errors{"slug": "Slug sudah dipakai entri lain."})
		return
	}
	if err != nil {
		internal(w, r, err)
		return
	}
	s.store.Audit(r.Context(), &u, "entry.create", c.Label+": "+schema.Title(c, data), "")
	writeJSON(w, http.StatusCreated, e)
}

func (s *Server) getSingleton(w http.ResponseWriter, r *http.Request, u store.User) {
	c, ok := collectionOf(w, r.PathValue("collection"), schema.KindSingleton)
	if !ok {
		return
	}
	e, err := s.store.Singleton(r.Context(), c.Key)
	if errors.Is(err, store.ErrNotFound) {
		empty, _ := schema.Normalize(c, nil, false)
		e, err = s.store.CreateEntry(r.Context(), c.Key, "", empty, u.ID)
	}
	if err != nil {
		internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func (s *Server) loadEntry(w http.ResponseWriter, r *http.Request) (store.Entry, schema.Collection, bool) {
	id, ok := pathID(w, r)
	if !ok {
		return store.Entry{}, schema.Collection{}, false
	}
	e, err := s.store.Entry(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusNotFound, "Entri tidak ditemukan.")
		return e, schema.Collection{}, false
	}
	if err != nil {
		internal(w, r, err)
		return e, schema.Collection{}, false
	}
	c, ok := schema.Find(e.Collection)
	if !ok {
		fail(w, http.StatusNotFound, "Koleksi entri ini sudah tidak ada di skema.")
		return e, c, false
	}
	return e, c, true
}

func (s *Server) getEntry(w http.ResponseWriter, r *http.Request, _ store.User) {
	if e, _, ok := s.loadEntry(w, r); ok {
		writeJSON(w, http.StatusOK, e)
	}
}

func (s *Server) saveEntry(w http.ResponseWriter, r *http.Request, u store.User) {
	e, c, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	var body entryBody
	if !readJSON(w, r, &body) {
		return
	}
	data, errs := validate(c, body, false)
	if len(errs) > 0 {
		failFields(w, errs)
		return
	}
	err := s.store.SaveDraft(r.Context(), e.ID, slugFor(c, body.Slug), data, u.ID)
	if errors.Is(err, store.ErrConflict) {
		failFields(w, schema.Errors{"slug": "Slug sudah dipakai entri lain."})
		return
	}
	if err != nil {
		internal(w, r, err)
		return
	}
	s.store.Audit(r.Context(), &u, "entry.save", c.Label+": "+titleOr(c, data, e.Slug), "")
	s.respondEntry(w, r, e.ID)
}

// publishEntry publishes the request body when given, otherwise the stored draft.
func (s *Server) publishEntry(w http.ResponseWriter, r *http.Request, u store.User) {
	e, c, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	body := entryBody{Slug: e.Slug, Data: e.Data}
	if r.ContentLength != 0 {
		if !readJSON(w, r, &body) {
			return
		}
	}
	data, errs := validate(c, body, true)
	if len(errs) > 0 {
		failFields(w, errs)
		return
	}
	err := s.store.Publish(r.Context(), e.ID, slugFor(c, body.Slug), data, u.ID)
	if errors.Is(err, store.ErrConflict) {
		failFields(w, schema.Errors{"slug": "Slug sudah dipakai entri lain."})
		return
	}
	if err != nil {
		internal(w, r, err)
		return
	}
	s.store.Audit(r.Context(), &u, "entry.publish", c.Label+": "+titleOr(c, data, body.Slug), "")
	s.contentChanged()
	s.respondEntry(w, r, e.ID)
}

func (s *Server) unpublishEntry(w http.ResponseWriter, r *http.Request, u store.User) {
	e, c, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	if c.Kind == schema.KindSingleton {
		fail(w, http.StatusBadRequest, "Konten tunggal tidak bisa di-unpublish.")
		return
	}
	if err := s.store.Unpublish(r.Context(), e.ID, u.ID); err != nil {
		internal(w, r, err)
		return
	}
	s.store.Audit(r.Context(), &u, "entry.unpublish", c.Label+": "+titleOr(c, e.Data, e.Slug), "")
	s.contentChanged()
	s.respondEntry(w, r, e.ID)
}

func (s *Server) discardDraft(w http.ResponseWriter, r *http.Request, u store.User) {
	e, c, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	if e.Status != "changed" {
		fail(w, http.StatusBadRequest, "Tidak ada perubahan draft untuk dibatalkan.")
		return
	}
	if err := s.store.DiscardDraft(r.Context(), e.ID, u.ID); err != nil {
		internal(w, r, err)
		return
	}
	s.store.Audit(r.Context(), &u, "entry.discard", c.Label+": "+titleOr(c, e.Data, e.Slug), "")
	s.respondEntry(w, r, e.ID)
}

func (s *Server) deleteEntry(w http.ResponseWriter, r *http.Request, u store.User) {
	e, c, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	if c.Kind == schema.KindSingleton {
		fail(w, http.StatusBadRequest, "Konten tunggal tidak bisa dihapus.")
		return
	}
	if err := s.store.DeleteEntry(r.Context(), e.ID); err != nil {
		internal(w, r, err)
		return
	}
	s.store.Audit(r.Context(), &u, "entry.delete", c.Label+": "+titleOr(c, e.Data, e.Slug), "")
	if e.Status != "draft" {
		s.contentChanged()
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) reorder(w http.ResponseWriter, r *http.Request, u store.User) {
	c, ok := collectionOf(w, r.PathValue("collection"), schema.KindCollection)
	if !ok {
		return
	}
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if len(body.IDs) == 0 || len(body.IDs) > 1000 {
		fail(w, http.StatusBadRequest, "Daftar urutan tidak valid.")
		return
	}
	if err := s.store.Reorder(r.Context(), c.Key, body.IDs); errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusBadRequest, "Ada entri yang bukan milik koleksi ini.")
		return
	} else if err != nil {
		internal(w, r, err)
		return
	}
	s.store.Audit(r.Context(), &u, "entry.reorder", c.Label, "")
	s.contentChanged()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) respondEntry(w http.ResponseWriter, r *http.Request, id int64) {
	e, err := s.store.Entry(r.Context(), id)
	if err != nil {
		internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func titleOr(c schema.Collection, data map[string]any, fallback string) string {
	if t := schema.Title(c, data); t != "" {
		return t
	}
	if fallback != "" {
		return fallback
	}
	return c.Label
}

// contentChanged drops the cached public bundle and asks the landing page to refresh.
func (s *Server) contentChanged() {
	s.bundle.invalidate()
	s.notify.Notify()
}
