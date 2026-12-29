package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gr-tech/grt-cms/internal/imaging"
	"github.com/gr-tech/grt-cms/internal/schema"
	"github.com/gr-tech/grt-cms/internal/store"
)

func (s *Server) listMedia(w http.ResponseWriter, r *http.Request, _ store.User) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 60
	}
	offset, _ := strconv.Atoi(q.Get("offset"))
	page, err := s.store.ListMedia(r.Context(), q.Get("q"), q.Get("type"), limit, max(offset, 0))
	if err != nil {
		internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

var unsafeName = regexp.MustCompile(`[^a-z0-9]+`)

func cleanName(filename string) string {
	base := strings.ToLower(strings.TrimSuffix(path.Base(strings.ReplaceAll(filename, "\\", "/")), path.Ext(filename)))
	base = strings.Trim(unsafeName.ReplaceAllString(base, "-"), "-")
	if len(base) > 60 {
		base = strings.Trim(base[:60], "-")
	}
	if base == "" {
		base = "file"
	}
	return base
}

// UserError is a problem with the uploaded file itself, safe to show to the user.
type UserError struct{ Err error }

func (e UserError) Error() string { return e.Err.Error() }
func (e UserError) Unwrap() error { return e.Err }

const pdfMime = "application/pdf"

var pdfHeader = []byte("%PDF-")

// checkPDF accepts complete PDF files that do not run scripts or programs when opened.
func checkPDF(b []byte) error {
	if !bytes.Contains(b[max(0, len(b)-2048):], []byte("%%EOF")) {
		return errors.New("PDF rusak atau tidak lengkap")
	}
	for _, name := range []string{"/JavaScript", "/JS", "/Launch"} {
		for rest := b; ; {
			i := bytes.Index(rest, []byte(name))
			if i < 0 {
				break
			}
			rest = rest[i+len(name):]
			// A longer name such as /JSomething, or random bytes in a compressed stream, is not a match.
			if len(rest) > 0 && bytes.IndexByte([]byte(" \r\n\t(<[/"), rest[0]) >= 0 {
				return errors.New("PDF berisi skrip atau perintah otomatis. Simpan ulang sebagai PDF biasa (Print → Save as PDF)")
			}
		}
	}
	return nil
}

// SaveMedia stores an uploaded image (resized and re-encoded) or PDF (unchanged)
// and records it in the media library.
func (s *Server) SaveMedia(ctx context.Context, input []byte, filename string, alt map[string]string, userID int64) (store.Media, error) {
	var img imaging.Result
	var err error
	if bytes.HasPrefix(input, pdfHeader) {
		if err := checkPDF(input); err != nil {
			return store.Media{}, UserError{err}
		}
		img = imaging.Result{Data: input, Mime: pdfMime, Ext: "pdf"}
	} else if img, err = imaging.Process(input, s.cfg.MaxImageWidth); err != nil {
		return store.Media{}, UserError{err}
	}
	rnd := make([]byte, 6)
	if _, err := rand.Read(rnd); err != nil {
		return store.Media{}, err
	}
	name := cleanName(filename)
	key := fmt.Sprintf("uploads/%s/%s-%s.%s", time.Now().UTC().Format("2006/01"), hex.EncodeToString(rnd), name, img.Ext)
	if err := s.storage.Put(ctx, key, img.Mime, img.Data); err != nil {
		return store.Media{}, fmt.Errorf("simpan ke storage: %w", err)
	}
	if alt == nil {
		alt = map[string]string{}
	}
	m, err := s.store.CreateMedia(ctx, store.Media{
		StorageKey: key, URL: s.storage.URL(key), Filename: name + "." + img.Ext, Mime: img.Mime,
		Size: int64(len(img.Data)), Width: img.Width, Height: img.Height, Alt: alt,
	}, userID)
	if err != nil {
		_ = s.storage.Delete(ctx, key)
		return store.Media{}, err
	}
	return m, nil
}

func (s *Server) uploadMedia(w http.ResponseWriter, r *http.Request, u store.User) {
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxUploadBytes+(1<<20))
	file, header, err := r.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("File maksimal %d MB.", s.cfg.MaxUploadBytes>>20))
			return
		}
		fail(w, http.StatusBadRequest, "Pilih file untuk diunggah.")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, s.cfg.MaxUploadBytes+1))
	if err != nil {
		internal(w, r, err)
		return
	}
	if int64(len(data)) > s.cfg.MaxUploadBytes {
		fail(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("File maksimal %d MB.", s.cfg.MaxUploadBytes>>20))
		return
	}
	alt := map[string]string{}
	for _, loc := range schema.Locales {
		if v := strings.TrimSpace(r.FormValue("alt_" + loc)); v != "" && len(v) <= 300 {
			alt[loc] = v
		}
	}
	m, err := s.SaveMedia(r.Context(), data, header.Filename, alt, u.ID)
	var userErr UserError
	if errors.As(err, &userErr) {
		fail(w, http.StatusUnprocessableEntity, userErr.Error())
		return
	} else if err != nil {
		internal(w, r, err)
		return
	}
	s.store.Audit(r.Context(), &u, "media.upload", m.Filename, "")
	writeJSON(w, http.StatusCreated, m)
}

func (s *Server) updateMedia(w http.ResponseWriter, r *http.Request, u store.User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body struct {
		Alt map[string]string `json:"alt"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	alt := map[string]string{}
	for _, loc := range schema.Locales {
		v := strings.TrimSpace(body.Alt[loc])
		if len([]rune(v)) > 300 {
			failFields(w, schema.Errors{"alt." + loc: "Maksimal 300 karakter."})
			return
		}
		alt[loc] = v
	}
	if err := s.store.UpdateMediaAlt(r.Context(), id, alt); errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusNotFound, "Media tidak ditemukan.")
		return
	} else if err != nil {
		internal(w, r, err)
		return
	}
	m, err := s.store.MediaByID(r.Context(), id)
	if err != nil {
		internal(w, r, err)
		return
	}
	s.store.Audit(r.Context(), &u, "media.update", m.Filename, "")
	s.contentChanged(true) // alt texts are shared by both sites
	writeJSON(w, http.StatusOK, m)
}

type usage struct {
	ID         int64  `json:"id"`
	Collection string `json:"collection"`
	Label      string `json:"label"`
	Title      string `json:"title"`
}

func (s *Server) deleteMedia(w http.ResponseWriter, r *http.Request, u store.User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	m, err := s.store.MediaByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusNotFound, "Media tidak ditemukan.")
		return
	} else if err != nil {
		internal(w, r, err)
		return
	}
	using, err := s.store.EntriesUsing(r.Context(), m.URL)
	if err != nil {
		internal(w, r, err)
		return
	}
	if len(using) > 0 {
		list := make([]usage, 0, len(using))
		for _, e := range using {
			c, _ := schema.Find(e.Collection)
			list = append(list, usage{ID: e.ID, Collection: e.Collection, Label: c.Label, Title: titleOr(c, e.Data, e.Slug)})
		}
		writeJSON(w, http.StatusConflict, apiError{Error: "File masih dipakai. Ganti dulu di konten berikut sebelum menghapus.", Extra: list})
		return
	}
	if err := s.storage.Delete(r.Context(), m.StorageKey); err != nil {
		internal(w, r, err)
		return
	}
	if err := s.store.DeleteMedia(r.Context(), id); err != nil {
		internal(w, r, err)
		return
	}
	s.store.Audit(r.Context(), &u, "media.delete", m.Filename, "")
	w.WriteHeader(http.StatusNoContent)
}
