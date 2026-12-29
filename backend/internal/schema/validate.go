package schema

import (
	"fmt"
	"math"
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxString   = 400
	maxTextarea = 20000
	maxList     = 100
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// Errors maps a field path such as "guide.overview.en" or "scope.2.id" to a message.
type Errors map[string]string

func (e Errors) add(path, msg string) {
	if _, ok := e[path]; !ok {
		e[path] = msg
	}
}

func ValidateSlug(slug string) string {
	switch {
	case slug == "":
		return "Slug wajib diisi."
	case len(slug) > 80:
		return "Slug maksimal 80 karakter."
	case !slugPattern.MatchString(slug):
		return "Slug hanya boleh huruf kecil, angka, dan tanda hubung (contoh: layanan-baru)."
	}
	return ""
}

// Normalize returns a clean copy of data that contains only declared fields
// with the right types. With strict set (publishing), required fields must be filled.
func Normalize(c Collection, data map[string]any, strict bool) (map[string]any, Errors) {
	errs := Errors{}
	out := normalizeFields(c.Fields, data, "", strict, errs)
	return out, errs
}

func join(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

func normalizeFields(fields []Field, data map[string]any, prefix string, strict bool, errs Errors) map[string]any {
	out := make(map[string]any, len(fields))
	for _, fd := range fields {
		out[fd.Key] = normalizeValue(fd, data[fd.Key], join(prefix, fd.Key), strict, errs)
	}
	return out
}

func normalizeValue(fd Field, v any, path string, strict bool, errs Errors) any {
	if fd.Localized && (fd.Type == String || fd.Type == Textarea) {
		m, _ := v.(map[string]any)
		if v != nil && m == nil {
			errs.add(path, "Format teks multibahasa tidak valid.")
		}
		out := make(map[string]any, len(Locales))
		for _, loc := range Locales {
			s, _ := m[loc].(string)
			out[loc] = checkText(fd, s, path+"."+loc, errs)
		}
		if strict && fd.Required && strings.TrimSpace(out[DefaultLocale].(string)) == "" {
			errs.add(path+"."+DefaultLocale, "Wajib diisi (Bahasa Indonesia).")
		}
		return out
	}

	switch fd.Type {
	case String, Textarea, Image, File, Date, Select:
		s, ok := v.(string)
		if v != nil && !ok {
			errs.add(path, "Harus berupa teks.")
		}
		s = checkText(fd, s, path, errs)
		if strict && fd.Required && strings.TrimSpace(s) == "" {
			errs.add(path, "Wajib diisi.")
		}
		return s

	case Number:
		if v == nil || v == "" {
			if strict && fd.Required {
				errs.add(path, "Wajib diisi.")
			}
			return nil
		}
		var n float64
		switch t := v.(type) {
		case float64:
			n = t
		case string:
			p, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
			if err != nil {
				errs.add(path, "Harus berupa angka.")
				return nil
			}
			n = p
		default:
			errs.add(path, "Harus berupa angka.")
			return nil
		}
		if math.IsNaN(n) || math.IsInf(n, 0) {
			errs.add(path, "Harus berupa angka.")
			return nil
		}
		if fd.Integer && n != math.Trunc(n) {
			errs.add(path, "Harus bilangan bulat.")
		}
		if fd.Min != nil && n < *fd.Min {
			errs.add(path, fmt.Sprintf("Minimal %g.", *fd.Min))
		}
		if fd.Max != nil && n > *fd.Max {
			errs.add(path, fmt.Sprintf("Maksimal %g.", *fd.Max))
		}
		return n

	case Boolean:
		b, ok := v.(bool)
		if v != nil && !ok {
			errs.add(path, "Harus ya/tidak.")
		}
		return b

	case List:
		items, ok := v.([]any)
		if v != nil && !ok {
			errs.add(path, "Harus berupa daftar.")
		}
		limit := fd.MaxItems
		if limit == 0 || limit > maxList {
			limit = maxList
		}
		if len(items) > limit {
			errs.add(path, fmt.Sprintf("Maksimal %d item.", limit))
			items = items[:limit]
		}
		out := make([]any, 0, len(items))
		for i, item := range items {
			out = append(out, normalizeValue(*fd.Of, item, fmt.Sprintf("%s.%d", path, i), strict, errs))
		}
		if strict && fd.Required && len(out) == 0 {
			errs.add(path, "Minimal satu item.")
		}
		return out

	case Group:
		m, ok := v.(map[string]any)
		if v != nil && !ok {
			errs.add(path, "Format grup tidak valid.")
		}
		return normalizeFields(fd.Fields, m, path, strict, errs)
	}
	errs.add(path, "Tipe field tidak dikenal.")
	return nil
}

func checkText(fd Field, s, path string, errs Errors) string {
	if fd.Type != Textarea {
		s = strings.TrimSpace(s)
	}
	if !utf8.ValidString(s) {
		errs.add(path, "Teks mengandung karakter tidak valid.")
		return ""
	}
	limit := maxString
	if fd.Type == Textarea {
		limit = maxTextarea
	}
	if utf8.RuneCountInString(s) > limit {
		errs.add(path, fmt.Sprintf("Maksimal %d karakter.", limit))
	}
	if s == "" {
		return s
	}
	switch fd.Type {
	case Date:
		if _, err := time.Parse("2006-01-02", s); err != nil {
			errs.add(path, "Format tanggal harus YYYY-MM-DD.")
		}
	case Select:
		valid := false
		for _, o := range fd.Options {
			valid = valid || o.Value == s
		}
		if !valid {
			errs.add(path, "Pilihan tidak valid.")
		}
	case Image:
		if !strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "https://") && !strings.HasPrefix(s, "http://") {
			errs.add(path, "Gambar harus dipilih dari Media.")
		}
	case File:
		if !strings.HasPrefix(s, "https://") && !strings.HasPrefix(s, "http://") {
			errs.add(path, "PDF harus dipilih dari Media.")
		} else if !strings.HasSuffix(strings.ToLower(s), ".pdf") {
			errs.add(path, "File harus berupa PDF.")
		}
	}
	switch fd.Format {
	case "email":
		if a, err := mail.ParseAddress(s); err != nil || a.Address != s {
			errs.add(path, "Email tidak valid.")
		}
	case "url":
		if u, err := url.Parse(s); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			errs.add(path, "URL harus diawali http:// atau https://.")
		}
	}
	return s
}

