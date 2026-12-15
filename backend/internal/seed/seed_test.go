package seed

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/gr-tech/grt-cms/internal/db"
	"github.com/gr-tech/grt-cms/internal/store"
)

// The embedded seed must pass strict (publish) validation for every entry.
func TestEmbeddedSeedPublishes(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, filepath.Join(t.TempDir(), "cms.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	st := store.New(database)
	n, err := Run(ctx, st, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if n < 20 {
		t.Fatalf("expected the full landing content, got %d entries", n)
	}
	if _, err := Run(ctx, st, nil, Options{}); err == nil {
		t.Fatal("seeding a non-empty database must fail without -force")
	}
}
