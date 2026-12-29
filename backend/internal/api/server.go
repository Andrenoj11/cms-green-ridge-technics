// Package api serves the CMS JSON API, the public content API and the admin panel.
package api

import (
	"context"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gr-tech/grt-cms/internal/config"
	"github.com/gr-tech/grt-cms/internal/revalidate"
	"github.com/gr-tech/grt-cms/internal/storage"
	"github.com/gr-tech/grt-cms/internal/store"
)

type Server struct {
	cfg        config.Config
	store      *store.Store
	storage    storage.Storage
	notify     *revalidate.Notifier // production
	notifyDev  *revalidate.Notifier // development
	admin      fs.FS
	bundle     *bundleCache // production
	devBundle  *bundleCache // development
	ipLimit    *limiter
	emailLimit *limiter
}

func New(cfg config.Config, st *store.Store, sto storage.Storage, n, dev *revalidate.Notifier, admin fs.FS) *Server {
	return &Server{
		cfg: cfg, store: st, storage: sto, notify: n, notifyDev: dev, admin: admin,
		bundle:     &bundleCache{},
		devBundle:  &bundleCache{},
		ipLimit:    newLimiter(30, 15*time.Minute),
		emailLimit: newLimiter(8, 15*time.Minute),
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", s.health)

	// Public, read-only content for the landing page.
	mux.HandleFunc("GET /api/public/content", s.publicContent)
	// The same for the development site; needs DEVELOPMENT_TOKEN.
	mux.HandleFunc("GET /api/development/content", s.developmentContent)

	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("POST /api/auth/logout", s.logout)
	mux.HandleFunc("GET /api/auth/me", s.withUser(s.me))
	mux.HandleFunc("POST /api/auth/password", s.withUser(s.changePassword))

	mux.HandleFunc("GET /api/schema", s.withUser(s.getSchema))
	mux.HandleFunc("GET /api/dashboard", s.withUser(s.dashboard))

	mux.HandleFunc("GET /api/collections/{collection}/entries", s.withUser(s.listEntries))
	mux.HandleFunc("POST /api/collections/{collection}/entries", s.withUser(s.createEntry))
	mux.HandleFunc("PUT /api/collections/{collection}/order", s.withUser(s.reorder))
	mux.HandleFunc("GET /api/singletons/{collection}", s.withUser(s.getSingleton))
	mux.HandleFunc("GET /api/entries/{id}", s.withUser(s.getEntry))
	mux.HandleFunc("PUT /api/entries/{id}", s.withUser(s.saveEntry))
	mux.HandleFunc("POST /api/entries/{id}/publish", s.withUser(s.publishEntry))
	mux.HandleFunc("POST /api/entries/{id}/unpublish", s.withUser(s.unpublishEntry))
	mux.HandleFunc("POST /api/entries/{id}/discard", s.withUser(s.discardDraft))
	mux.HandleFunc("DELETE /api/entries/{id}", s.withUser(s.deleteEntry))

	mux.HandleFunc("GET /api/release", s.withUser(s.listPending))
	mux.HandleFunc("POST /api/release", s.withUser(s.release))

	mux.HandleFunc("GET /api/media", s.withUser(s.listMedia))
	mux.HandleFunc("POST /api/media", s.withUser(s.uploadMedia))
	mux.HandleFunc("PATCH /api/media/{id}", s.withUser(s.updateMedia))
	mux.HandleFunc("DELETE /api/media/{id}", s.withUser(s.deleteMedia))

	mux.HandleFunc("GET /api/users", s.withAdmin(s.listUsers))
	mux.HandleFunc("POST /api/users", s.withAdmin(s.createUser))
	mux.HandleFunc("PATCH /api/users/{id}", s.withAdmin(s.updateUser))
	mux.HandleFunc("DELETE /api/users/{id}", s.withAdmin(s.deleteUser))
	mux.HandleFunc("GET /api/audit", s.withAdmin(s.listAudit))

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		fail(w, http.StatusNotFound, "Endpoint tidak ditemukan.")
	})

	if dir := s.storage.LocalDir(); dir != "" {
		files := http.StripPrefix("/files/", http.FileServer(noListing{http.Dir(dir)}))
		mux.Handle("GET /files/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			if strings.HasSuffix(r.URL.Path, ".pdf") {
				// Browsers refuse to open their PDF viewer in a sandboxed response.
				w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
				w.Header().Set("X-Robots-Tag", "noindex")
			} else {
				w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
			}
			files.ServeHTTP(w, r)
		}))
	}

	mux.Handle("/", s.spa())

	csrf := http.NewCrossOriginProtection()
	csrf.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fail(w, http.StatusForbidden, "Permintaan lintas situs ditolak.")
	}))
	return s.recoverer(s.logRequests(s.securityHeaders(csrf.Handler(mux))))
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.DB.PingContext(ctx); err != nil {
		fail(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	imgSrc := "'self' data: blob:"
	if u, err := url.Parse(s.cfg.MediaPublicURL); err == nil && u.Host != "" {
		imgSrc += " " + u.Scheme + "://" + u.Host
	}
	csp := "default-src 'self'; img-src " + imgSrc + "; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; font-src 'self' data:; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		if !strings.HasPrefix(r.URL.Path, "/files/") {
			h.Set("Content-Security-Policy", csp)
		}
		if s.cfg.SecureCookies {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int)        { w.status = code; w.ResponseWriter.WriteHeader(code) }
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		slog.Info("http", "method", r.Method, "path", r.URL.Path, "status", sw.status, "ms", time.Since(start).Milliseconds())
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				slog.Error("panic", "path", r.URL.Path, "value", v)
				fail(w, http.StatusInternalServerError, "Terjadi kesalahan di server.")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// clientIP returns the caller's IP, using the proxy's X-Forwarded-For only when trusted.
func (s *Server) clientIP(r *http.Request) string {
	if s.cfg.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// noListing hides directory listings of the local media folder.
type noListing struct{ fs http.FileSystem }

func (n noListing) Open(name string) (http.File, error) {
	f, err := n.fs.Open(name)
	if err != nil {
		return nil, err
	}
	if st, err := f.Stat(); err == nil && st.IsDir() {
		f.Close()
		return nil, fs.ErrNotExist
	}
	return f, nil
}

// spa serves the embedded admin panel and falls back to index.html for client routes.
func (s *Server) spa() http.Handler {
	files := http.FileServerFS(s.admin)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			fail(w, http.StatusMethodNotAllowed, "Method tidak diizinkan.")
			return
		}
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p != "" {
			if st, err := fs.Stat(s.admin, p); err == nil && !st.IsDir() {
				if strings.HasPrefix(p, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		index, err := fs.ReadFile(s.admin, "index.html")
		if err != nil {
			http.Error(w, "Panel admin belum di-build. Jalankan: cd admin && npm run build", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(index)
	})
}
