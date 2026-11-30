package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"unloq/data"
	"unloq/internal/model"
	"unloq/internal/service"
	"unloq/internal/store"
)

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	st, err := store.New(data.SeedJSON)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(service.New(st)).Handler())
	t.Cleanup(srv.Close)
	return srv
}

func call(t *testing.T, srv *httptest.Server, method, path string, body any, headers map[string]string, out any) int {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req, _ := http.NewRequest(method, srv.URL+path, &buf)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatalf("%s %s: decode: %v", method, path, err)
		}
	}
	return resp.StatusCode
}

var gym = map[string]any{"query": "best headphones under 5k for the gym", "category": "headphones", "budget_max": 5000, "must_have": []string{"sweatproof", "mic"}}

func TestBuyIntentFlow(t *testing.T) {
	srv := newServer(t)
	var res model.DealResult
	code := call(t, srv, "POST", "/api/v1/buy-intents", gym, map[string]string{HeaderUser: "UNQ-1002", HeaderSource: "claude-desktop"}, &res)
	if code != 200 || res.User.ID != "ishita" || res.Source != "claude-desktop" || len(res.Deals) != 5 {
		t.Fatalf("code=%d user=%s source=%s deals=%d", code, res.User.ID, res.Source, len(res.Deals))
	}

	var feed struct{ Entries []store.FeedEntry }
	call(t, srv, "GET", "/api/v1/feed", nil, nil, &feed)
	if len(feed.Entries) != 1 || feed.Entries[0].ID != res.IntentID {
		t.Fatalf("feed not recorded: %+v", feed)
	}

	var rr struct{ Before, After model.DealResult }
	if code := call(t, srv, "POST", "/api/v1/buy-intents/"+res.IntentID+"/rerun", nil, nil, &rr); code != 200 || rr.Before.IntentID != res.IntentID {
		t.Fatalf("rerun code=%d", code)
	}
}

func TestDemoOverrideAndReset(t *testing.T) {
	srv := newServer(t)
	if code := call(t, srv, "PUT", "/api/v1/demo/active-persona", map[string]string{"persona_id": "manideep"}, nil, nil); code != 200 {
		t.Fatalf("set active: %d", code)
	}
	var res model.DealResult
	call(t, srv, "POST", "/api/v1/buy-intents", gym, map[string]string{HeaderUser: "UNQ-1002"}, &res)
	if res.User.ID != "manideep" {
		t.Fatalf("override ignored: %s", res.User.ID)
	}
	call(t, srv, "POST", "/api/v1/demo/reset", nil, nil, nil)
	var active map[string]any
	call(t, srv, "GET", "/api/v1/demo/active-persona", nil, nil, &active)
	if active["override"] != false {
		t.Fatalf("reset should clear override: %v", active)
	}
}

func TestPartialPolicyUpdate(t *testing.T) {
	srv := newServer(t)
	var b model.Brand
	code := call(t, srv, "PATCH", "/api/v1/brands/hammer/policy", map[string]any{"max_pct": 25}, nil, &b)
	if code != 200 || b.Policy.MaxPct != 25 || b.Policy.MinPct != 6 || len(b.Policy.AllowedTypes) != 3 {
		t.Fatalf("partial update wrong: code=%d %+v", code, b.Policy)
	}
	if code := call(t, srv, "PUT", "/api/v1/brands/hammer/policy", map[string]any{"min_pct": 30, "max_pct": 10}, nil, nil); code != 400 {
		t.Fatalf("invalid range should be 400, got %d", code)
	}
	if code := call(t, srv, "PUT", "/api/v1/brands/nope/policy", map[string]any{}, nil, nil); code != 404 {
		t.Fatalf("unknown brand should 404, got %d", code)
	}
}

func TestPartialWeightsUpdate(t *testing.T) {
	srv := newServer(t)
	var w model.Weights
	call(t, srv, "PATCH", "/api/v1/config/weights", map[string]any{"score": map[string]any{"brand_affinity": 0}}, nil, &w)
	if w.Score.BrandAffinity != 0 || w.Score.RewardValue != 0.25 || w.Need.NewToBrand != 0.35 {
		t.Fatalf("deep merge wrong: %+v", w)
	}
}

func TestPersonaUpdateReplacesFields(t *testing.T) {
	srv := newServer(t)
	var p model.Persona
	code := call(t, srv, "PATCH", "/api/v1/personas/mayank", map[string]any{
		"reward_pref":   map[string]float64{"voucher": 1},
		"brand_history": map[string]any{},
	}, nil, &p)
	if code != 200 || p.RewardPref[model.RewardPoints] != 0 || len(p.BrandHistory) != 0 || p.PriceSensitivity != 0.25 {
		t.Fatalf("persona patch wrong: code=%d %+v", code, p)
	}
	if code := call(t, srv, "PATCH", "/api/v1/personas/mayank", map[string]any{"price_sensitivity": 3}, nil, nil); code != 400 {
		t.Fatalf("bad sensitivity should 400, got %d", code)
	}
}

func TestCatalogueExtension(t *testing.T) {
	srv := newServer(t)
	cat := map[string]any{"id": "laptops", "name": "Laptops", "aliases": []string{"laptop", "notebook"}, "features": []string{"gaming", "lightweight"}}
	if code := call(t, srv, "POST", "/api/v1/categories", cat, nil, nil); code != 201 {
		t.Fatalf("add category: %d", code)
	}
	prod := map[string]any{"id": "mi-notebook-x", "brand_id": "mi", "category_id": "laptops", "name": "Mi Notebook X", "price_inr": 45999, "rating": 4.2, "delivery_days": 3, "features": []string{"lightweight"}}
	if code := call(t, srv, "POST", "/api/v1/products", prod, nil, nil); code != 201 {
		t.Fatalf("add product: %d", code)
	}
	var res model.DealResult
	call(t, srv, "POST", "/api/v1/buy-intents", map[string]any{"query": "a lightweight laptop under 50000", "budget_max": 50000}, nil, &res)
	if res.ResolvedCategory != "laptops" || len(res.Deals) != 1 {
		t.Fatalf("new category not served: cat=%s deals=%d notes=%v", res.ResolvedCategory, len(res.Deals), res.Notes)
	}
}

func TestErrors(t *testing.T) {
	srv := newServer(t)
	var e apiError
	if code := call(t, srv, "POST", "/api/v1/buy-intents", map[string]any{}, nil, &e); code != 400 || e.Error.Code != "invalid_request" {
		t.Fatalf("empty intent: %d %+v", code, e)
	}
	if code := call(t, srv, "POST", "/api/v1/buy-intents/bi_nope/rerun", nil, nil, nil); code != 404 {
		t.Fatalf("unknown rerun: %d", code)
	}
}