// Title returns a readable label for an entry, using the default locale.
func Title(c Collection, data map[string]any) string {
	if c.TitleField == "" {
		return ""
	}
	switch v := data[c.TitleField].(type) {
	case string:
		return v
	case map[string]any:
		for _, loc := range Locales {
			if s, _ := v[loc].(string); s != "" {
				return s
			}
		}
	}
	return ""
}

// ImageOf returns the preview image of an entry, if the collection has one.
func ImageOf(c Collection, data map[string]any) string {
	if c.ImageField == "" {
		return ""
	}
	s, _ := data[c.ImageField].(string)
	return s
}

// Expired reports whether the entry's expiry date is before today (YYYY-MM-DD).
func Expired(c Collection, data map[string]any, today string) bool {
	if c.ExpiryField == "" {
		return false
	}
	s, _ := data[c.ExpiryField].(string)
	return s != "" && s < today
}

// FilesIn lists the file URLs used in data.
func FilesIn(fields []Field, data map[string]any) []string {
	var out []string
	var walk func(fd Field, v any)
	walk = func(fd Field, v any) {
		switch fd.Type {
		case File:
			if s, _ := v.(string); s != "" {
				out = append(out, s)
			}
		case Group:
			m, _ := v.(map[string]any)
			out = append(out, FilesIn(fd.Fields, m)...)
		case List:
			items, _ := v.([]any)
			for _, item := range items {
				walk(*fd.Of, item)
			}
		}
	}
	for _, fd := range fields {
		walk(fd, data[fd.Key])
	}
	return out
}

// WithFallback fills empty translations with the default locale (then English)
// so the public site never renders an empty string.
func WithFallback(fields []Field, data map[string]any) map[string]any {
	out := make(map[string]any, len(data))
	for k, v := range data {
		out[k] = v
	}
	for _, fd := range fields {
		out[fd.Key] = fallbackValue(fd, data[fd.Key])
	}
	return out
}

func fallbackValue(fd Field, v any) any {
	if fd.Localized && (fd.Type == String || fd.Type == Textarea) {
		m, _ := v.(map[string]any)
		out := make(map[string]any, len(Locales))
		first := ""
		for _, loc := range append([]string{DefaultLocale, "en"}, Locales...) {
			if s, _ := m[loc].(string); s != "" {
				first = s
				break
			}
		}
		for _, loc := range Locales {
			s, _ := m[loc].(string)
			if s == "" {
				s = first
			}
			out[loc] = s
		}
		return out
	}
	switch fd.Type {
	case List:
		items, _ := v.([]any)
		out := make([]any, len(items))
		for i, item := range items {
			out[i] = fallbackValue(*fd.Of, item)
		}
		return out
	case Group:
		m, _ := v.(map[string]any)
		return WithFallback(fd.Fields, m)
	}
	return v
}
