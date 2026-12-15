package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"
)

// Jobs created before 002 get the apply link and dates of the careers singleton,
// in both draft and published data, without turning published jobs into "changed".
func TestJobApplyLinksMigration(t *testing.T) {
	ctx := context.Background()
	database, err := Open(ctx, filepath.Join(t.TempDir(), "cms.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := database.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	insert := func(collection, slug, draft string, published any) {
		exec(`INSERT INTO entries (collection, slug, draft, published, published_slug, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, 'now', 'now')`, collection, slug, draft, published, slug)
	}
	careers := `{"applyUrl":"https://example.com/old-form","datePosted":"2026-12-08","validThrough":"2027-02-06"}`
	live := `{"title":"Proposal Engineer"}`
	insert("careers", "", careers, careers)
	insert("jobs", "proposal-engineer", live, live)
	insert("jobs", "draft-only", `{"title":"Draft"}`, nil)
	insert("services", "testing", `{"number":"01"}`, `{"number":"01"}`)

	// Replay 002 on the old-shaped data.
	exec(`DELETE FROM schema_migrations WHERE name = '002_job_apply_links.sql'`)
	if err := migrate(ctx, database); err != nil {
		t.Fatal(err)
	}

	row := func(slug string) (draft string, published sql.NullString) {
		t.Helper()
		if err := database.QueryRowContext(ctx, `SELECT draft, published FROM entries WHERE slug = ?`, slug).Scan(&draft, &published); err != nil {
			t.Fatal(err)
		}
		return draft, published
	}
	want := map[string]string{"title": "Proposal Engineer", "applyUrl": "https://example.com/old-form", "datePosted": "2026-12-08", "validThrough": "2027-02-06"}

	draft, published := row("proposal-engineer")
	if !published.Valid || published.String != draft {
		t.Fatalf("published job must stay identical to its draft:\n draft     %s\n published %s", draft, published.String)
	}
	var got map[string]string
	if err := json.Unmarshal([]byte(draft), &got); err != nil {
		t.Fatal(err)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}

	draft, published = row("draft-only")
	if published.Valid {
		t.Errorf("unpublished job must stay unpublished, got %s", published.String)
	}
	if err := json.Unmarshal([]byte(draft), &got); err != nil || got["applyUrl"] != want["applyUrl"] {
		t.Errorf("draft-only job should get the apply link, got %s", draft)
	}

	if draft, _ := row("testing"); draft != `{"number":"01"}` {
		t.Errorf("other collections must not change, got %s", draft)
	}
	var n int
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM entries WHERE collection = 'careers'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("careers row must be kept for rollbacks, count=%d err=%v", n, err)
	}
}
