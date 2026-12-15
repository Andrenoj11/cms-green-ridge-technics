package store_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gr-tech/grt-cms/internal/db"
	"github.com/gr-tech/grt-cms/internal/store"
)

func TestRebaseMediaURL(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, filepath.Join(t.TempDir(), "cms.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	st := store.New(database)

	const oldURL = "https://187.124.139.202/files/uploads/2026/12/abc-hero.jpg"
	const other = "https://187.124.139.2020/files/x.jpg" // shares a prefix but is another host
	m, err := st.CreateMedia(ctx, store.Media{StorageKey: "uploads/2026/12/abc-hero.jpg", URL: oldURL, Filename: "hero.jpg", Mime: "image/jpeg"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	e, err := st.CreateEntry(ctx, "gallery", "", map[string]any{"image": oldURL, "other": other}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Publish(ctx, e.ID, "", map[string]any{"image": oldURL, "other": other}, 0); err != nil {
		t.Fatal(err)
	}

	nm, ne, err := st.RebaseMediaURL(ctx, "https://187.124.139.202/files/", "https://cms.example.com/files/")
	if err != nil {
		t.Fatal(err)
	}
	if nm != 1 || ne != 1 {
		t.Fatalf("updated %d media and %d entries, want 1 and 1", nm, ne)
	}
	const newURL = "https://cms.example.com/files/uploads/2026/12/abc-hero.jpg"
	if got, _ := st.MediaByID(ctx, m.ID); got.URL != newURL {
		t.Fatalf("media url = %q", got.URL)
	}
	var draft, published string
	if err := database.QueryRowContext(ctx, `SELECT draft, published FROM entries WHERE id = ?`, e.ID).Scan(&draft, &published); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{draft, published} {
		if !strings.Contains(raw, newURL) || strings.Contains(raw, "187.124.139.202/") {
			t.Fatalf("entry not rewritten: %s", raw)
		}
	}
	if !strings.Contains(draft, other) || !strings.Contains(published, other) {
		t.Fatalf("unrelated URL was changed: %s %s", draft, published)
	}
}
