package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gr-tech/grt-cms/internal/auth"
	"github.com/gr-tech/grt-cms/internal/config"
	"github.com/gr-tech/grt-cms/internal/db"
	"github.com/gr-tech/grt-cms/internal/revalidate"
	"github.com/gr-tech/grt-cms/internal/storage"
	"github.com/gr-tech/grt-cms/internal/store"
)

type env struct {
	t   *testing.T
	srv *httptest.Server
	st  *store.Store
}

func setup(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	database, err := db.Open(context.Background(), filepath.Join(dir, "cms.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	cfg := config.Config{StorageDriver: "local", LocalMediaDir: filepath.Join(dir, "media"), MediaPublicURL: "http://cms.test/files", MaxUploadBytes: 1 << 20, MaxImageWidth: 800, DevToken: devToken}
	cfg.SessionTTL, cfg.IdleTimeout = 3600e9, 3600e9
	sto, err := storage.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	st := store.New(database)
	admin := fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>admin</title>")}}
	s := New(cfg, st, sto, revalidate.New("", "", ""), revalidate.New("", "", ""), admin)
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	for _, u := range []struct{ email, role string }{{"admin@test.id", "admin"}, {"editor@test.id", "editor"}} {
		hash, _ := auth.HashPassword("password-123")
		if _, err := st.CreateUser(context.Background(), u.email, u.role, u.role, hash); err != nil {
			t.Fatal(err)
		}
	}
	return &env{t: t, srv: srv, st: st}
}

func (e *env) client(email string) *http.Client {
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	if email != "" {
		if code, _ := e.do(c, "POST", "/api/auth/login", map[string]string{"email": email, "password": "password-123"}); code != 200 {
			e.t.Fatalf("login %s: %d", email, code)
		}
	}
	return c
}

func (e *env) do(c *http.Client, method, path string, body any) (int, map[string]any) {
	e.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	raw, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func TestPublishFlow(t *testing.T) {
	e := setup(t)
	editor := e.client("editor@test.id")

	code, created := e.do(editor, "POST", "/api/collections/articles/entries", map[string]any{
		"slug": "hello-cms",
		"data": map[string]any{"title": map[string]any{"id": "Halo CMS", "en": "Hello CMS"}},
	})
	if code != http.StatusCreated || created["status"] != "draft" {
		t.Fatalf("create: %d %v", code, created)
	}
	id := int(created["id"].(float64))

	// Drafts are not public.
	if _, pub := e.do(http.DefaultClient, "GET", "/api/public/content", nil); len(pub["collections"].(map[string]any)["articles"].([]any)) != 0 {
		t.Fatal("draft leaked into public content")
	}

	// Publishing enforces required fields.
	code, res := e.do(editor, "POST", "/api/entries/"+itoa(id)+"/publish", nil)
	if code != http.StatusUnprocessableEntity || res["fields"].(map[string]any)["excerpt.id"] == nil {
		t.Fatalf("publish incomplete: %d %v", code, res)
	}

	full := map[string]any{
		"title": map[string]any{"id": "Halo CMS", "en": "Hello CMS"}, "excerpt": map[string]any{"id": "Ringkas"},
		"category": map[string]any{"id": "Kategori"}, "image": "http://cms.test/files/x.jpg", "read": 3,
		"paragraphs": []any{map[string]any{"id": "Isi"}},
	}
	code, res = e.do(editor, "POST", "/api/entries/"+itoa(id)+"/publish", map[string]any{"slug": "hello-cms", "data": full})
	if code != 200 || res["status"] != "published" {
		t.Fatalf("publish: %d %v", code, res)
	}

	_, pub := e.do(http.DefaultClient, "GET", "/api/public/content", nil)
	articles := pub["collections"].(map[string]any)["articles"].([]any)
	if len(articles) != 1 {
		t.Fatalf("expected 1 public article, got %d", len(articles))
	}
	a := articles[0].(map[string]any)
	if a["slug"] != "hello-cms" || a["title"].(map[string]any)["ar"] != "Halo CMS" {
		t.Fatalf("public article wrong (slug / locale fallback): %v", a)
	}

	// A saved draft changes status but not the public version.
	full["title"] = map[string]any{"id": "Judul baru"}
	if code, res = e.do(editor, "PUT", "/api/entries/"+itoa(id), map[string]any{"slug": "hello-cms", "data": full}); res["status"] != "changed" {
		t.Fatalf("save draft: %d %v", code, res)
	}
	_, pub = e.do(http.DefaultClient, "GET", "/api/public/content", nil)
	if got := pub["collections"].(map[string]any)["articles"].([]any)[0].(map[string]any)["title"].(map[string]any)["id"]; got != "Halo CMS" {
		t.Fatalf("draft changed public content: %v", got)
	}

	if code, _ = e.do(editor, "POST", "/api/entries/"+itoa(id)+"/unpublish", nil); code != 200 {
		t.Fatalf("unpublish: %d", code)
	}
	_, pub = e.do(http.DefaultClient, "GET", "/api/public/content", nil)
	if n := len(pub["collections"].(map[string]any)["articles"].([]any)); n != 0 {
		t.Fatalf("unpublished entry still public")
	}
}

func TestAccessControl(t *testing.T) {
	e := setup(t)
	anon := e.client("")
	if code, _ := e.do(anon, "GET", "/api/schema", nil); code != http.StatusUnauthorized {
		t.Fatalf("anonymous schema: %d", code)
	}
	editor := e.client("editor@test.id")
	if code, _ := e.do(editor, "GET", "/api/users", nil); code != http.StatusForbidden {
		t.Fatalf("editor users: %d", code)
	}
	admin := e.client("admin@test.id")
	if code, _ := e.do(admin, "GET", "/api/users", nil); code != 200 {
		t.Fatalf("admin users: %d", code)
	}
	// The only admin cannot remove their own role.
	if code, _ := e.do(admin, "PATCH", "/api/users/1", map[string]any{"role": "editor"}); code != http.StatusBadRequest {
		t.Fatalf("self demotion: %d", code)
	}
	// Wrong password.
	if code, _ := e.do(anon, "POST", "/api/auth/login", map[string]string{"email": "admin@test.id", "password": "nope-nope-nope"}); code != http.StatusUnauthorized {
		t.Fatalf("bad login: %d", code)
	}
	// Cross-site writes are refused even with a valid session.
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/auth/logout", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	resp, err := admin.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-site request: %d", resp.StatusCode)
	}
	// Logout ends the session.
	e.do(admin, "POST", "/api/auth/logout", nil)
	if code, _ := e.do(admin, "GET", "/api/auth/me", nil); code != http.StatusUnauthorized {
		t.Fatalf("after logout: %d", code)
	}
}

func TestSPAFallback(t *testing.T) {
	e := setup(t)
	resp, err := http.Get(e.srv.URL + "/c/services/12")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !bytes.Contains(body, []byte("<title>admin</title>")) {
		t.Fatalf("client route should serve index.html: %d", resp.StatusCode)
	}
	if resp.Header.Get("Content-Security-Policy") == "" {
		t.Fatal("missing CSP header")
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

// A PDF of an unpublished certificate must never show up in the public content.
func TestDocuments(t *testing.T) {
	e := setup(t)
	c := e.client("editor@test.id")
	upload := func(name, body string) (int, store.Media) {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		part, _ := w.CreateFormFile("file", name)
		_, _ = io.WriteString(part, body)
		w.Close()
		resp, err := c.Post(e.srv.URL+"/api/media", w.FormDataContentType(), &buf)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var m store.Media
		_ = json.NewDecoder(resp.Body).Decode(&m)
		return resp.StatusCode, m
	}
	status, pdf := upload("Sertifikat SBU.pdf", "%PDF-1.4\n1 0 obj\n<< >>\nendobj\n%%EOF\n")
	if status != http.StatusCreated || pdf.Mime != "application/pdf" || !strings.HasSuffix(pdf.URL, "sertifikat-sbu.pdf") {
		t.Fatalf("upload pdf: %d %+v", status, pdf)
	}
	for name, body := range map[string]string{
		"script":    "%PDF-1.4\n<< /OpenAction << /S /JavaScript /JS (app.alert(1)) >> >>\n%%EOF",
		"truncated": "%PDF-1.4\n1 0 obj",
		"html":      "<html>%PDF-1.4 %%EOF</html>",
	} {
		if status, _ := upload(name+".pdf", body); status != http.StatusUnprocessableEntity {
			t.Errorf("%s: got %d, want 422", name, status)
		}
	}

	resp, err := http.Get(e.srv.URL + "/files/" + strings.TrimPrefix(pdf.URL, "http://cms.test/files/"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/pdf" || resp.Header.Get("X-Robots-Tag") != "noindex" || strings.Contains(resp.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("serve pdf: %d %v", resp.StatusCode, resp.Header)
	}

	ctx := context.Background()
	loc := map[string]any{"id": "SBU"}
	entry, err := e.st.CreateEntry(ctx, "credentials", "sbu", map[string]any{"scope": "company", "name": loc, "issuer": "LPJK", "file": pdf.URL, "validUntil": "2020-01-01"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	public := func() string {
		resp, err := http.Get(e.srv.URL + "/api/public/content")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}
	if strings.Contains(public(), pdf.URL) {
		t.Error("public content reveals the PDF of a draft")
	}
	if err := e.st.Publish(ctx, entry.ID, "sbu", entry.Data, 0); err != nil {
		t.Fatal(err)
	}
	// Changed by "another process": the audit entry alone must refresh the cached response.
	e.st.Audit(ctx, nil, "import", "test", "")
	if body := public(); !strings.Contains(body, pdf.URL) || !strings.Contains(body, `"size":`) {
		t.Error("public content lacks the published PDF")
	}
	resp, err = c.Get(e.srv.URL + "/api/collections/credentials/entries")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if b, _ := io.ReadAll(resp.Body); !strings.Contains(string(b), `"expired":true`) {
		t.Errorf("expired certificate is not flagged: %s", b)
	}
}
