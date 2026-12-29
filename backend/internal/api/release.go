package api

import (
	"errors"
	"net/http"
	"slices"
	"sort"

	"github.com/gr-tech/grt-cms/internal/schema"
	"github.com/gr-tech/grt-cms/internal/store"
)

type pendingEntry struct {
	ID         int64   `json:"id"`
	Collection string  `json:"collection"`
	Label      string  `json:"label"`
	Title      string  `json:"title"`
	Image      string  `json:"image"`
	Change     string  `json:"change"` // new | changed | removed, seen from production
	DevAt      *string `json:"devAt"`
}

type pendingOrder struct {
	Collection string `json:"collection"`
	Label      string `json:"label"`
}

type pendingList struct {
	Entries []pendingEntry `json:"entries"`
	Orders  []pendingOrder `json:"orders"`
}

// pendingRelease lists everything that differs between development and production.
func pendingRelease(entries []store.Entry) pendingList {
	out := pendingList{Entries: []pendingEntry{}, Orders: []pendingOrder{}}
	for _, c := range schema.Definition.Collections {
		var both []store.Entry // on both sites, in working order
		for _, e := range entries {
			if e.Collection != c.Key {
				continue
			}
			dev, slug, onDev := e.DevData()
			live, liveSlug, onLive := e.PublishedData()
			if onDev && onLive {
				both = append(both, e)
			}
			if !e.Pending {
				continue
			}
			p := pendingEntry{ID: e.ID, Collection: c.Key, Label: c.Label, Change: "changed", DevAt: e.DevAt}
			if !onLive {
				p.Change = "new"
			}
			if !onDev {
				p.Change, dev, slug = "removed", live, liveSlug
			}
			p.Title, p.Image = titleOr(c, dev, slug), schema.ImageOf(c, dev)
			out.Entries = append(out.Entries, p)
		}
		if !sort.SliceIsSorted(both, func(i, j int) bool { return both[i].LivePosition() < both[j].LivePosition() }) {
			out.Orders = append(out.Orders, pendingOrder{Collection: c.Key, Label: c.Label})
		}
	}
	return out
}

func (s *Server) listPending(w http.ResponseWriter, r *http.Request, _ store.User) {
	entries, err := s.store.AllEntries(r.Context())
	if err != nil {
		internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, pendingRelease(entries))
}

// release copies the chosen entries and orders from development to production.
func (s *Server) release(w http.ResponseWriter, r *http.Request, u store.User) {
	var body struct {
		// The version the user reviewed, so a newer one is not released unseen.
		Entries []struct {
			ID    int64   `json:"id"`
			DevAt *string `json:"devAt"`
		} `json:"entries"`
		Orders []string `json:"orders"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if len(body.Entries)+len(body.Orders) == 0 {
		fail(w, http.StatusBadRequest, "Pilih minimal satu perubahan.")
		return
	}
	entries, err := s.store.AllEntries(r.Context())
	if err != nil {
		internal(w, r, err)
		return
	}
	pending := pendingRelease(entries)
	var ids []int64
	var titles []string
	for _, want := range body.Entries {
		i := slices.IndexFunc(pending.Entries, func(p pendingEntry) bool { return p.ID == want.ID })
		if i < 0 || !sameTime(pending.Entries[i].DevAt, want.DevAt) {
			fail(w, http.StatusConflict, "Ada konten yang berubah sejak daftar ini dibuka. Muat ulang, lalu periksa lagi.")
			return
		}
		p := pending.Entries[i]
		e := entries[slices.IndexFunc(entries, func(e store.Entry) bool { return e.ID == p.ID })]
		c, _ := schema.Find(p.Collection)
		if data, _, ok := e.DevData(); ok {
			if _, errs := schema.Normalize(c, data, true); len(errs) > 0 {
				fail(w, http.StatusUnprocessableEntity, "Isian belum lengkap di "+p.Label+": "+p.Title+". Lengkapi dan publish ulang ke Development.")
				return
			}
		}
		ids = append(ids, p.ID)
		titles = append(titles, p.Label+": "+p.Title)
	}
	for _, key := range body.Orders {
		c, ok := schema.Find(key)
		if !ok || c.Kind != schema.KindCollection {
			fail(w, http.StatusBadRequest, "Koleksi tidak ditemukan.")
			return
		}
		titles = append(titles, "Urutan "+c.Label)
	}
	err = s.store.Release(r.Context(), ids, body.Orders, u.ID)
	if errors.Is(err, store.ErrConflict) {
		fail(w, http.StatusConflict, "Ada dua entri dengan slug yang sama di Production. Publish kedua entri itu bersamaan.")
		return
	}
	if err != nil {
		internal(w, r, err)
		return
	}
	for _, t := range titles {
		s.store.Audit(r.Context(), &u, "entry.release", t, siteNames[production])
	}
	s.contentChanged(true)
	w.WriteHeader(http.StatusNoContent)
}

func sameTime(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
