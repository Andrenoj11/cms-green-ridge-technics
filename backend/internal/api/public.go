package api

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gr-tech/grt-cms/internal/schema"
)

// Bundle is everything the landing page needs in one response.
type Bundle struct {
	GeneratedAt string                      `json:"generatedAt"`
	Locales     []string                    `json:"locales"`
	Singletons  map[string]map[string]any   `json:"singletons"`
	Collections map[string][]map[string]any `json:"collections"`
	Media       map[string]bundleMedia      `json:"media"`
}

type bundleMedia struct {
	Alt    map[string]string `json:"alt"`
	Width  int               `json:"width"`
	Height int               `json:"height"`
	Size   int64             `json:"size,omitempty"` // documents only
}

type bundleCache struct {
	mu      sync.Mutex
	body    []byte
	etag    string
	version int64
}

func (b *bundleCache) invalidate() {
	b.mu.Lock()
	b.body, b.etag = nil, ""
	b.mu.Unlock()
}

// buildBundle collects the content of the development or the production site.
func (s *Server) buildBundle(ctx context.Context, dev bool) (Bundle, error) {
	b := Bundle{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Locales:     schema.Locales,
		Singletons:  map[string]map[string]any{},
		Collections: map[string][]map[string]any{},
		Media:       map[string]bundleMedia{},
	}
	for _, c := range schema.Definition.Collections {
		if c.Kind == schema.KindCollection {
			b.Collections[c.Key] = []map[string]any{}
		}
	}
	entries, err := s.store.AllEntries(ctx)
	if err != nil {
		return b, err
	}
	if !dev {
		sort.SliceStable(entries, func(i, j int) bool { return entries[i].LivePosition() < entries[j].LivePosition() })
	}
	liveFiles := map[string]bool{}
	for _, e := range entries {
		c, ok := schema.Find(e.Collection)
		if !ok {
			continue
		}
		data, slug, live := e.PublishedData()
		if dev {
			data, slug, live = e.DevData()
		}
		if !live {
			continue
		}
		for _, u := range schema.FilesIn(c.Fields, data) {
			liveFiles[u] = true
		}
		data = schema.WithFallback(c.Fields, data)
		if c.Kind == schema.KindSingleton {
			b.Singletons[c.Key] = data
			continue
		}
		if c.HasSlug {
			data["slug"] = slug
		}
		b.Collections[c.Key] = append(b.Collections[c.Key], data)
	}
	media, err := s.store.AllMedia(ctx)
	if err != nil {
		return b, err
	}
	for _, m := range media {
		// This response is public, so it must not reveal documents of unpublished entries.
		if m.Mime == pdfMime {
			if liveFiles[m.URL] {
				b.Media[m.URL] = bundleMedia{Alt: map[string]string{}, Size: m.Size}
			}
			continue
		}
		alt := map[string]any{}
		for k, v := range m.Alt {
			alt[k] = v
		}
		filled := schema.WithFallback([]schema.Field{{Key: "alt", Type: schema.String, Localized: true}}, map[string]any{"alt": alt})["alt"].(map[string]any)
		out := map[string]string{}
		for k, v := range filled {
			out[k], _ = v.(string)
		}
		b.Media[m.URL] = bundleMedia{Alt: out, Width: m.Width, Height: m.Height}
	}
	return b, nil
}

func (s *Server) publicContent(w http.ResponseWriter, r *http.Request) {
	s.serveBundle(w, r, false)
}

// developmentContent may hold content that is not public yet, so it needs the token.
func (s *Server) developmentContent(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if s.cfg.DevToken == "" {
		fail(w, http.StatusNotFound, "Konten development belum diaktifkan.")
		return
	}
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	got, want := sha256.Sum256([]byte(token)), sha256.Sum256([]byte(s.cfg.DevToken))
	if subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
		fail(w, http.StatusUnauthorized, "Token tidak valid.")
		return
	}
	s.serveBundle(w, r, true)
}

func (s *Server) serveBundle(w http.ResponseWriter, r *http.Request, dev bool) {
	cache := s.bundle
	if dev {
		cache = s.devBundle
	}
	// CLI commands (seed, import) change content from another process and log it.
	version, err := s.store.LastAuditID(r.Context())
	if err != nil {
		internal(w, r, err)
		return
	}
	cache.mu.Lock()
	body, etag, cached := cache.body, cache.etag, cache.version
	cache.mu.Unlock()
	if body == nil || cached != version {
		b, err := s.buildBundle(r.Context(), dev)
		if err != nil {
			internal(w, r, err)
			return
		}
		raw, err := json.Marshal(b)
		if err != nil {
			internal(w, r, err)
			return
		}
		sum := sha256.Sum256(raw)
		body, etag = raw, `"`+hex.EncodeToString(sum[:12])+`"`
		cache.mu.Lock()
		cache.body, cache.etag, cache.version = body, etag, version
		cache.mu.Unlock()
	}
	w.Header().Set("ETag", etag)
	if !dev {
		w.Header().Set("Cache-Control", "public, max-age=60, stale-while-revalidate=600")
		w.Header().Set("Access-Control-Allow-Origin", "*")
	}
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(body)
}
