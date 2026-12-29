package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/gr-tech/grt-cms/internal/store"
)

const devToken = "0123456789abcdef0123456789abcdef"

// titles returns the gallery titles a site shows, in order.
func (e *env) titles(dev bool) string {
	e.t.Helper()
	path := "/api/public/content"
	if dev {
		path = "/api/development/content"
	}
	req, _ := http.NewRequest("GET", e.srv.URL+path, nil)
	if dev {
		req.Header.Set("Authorization", "Bearer "+devToken)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var b Bundle
	if err := json.Unmarshal(raw, &b); err != nil || resp.StatusCode != 200 {
		e.t.Fatalf("%s: %d %s", path, resp.StatusCode, raw)
	}
	out := []string{}
	for _, g := range b.Collections["gallery"] {
		out = append(out, g["title"].(map[string]any)["id"].(string))
	}
	return strings.Join(out, ",")
}

func (e *env) expect(step, dev, production string) {
	e.t.Helper()
	if got := e.titles(true); got != dev {
		e.t.Errorf("%s: development shows %q, want %q", step, got, dev)
	}
	if got := e.titles(false); got != production {
		e.t.Errorf("%s: production shows %q, want %q", step, got, production)
	}
}

func photo(title string) map[string]any {
	return map[string]any{"data": map[string]any{"title": map[string]any{"id": title}, "image": "http://cms.test/files/x.jpg", "category": "fire"}}
}

func TestDevelopmentAndProduction(t *testing.T) {
	e := setup(t)
	c := e.client("editor@test.id")
	must := func(method, path string, body any, want int) map[string]any {
		t.Helper()
		code, res := e.do(c, method, path, body)
		if code != want {
			t.Fatalf("%s %s: %d %v", method, path, code, res)
		}
		return res
	}
	create := func(title string) string {
		return itoa(int(must("POST", "/api/collections/gallery/entries", photo(title), 201)["id"].(float64)))
	}
	pending := func() ([]any, []any) {
		res := must("GET", "/api/release", nil, 200)
		return res["entries"].([]any), res["orders"].([]any)
	}
	pick := func(items []any) []any {
		out := []any{}
		for _, i := range items {
			m := i.(map[string]any)
			out = append(out, map[string]any{"id": m["id"], "devAt": m["devAt"]})
		}
		return out
	}

	a, b := create("A"), create("B")
	e.expect("drafts", "", "")
	must("POST", "/api/entries/"+a+"/publish?target=production", nil, 200)
	res := must("POST", "/api/entries/"+b+"/publish?target=development", nil, 200)
	if res["status"] != "draft" || res["devStatus"] != "published" || res["pending"] != true {
		t.Errorf("status after publishing to development: %v", res)
	}
	e.expect("publish", "A,B", "A")

	must("POST", "/api/entries/"+a+"/publish?target=development", photo("A2"), 200)
	e.expect("change on development", "A2,B", "A")

	// Taking an entry off one site leaves the other alone.
	must("POST", "/api/entries/"+a+"/unpublish?target=development", nil, 200)
	e.expect("unpublish development", "B", "A")
	entries, _ := pending()
	if len(entries) != 2 || entries[0].(map[string]any)["change"] != "removed" || entries[1].(map[string]any)["change"] != "new" {
		t.Fatalf("pending: %v", entries)
	}
	must("POST", "/api/entries/"+a+"/publish?target=development", photo("A2"), 200)

	// A list that is out of date is refused.
	must("POST", "/api/release", map[string]any{"entries": pick(entries)}, http.StatusConflict)
	e.expect("stale release", "A2,B", "A")

	// Reordering reaches production only when it is released.
	entries, _ = pending()
	must("POST", "/api/release", map[string]any{"entries": pick(entries)}, 204)
	e.expect("release", "A2,B", "A2,B")
	must("PUT", "/api/collections/gallery/order", map[string]any{"ids": []json.Number{json.Number(b), json.Number(a)}}, 204)
	e.expect("reorder", "B,A2", "A2,B")
	entries, orders := pending()
	if len(entries) != 0 || len(orders) != 1 {
		t.Fatalf("pending after reorder: %v %v", entries, orders)
	}
	must("POST", "/api/release", map[string]any{"orders": []string{"gallery"}}, 204)
	e.expect("release order", "B,A2", "B,A2")
	if entries, orders = pending(); len(entries)+len(orders) != 0 {
		t.Errorf("nothing should be pending: %v %v", entries, orders)
	}

	// A saved draft changes neither site and can go back to the development version.
	must("PUT", "/api/entries/"+b, photo("draft"), 200)
	e.expect("draft", "B,A2", "B,A2")
	if res := must("POST", "/api/entries/"+b+"/discard?target=development", nil, 200); res["devStatus"] != "published" {
		t.Errorf("discard: %v", res)
	}

	// Without a target an entry leaves both sites, and a bad target changes nothing.
	must("POST", "/api/entries/"+b+"/publish?target=staging", nil, http.StatusBadRequest)
	must("POST", "/api/entries/"+b+"/unpublish", nil, 200)
	e.expect("unpublish everywhere", "A2", "A2")
}

func TestReleaseRefusesDuplicateSlug(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	data := map[string]any{"title": "x"}
	mk := func(slug string) store.Entry {
		en, err := e.st.CreateEntry(ctx, "articles", slug, data, 0)
		if err != nil {
			t.Fatal(err)
		}
		return en
	}
	first := mk("one")
	_ = e.st.Publish(ctx, first.ID, "one", data, 0)
	_ = e.st.PublishDev(ctx, first.ID, "two", data, 0)
	second := mk("one")
	_ = e.st.PublishDev(ctx, second.ID, "one", data, 0)
	if err := e.st.Release(ctx, []int64{second.ID}, nil, 0); err != store.ErrConflict {
		t.Fatalf("got %v, want a conflict", err)
	}
	if en, _ := e.st.Entry(ctx, second.ID); en.Status != "draft" {
		t.Error("the refused release was not rolled back")
	}
	if err := e.st.Release(ctx, []int64{first.ID, second.ID}, nil, 0); err != nil {
		t.Fatal(err)
	}
}

func TestDevelopmentContentNeedsToken(t *testing.T) {
	e := setup(t)
	get := func(token string) int {
		req, _ := http.NewRequest("GET", e.srv.URL+"/api/development/content", nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if !strings.Contains(resp.Header.Get("Cache-Control"), "no-store") || resp.Header.Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("development content must not be cached or shared: %v", resp.Header)
		}
		return resp.StatusCode
	}
	for token, want := range map[string]int{"": 401, "wrong": 401, devToken: 200} {
		if got := get(token); got != want {
			t.Errorf("token %q: %d, want %d", token, got, want)
		}
	}
	if code, _ := e.do(http.DefaultClient, "GET", "/api/release", nil); code != 401 {
		t.Errorf("anonymous release list: %d", code)
	}
}
