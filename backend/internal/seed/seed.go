// Package seed imports the landing page's current content into an empty CMS.
package seed

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gr-tech/grt-cms/internal/schema"
	"github.com/gr-tech/grt-cms/internal/store"
)

//go:embed content.json
var embedded []byte

type File struct {
	Entries []struct {
		Collection string         `json:"collection"`
		Slug       string         `json:"slug"`
		Data       map[string]any `json:"data"`
	} `json:"entries"`
	// Alt text for images referenced by their landing-page path, e.g. "/images/building.jpg".
	MediaAlt map[string]map[string]string `json:"mediaAlt"`
}

// SaveFile uploads an image or PDF to the media library and returns its URL.
type SaveFile func(ctx context.Context, data []byte, filename string, alt map[string]string) (string, error)

type Options struct {
	File      string // optional path; defaults to the embedded content.json
	AssetsDir string // landing page public/ folder; when set, images are uploaded to storage
	Force     bool   // seed even when the database already has entries
}

func Run(ctx context.Context, st *store.Store, save SaveFile, opt Options) (int, error) {
	raw := embedded
	if opt.File != "" {
		b, err := os.ReadFile(opt.File)
		if err != nil {
			return 0, err
		}
		raw = b
	}
	var f File
	if err := json.Unmarshal(raw, &f); err != nil {
		return 0, fmt.Errorf("parse seed: %w", err)
	}
	if n, err := st.CountEntries(ctx); err != nil {
		return 0, err
	} else if n > 0 && !opt.Force {
		return 0, errors.New("database sudah berisi konten; gunakan -force untuk tetap mengimpor (entri dengan slug yang sama akan gagal)")
	}

	uploaded := map[string]string{}
	upload := func(path string) (string, error) {
		if opt.AssetsDir == "" || !strings.HasPrefix(path, "/") || strings.Contains(path, "..") {
			return path, nil
		}
		if url, ok := uploaded[path]; ok {
			return url, nil
		}
		data, err := os.ReadFile(filepath.Join(opt.AssetsDir, filepath.FromSlash(path)))
		if err != nil {
			return "", fmt.Errorf("read %s: %w", path, err)
		}
		url, err := save(ctx, data, filepath.Base(path), f.MediaAlt[path])
		if err != nil {
			return "", fmt.Errorf("upload %s: %w", path, err)
		}
		uploaded[path] = url
		return url, nil
	}

	count := 0
	for _, item := range f.Entries {
		c, ok := schema.Find(item.Collection)
		if !ok {
			return count, fmt.Errorf("unknown collection %q", item.Collection)
		}
		data, errs := schema.Normalize(c, item.Data, true)
		if len(errs) > 0 {
			return count, fmt.Errorf("%s/%s invalid: %v", item.Collection, item.Slug, errs)
		}
		if err := replaceMedia(c.Fields, data, upload); err != nil {
			return count, err
		}
		slug := item.Slug
		if !c.HasSlug {
			slug = ""
		}
		e, err := st.CreateEntry(ctx, c.Key, slug, data, 0)
		if err != nil {
			return count, fmt.Errorf("create %s/%s: %w", item.Collection, slug, err)
		}
		if err := st.Publish(ctx, e.ID, slug, data, 0); err != nil {
			return count, err
		}
		count++
	}
	st.Audit(ctx, nil, "seed", fmt.Sprintf("%d entri", count), fmt.Sprintf("%d gambar diunggah", len(uploaded)))
	return count, nil
}

func replaceMedia(fields []schema.Field, data map[string]any, upload func(string) (string, error)) error {
	for _, fd := range fields {
		switch fd.Type {
		case schema.Image, schema.File:
			if s, _ := data[fd.Key].(string); s != "" {
				url, err := upload(s)
				if err != nil {
					return err
				}
				data[fd.Key] = url
			}
		case schema.Group:
			if m, ok := data[fd.Key].(map[string]any); ok {
				if err := replaceMedia(fd.Fields, m, upload); err != nil {
					return err
				}
			}
		case schema.List:
			items, _ := data[fd.Key].([]any)
			for i, item := range items {
				wrapped := map[string]any{"v": item}
				of := *fd.Of
				of.Key = "v"
				if err := replaceMedia([]schema.Field{of}, wrapped, upload); err != nil {
					return err
				}
				items[i] = wrapped["v"]
			}
		}
	}
	return nil
}
