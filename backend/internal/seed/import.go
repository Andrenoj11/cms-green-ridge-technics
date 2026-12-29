package seed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gr-tech/grt-cms/internal/schema"
	"github.com/gr-tech/grt-cms/internal/store"
)

// ImportFile adds prepared content to a CMS that is already in use.
// Image and file fields may name a file in the import folder, e.g. "files/sbu.pdf".
type ImportFile struct {
	Name string `json:"name"` // identifies the import, so that it runs only once
	// New entries. One with the same slug, or the same title for collections without slugs, is skipped.
	Entries []struct {
		Collection string         `json:"collection"`
		Slug       string         `json:"slug"`
		Draft      bool           `json:"draft"` // create without publishing
		Data       map[string]any `json:"data"`
	} `json:"entries"`
	// Fields merged into an existing singleton, or the collection entry with the slug.
	Updates []struct {
		Collection string         `json:"collection"`
		Slug       string         `json:"slug"`
		Data       map[string]any `json:"data"`
	} `json:"updates"`
	// Entries taken off the site, matched by title. They stay in the CMS as drafts.
	Unpublish []struct {
		Collection string `json:"collection"`
		Title      string `json:"title"`
	} `json:"unpublish"`
	MediaAlt map[string]map[string]string `json:"mediaAlt"`
}

type ImportOptions struct {
	Dir    string
	DryRun bool
	Force  bool
	Dev    bool // change the development site only
	Log    func(format string, v ...any)
}

