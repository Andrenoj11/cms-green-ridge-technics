package api

import (
	"errors"
	"net/http"
	"slices"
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
	DevStatus string  `json:"devStatus"`
	Pending   bool    `json:"pending"`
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
			Status: e.Status, DevStatus: e.DevStatus, Pending: e.Pending, Position: e.Position, UpdatedAt: e.UpdatedAt, UpdatedBy: e.UpdatedBy, Published: e.PublishedAt,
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

// Sites an entry can be published to. Production always includes development,
// so the development site never falls behind.
const (
	development = "development"
	production  = "production"
	everywhere  = "all"
)

var siteNames = map[string]string{development: "Development", production: "Production", everywhere: "Development dan Production"}

// targetOf reads ?target=, which must be one of allowed; the first is the default.
func targetOf(w http.ResponseWriter, r *http.Request, allowed ...string) (string, bool) {
	t := r.URL.Query().Get("target")
	if t == "" {
		return allowed[0], true
	}
	if !slices.Contains(allowed, t) {
		fail(w, http.StatusBadRequest, "Tujuan publish tidak dikenal.")
		return "", false
	}
	return t, true
}

// publishEntry publishes the request body when given, otherwise the stored draft.
func (s *Server) publishEntry(w http.ResponseWriter, r *http.Request, u store.User) {
	target, ok := targetOf(w, r, production, development)
	if !ok {
		return
	}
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
	publish := s.store.Publish
	if target == development {
		publish = s.store.PublishDev
	}
	err := publish(r.Context(), e.ID, slugFor(c, body.Slug), data, u.ID)
	if errors.Is(err, store.ErrConflict) {
		failFields(w, schema.Errors{"slug": "Slug sudah dipakai entri lain."})
		return
	}
	if err != nil {
		internal(w, r, err)
		return
	}
	s.store.Audit(r.Context(), &u, "entry.publish", c.Label+": "+titleOr(c, data, body.Slug), siteNames[target])
	s.contentChanged(target == production)
	s.respondEntry(w, r, e.ID)
}

func (s *Server) unpublishEntry(w http.ResponseWriter, r *http.Request, u store.User) {
	target, ok := targetOf(w, r, everywhere, production, development)
	if !ok {
		return
	}
	e, c, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	if c.Kind == schema.KindSingleton {
		fail(w, http.StatusBadRequest, "Konten tunggal tidak bisa di-unpublish.")
		return
	}
	if target != development {
		if err := s.store.Unpublish(r.Context(), e.ID, u.ID); err != nil {
			internal(w, r, err)
			return
		}
	}
	if target != production {
		if err := s.store.UnpublishDev(r.Context(), e.ID, u.ID); err != nil {
			internal(w, r, err)
			return
		}
	}
	s.store.Audit(r.Context(), &u, "entry.unpublish", c.Label+": "+titleOr(c, e.Data, e.Slug), siteNames[target])
	s.contentChanged(target != development)
	s.respondEntry(w, r, e.ID)
}

// discardDraft resets the draft to the version on the given site.
func (s *Server) discardDraft(w http.ResponseWriter, r *http.Request, u store.User) {
	target, ok := targetOf(w, r, production, development)
	if !ok {
		return
	}
	e, c, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	status := e.Status
	if target == development {
		status = e.DevStatus
	}
	if status != "changed" {
		fail(w, http.StatusBadRequest, "Tidak ada perubahan draft untuk dibatalkan.")
		return
	}
	err := s.store.DiscardDraft(r.Context(), e.ID, target == development, u.ID)
	if errors.Is(err, store.ErrConflict) {
		fail(w, http.StatusConflict, "Slug versi sebelumnya sudah dipakai entri lain.")
		return
	}
	if err != nil {
		internal(w, r, err)
		return
	}
	s.store.Audit(r.Context(), &u, "entry.discard", c.Label+": "+titleOr(c, e.Data, e.Slug), siteNames[target])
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
	if e.Status != "draft" || e.DevStatus != "draft" {
		s.contentChanged(e.Status != "draft")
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
	s.store.Audit(r.Context(), &u, "entry.reorder", c.Label, siteNames[development])
	s.contentChanged(false)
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

// contentChanged drops the cached content and asks the development site to
// refresh, and production too when it is affected.
func (s *Server) contentChanged(production bool) {
	s.devBundle.invalidate()
	s.notifyDev.Notify()
	if production {
		s.bundle.invalidate()
		s.notify.Notify()
	}
}
