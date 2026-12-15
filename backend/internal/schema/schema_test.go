package schema

import "testing"

func TestDefinitionIsConsistent(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range Definition.Collections {
		if seen[c.Key] {
			t.Fatalf("duplicate collection %q", c.Key)
		}
		seen[c.Key] = true
		var check func(path string, fields []Field)
		check = func(path string, fields []Field) {
			keys := map[string]bool{}
			for _, f := range fields {
				if keys[f.Key] {
					t.Errorf("%s: duplicate field %q", path, f.Key)
				}
				keys[f.Key] = true
				switch f.Type {
				case List:
					if f.Of == nil {
						t.Errorf("%s.%s: list without item type", path, f.Key)
					} else if f.Of.Type == Group {
						check(path+"."+f.Key+"[]", f.Of.Fields)
					}
				case Group:
					check(path+"."+f.Key, f.Fields)
				case Select:
					if len(f.Options) == 0 {
						t.Errorf("%s.%s: select without options", path, f.Key)
					}
				}
			}
		}
		check(c.Key, c.Fields)
		if c.TitleField != "" && !hasField(c.Fields, c.TitleField) {
			t.Errorf("%s: titleField %q missing", c.Key, c.TitleField)
		}
	}
}

func hasField(fields []Field, key string) bool {
	for _, f := range fields {
		if f.Key == key {
			return true
		}
	}
	return false
}

func TestNormalizeDraftAndStrict(t *testing.T) {
	c, _ := Find("articles")
	data := map[string]any{
		"title":   map[string]any{"en": "Only English"},
		"read":    "4",
		"unknown": "dropped",
		"paragraphs": []any{
			map[string]any{"id": "Paragraf"},
		},
	}
	out, errs := Normalize(c, data, false)
	if len(errs) != 0 {
		t.Fatalf("draft should accept missing required fields, got %v", errs)
	}
	if _, ok := out["unknown"]; ok {
		t.Fatal("unknown fields must be dropped")
	}
	if out["read"] != 4.0 {
		t.Fatalf("number string should be parsed, got %#v", out["read"])
	}
	if got := out["title"].(map[string]any)["zh"]; got != "" {
		t.Fatalf("missing locales should be empty strings, got %#v", got)
	}

	_, errs = Normalize(c, data, true)
	for _, path := range []string{"title.id", "excerpt.id", "image", "category.id"} {
		if errs[path] == "" {
			t.Errorf("strict mode should require %s; errors: %v", path, errs)
		}
	}
}

func TestNormalizeRejectsBadValues(t *testing.T) {
	c, _ := Find("services")
	_, errs := Normalize(c, map[string]any{
		"icon":  "skull",
		"image": "javascript:alert(1)",
		"scope": "not a list",
	}, false)
	for _, path := range []string{"icon", "image", "scope"} {
		if errs[path] == "" {
			t.Errorf("expected error for %s, got %v", path, errs)
		}
	}
	cc, _ := Find("company")
	if _, errs := Normalize(cc, map[string]any{"email": "a@b.c\nBcc: x@y.z"}, false); errs["email"] == "" {
		t.Error("email with header injection must be rejected")
	}
}

func TestSlug(t *testing.T) {
	for slug, ok := range map[string]bool{"testing": true, "tab-2026": true, "Bad": false, "a--b": false, "-a": false, "": false, "a/b": false} {
		if got := ValidateSlug(slug) == ""; got != ok {
			t.Errorf("ValidateSlug(%q) ok=%v, want %v", slug, got, ok)
		}
	}
}

func TestWithFallback(t *testing.T) {
	c, _ := Find("home")
	data := map[string]any{
		"heroImage": "https://media.example/x.jpg",
		"faq": []any{map[string]any{
			"question": map[string]any{"id": "Tanya", "en": "Ask", "ar": "", "zh": ""},
			"answer":   map[string]any{"id": "", "en": "Answer", "ar": "", "zh": ""},
		}},
	}
	out := WithFallback(c.Fields, data)
	item := out["faq"].([]any)[0].(map[string]any)
	if q := item["question"].(map[string]any); q["ar"] != "Tanya" || q["en"] != "Ask" {
		t.Errorf("question fallback wrong: %v", q)
	}
	if a := item["answer"].(map[string]any); a["id"] != "Answer" || a["zh"] != "Answer" {
		t.Errorf("answer should fall back to English when Indonesian is empty: %v", a)
	}
}
