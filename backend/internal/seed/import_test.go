package seed

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gr-tech/grt-cms/internal/db"
	"github.com/gr-tech/grt-cms/internal/schema"
	"github.com/gr-tech/grt-cms/internal/store"
)

func importSetup(t *testing.T, content string) (*store.Store, ImportOptions, *int, SaveFile) {
	t.Helper()
	ctx, dir := context.Background(), t.TempDir()
	database, err := db.Open(ctx, filepath.Join(dir, "cms.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	st := store.New(database)
	if _, err := Run(ctx, st, nil, Options{}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "files"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"import.json": content, "files/a.pdf": "pdf", "files/a.jpg": "jpg"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	uploads := new(int)
	save := func(_ context.Context, _ []byte, name string, _ map[string]string) (string, error) {
		*uploads++
		return "https://media.test/" + name, nil
	}
	return st, ImportOptions{Dir: dir, Log: t.Logf}, uploads, save
}

const importJSON = `{"name":"test",
 "entries":[
  {"collection":"credentials","slug":"sbu","data":{"scope":"company","name":{"id":"SBU"},"issuer":"LPJK","file":"files/a.pdf"}},
  {"collection":"credentials","slug":"skk","draft":true,"data":{"scope":"personnel","name":{"id":"SKK"},"issuer":"BNSP","file":"files/a.pdf"}},
  {"collection":"gallery","data":{"title":{"id":"Foto baru"},"image":"files/a.jpg","category":"fire"}}],
 "updates":[{"collection":"profile","data":{"vision":{"id":"Visi baru"}}}],
 "unpublish":[{"collection":"gallery","title":"Infrastruktur digital"}]}`

func TestImport(t *testing.T) {
	ctx := context.Background()
	st, opt, uploads, save := importSetup(t, importJSON)
	before, _ := st.CountEntries(ctx)

	opt.DryRun = true
	if err := Import(ctx, st, save, opt); err != nil {
		t.Fatal(err)
	}
	if n, _ := st.CountEntries(ctx); n != before || *uploads != 0 {
		t.Fatalf("dry run changed something: %d entries, %d uploads", n-before, *uploads)
	}

	opt.DryRun = false
	if err := Import(ctx, st, save, opt); err != nil {
		t.Fatal(err)
	}
	if *uploads != 2 {
		t.Errorf("each file must be uploaded once, got %d", *uploads)
	}
	status := map[string]string{}
	for _, key := range []string{"credentials", "gallery"} {
		c, _ := schema.Find(key)
		list, _ := st.ListEntries(ctx, key)
		for _, e := range list {
			status[schema.Title(c, e.Data)] = e.Status
		}
	}
	for title, want := range map[string]string{"SBU": "published", "SKK": "draft", "Foto baru": "published", "Infrastruktur digital": "draft", "Fokus pada setiap detail": "published"} {
		if status[title] != want {
			t.Errorf("%s: status %q, want %q", title, status[title], want)
		}
	}
	p, _ := st.Singleton(ctx, "profile")
	vision := p.Data["vision"].(map[string]any)
	if p.Status != "published" || vision["id"] != "Visi baru" || vision["en"] == "" || p.Data["directorName"] == "" {
		t.Errorf("profile not merged: %s %v", p.Status, vision)
	}

	if err := Import(ctx, st, save, opt); err == nil {
		t.Error("a second run must be refused without -force")
	}
}

func TestImportKeepsEditorDrafts(t *testing.T) {
	ctx := context.Background()
	st, opt, _, save := importSetup(t, importJSON)
	p, _ := st.Singleton(ctx, "profile")
	p.Data["directorName"] = "Belum disetujui"
	if err := st.SaveDraft(ctx, p.ID, "", p.Data, 0); err != nil {
		t.Fatal(err)
	}
	if err := Import(ctx, st, save, opt); err != nil {
		t.Fatal(err)
	}
	p, _ = st.Singleton(ctx, "profile")
	live, _, _ := p.PublishedData()
	if live["directorName"] == "Belum disetujui" || live["vision"].(map[string]any)["id"] == "Visi baru" {
		t.Error("import published an editor's unfinished draft")
	}
	if p.Data["vision"].(map[string]any)["id"] != "Visi baru" {
		t.Error("the change is missing from the draft")
	}
}

func TestImportRejectsMistakesBeforeChanging(t *testing.T) {
	ctx := context.Background()
	for name, last := range map[string]string{
		"missing file": `{"collection":"credentials","slug":"x","data":{"scope":"company","name":{"id":"X"},"issuer":"Y","file":"files/none.pdf"}}`,
		"escape":       `{"collection":"credentials","slug":"x","data":{"scope":"company","name":{"id":"X"},"issuer":"Y","file":"files/../../x.pdf"}}`,
		"not a pdf":    `{"collection":"credentials","slug":"x","data":{"scope":"company","name":{"id":"X"},"issuer":"Y","file":"files/a.jpg"}}`,
	} {
		st, opt, uploads, save := importSetup(t, `{"name":"bad","entries":[{"collection":"gallery","data":{"title":{"id":"A"},"image":"files/a.jpg","category":"fire"}},`+last+`]}`)
		before, _ := st.CountEntries(ctx)
		if err := Import(ctx, st, save, opt); err == nil {
			t.Errorf("%s: must fail", name)
		}
		if n, _ := st.CountEntries(ctx); n != before || *uploads != 0 {
			t.Errorf("%s: changed the database", name)
		}
	}
}

func TestImportDevelopmentOnly(t *testing.T) {
	ctx := context.Background()
	st, opt, _, save := importSetup(t, importJSON)
	production := func() (out []string) {
		all, _ := st.AllEntries(ctx)
		for _, e := range all {
			if data, slug, ok := e.PublishedData(); ok {
				raw, _ := json.Marshal(data)
				out = append(out, e.Collection+slug+string(raw))
			}
		}
		return out
	}
	before := production()
	opt.Dev = true
	if err := Import(ctx, st, save, opt); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(before, production()) {
		t.Error("the import changed production")
	}
	dev := map[string]string{}
	for _, key := range []string{"credentials", "gallery"} {
		c, _ := schema.Find(key)
		list, _ := st.ListEntries(ctx, key)
		for _, e := range list {
			dev[schema.Title(c, e.Data)] = e.DevStatus
		}
	}
	for title, want := range map[string]string{"SBU": "published", "SKK": "draft", "Foto baru": "published", "Infrastruktur digital": "draft"} {
		if dev[title] != want {
			t.Errorf("%s: development status %q, want %q", title, dev[title], want)
		}
	}
	if p, _ := st.Singleton(ctx, "profile"); !p.Pending || p.DevStatus != "published" {
		t.Errorf("profile: %s %v", p.DevStatus, p.Pending)
	}
}