// Import validates the whole file first, so a mistake in it changes nothing.
func Import(ctx context.Context, st *store.Store, save SaveFile, opt ImportOptions) error {
	raw, err := os.ReadFile(filepath.Join(opt.Dir, "import.json"))
	if err != nil {
		return err
	}
	var f ImportFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return fmt.Errorf("parse import.json: %w", err)
	}
	if f.Name == "" {
		return errors.New("import.json: name is required")
	}
	if done, err := st.HasAudit(ctx, "import", f.Name); err != nil {
		return err
	} else if done && !opt.Force {
		return fmt.Errorf("import %q sudah pernah dijalankan; gunakan -force untuk mengulang (isian yang sudah diedit akan tertimpa)", f.Name)
	}
	root, err := os.OpenRoot(opt.Dir)
	if err != nil {
		return err
	}
	defer root.Close()

	check := func(path string) (string, error) {
		if !strings.HasPrefix(path, "files/") {
			return path, nil
		}
		if _, err := root.Stat(path); err != nil {
			return "", err
		}
		return "https://import.invalid/" + path, nil
	}
	uploaded := map[string]string{}
	upload := func(path string) (string, error) {
		if !strings.HasPrefix(path, "files/") {
			return path, nil
		}
		if url, ok := uploaded[path]; ok {
			return url, nil
		}
		data, err := root.ReadFile(path)
		if err != nil {
			return "", err
		}
		url, err := save(ctx, data, filepath.Base(path), f.MediaAlt[path])
		if err != nil {
			return "", fmt.Errorf("upload %s: %w", path, err)
		}
		uploaded[path] = url
		return url, nil
	}
	// prepare resolves files and validates; with check it has no side effects.
	prepare := func(c schema.Collection, data map[string]any, strict bool, resolve func(string) (string, error)) (map[string]any, error) {
		data = clone(data)
		if err := replaceMedia(c.Fields, data, resolve); err != nil {
			return nil, err
		}
		out, errs := schema.Normalize(c, data, strict)
		if len(errs) > 0 {
			return nil, fmt.Errorf("isian tidak valid: %v", errs)
		}
		return out, nil
	}
	find := func(c schema.Collection, slug, title string) (*store.Entry, error) {
		list, err := st.ListEntries(ctx, c.Key)
		if err != nil {
			return nil, err
		}
		for i, e := range list {
			if c.Kind == schema.KindSingleton || (slug != "" && e.Slug == slug) || (title != "" && schema.Title(c, e.Data) == title) {
				return &list[i], nil
			}
		}
		return nil, nil
	}

	publish, site := st.Publish, "tayang"
	if opt.Dev {
		publish, site = st.PublishDev, "tayang di Development"
	}

	var steps []func() error
	for _, item := range f.Entries {
		c, ok := schema.Find(item.Collection)
		if !ok || c.Kind != schema.KindCollection {
			return fmt.Errorf("unknown collection %q", item.Collection)
		}
		title := schema.Title(c, item.Data)
		label := c.Key + ": " + title
		slug, match := item.Slug, title
		if c.HasSlug {
			match = ""
			if msg := schema.ValidateSlug(slug); msg != "" {
				return fmt.Errorf("%s: %s", label, msg)
			}
		} else {
			slug = ""
		}
		if _, err := prepare(c, item.Data, true, check); err != nil {
			return fmt.Errorf("%s: %w", label, err)
		}
		if e, err := find(c, slug, match); err != nil {
			return err
		} else if e != nil {
			opt.Log("lewati   %s (sudah ada)", label)
			continue
		}
		steps = append(steps, func() error {
			state := site
			if item.Draft {
				state = "draft"
			}
			opt.Log("tambah   %s (%s)", label, state)
			if opt.DryRun {
				return nil
			}
			data, err := prepare(c, item.Data, true, upload)
			if err != nil {
				return fmt.Errorf("%s: %w", label, err)
			}
			e, err := st.CreateEntry(ctx, c.Key, slug, data, 0)
			if err != nil || item.Draft {
				return err
			}
			return publish(ctx, e.ID, slug, data, 0)
		})
	}
	for _, item := range f.Updates {
		c, ok := schema.Find(item.Collection)
		if !ok {
			return fmt.Errorf("unknown collection %q", item.Collection)
		}
		label := strings.TrimSuffix(c.Key+"/"+item.Slug, "/")
		e, err := find(c, item.Slug, "")
		if err != nil {
			return err
		}
		if e == nil {
			opt.Log("lewati   %s (tidak ditemukan)", label)
			continue
		}
		// Unpublished edits by an editor stay unpublished: the change then joins their draft.
		live := e.Status == "published"
		if opt.Dev {
			live = e.DevStatus == "published"
		}
		if _, err := prepare(c, merge(e.Data, item.Data), live, check); err != nil {
			return fmt.Errorf("%s: %w", label, err)
		}
		steps = append(steps, func() error {
			state := site
			if !live {
				state = "disimpan sebagai draft karena ada perubahan yang belum tayang"
			}
			opt.Log("perbarui %s (%s)", label, state)
			if opt.DryRun {
				return nil
			}
			data, err := prepare(c, merge(e.Data, item.Data), live, upload)
			if err != nil {
				return fmt.Errorf("%s: %w", label, err)
			}
			if live {
				return publish(ctx, e.ID, e.Slug, data, 0)
			}
			return st.SaveDraft(ctx, e.ID, e.Slug, data, 0)
		})
	}
	for _, item := range f.Unpublish {
		c, ok := schema.Find(item.Collection)
		if !ok || c.Kind != schema.KindCollection {
			return fmt.Errorf("unknown collection %q", item.Collection)
		}
		e, err := find(c, "", item.Title)
		if err != nil {
			return err
		}
		if e == nil || (e.DevStatus == "draft" && (opt.Dev || e.Status == "draft")) {
			continue
		}
		steps = append(steps, func() error {
			if opt.Dev {
				opt.Log("turunkan %s: %s (dari Development saja)", c.Key, item.Title)
			} else {
				opt.Log("turunkan %s: %s (tetap ada sebagai draft)", c.Key, item.Title)
			}
			if opt.DryRun {
				return nil
			}
			if !opt.Dev {
				if err := st.Unpublish(ctx, e.ID, 0); err != nil {
					return err
				}
			}
			return st.UnpublishDev(ctx, e.ID, 0)
		})
	}

	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	if opt.DryRun {
		opt.Log("Dry run: %d langkah, belum ada yang diubah.", len(steps))
		return nil
	}
	st.Audit(ctx, nil, "import", f.Name, fmt.Sprintf("%d langkah, %d file diunggah", len(steps), len(uploaded)))
	opt.Log("Selesai: %d langkah, %d file diunggah.", len(steps), len(uploaded))
	return nil
}

func clone(m map[string]any) map[string]any {
	raw, _ := json.Marshal(m)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out
}

// merge returns base with patch applied. Groups and translations merge by key; lists are replaced.
func merge(base, patch map[string]any) map[string]any {
	out := clone(base)
	if out == nil {
		out = map[string]any{}
	}
	for k, v := range patch {
		if p, ok := v.(map[string]any); ok {
			if b, ok := out[k].(map[string]any); ok {
				out[k] = merge(b, p)
				continue
			}
		}
		out[k] = v
	}
	return out
}
