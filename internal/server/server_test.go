package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"urlshortener/internal/store"
)

// do sends one request through the router without any network or database.
func do(t *testing.T, s store.Store, method, path, contentType, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	New(s, "test123").ServeHTTP(rec, req)
	return rec
}

func createViaAPI(t *testing.T, s store.Store, target string) string {
	t.Helper()
	rec := do(t, s, http.MethodPost, "/api/links", "application/json", `{"url":"`+target+`"}`, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: status %d, body %s", rec.Code, rec.Body)
	}
	var out struct {
		Code     string `json:"code"`
		ShortURL string `json:"short_url"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Code == "" {
		t.Fatalf("bad create response: %s", rec.Body)
	}
	return out.Code
}

func TestHealthOK(t *testing.T) {
	rec := do(t, store.NewMemory(), http.MethodGet, "/health", "", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"status":"ok","version":"test123"}` {
		t.Fatalf("unexpected body %s", got)
	}
}

type brokenStore struct{ store.Store }

func (brokenStore) Ping(context.Context) error { return errors.New("down") }

func TestHealthReportsDatabaseDown(t *testing.T) {
	rec := do(t, brokenStore{store.NewMemory()}, http.MethodGet, "/health", "", "", nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d, want 503", rec.Code)
	}
}

func TestCreateRedirectAndCountClick(t *testing.T) {
	s := store.NewMemory()
	code := createViaAPI(t, s, "https://example.com/some/long/path")

	rec := do(t, s, http.MethodGet, "/"+code, "", "", nil)
	if rec.Code != http.StatusFound {
		t.Fatalf("redirect status %d, want 302", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "https://example.com/some/long/path" {
		t.Fatalf("Location = %q", loc)
	}

	list := do(t, s, http.MethodGet, "/api/links", "", "", nil)
	var links []struct {
		Clicks int64 `json:"clicks"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &links); err != nil || len(links) != 1 || links[0].Clicks != 1 {
		t.Fatalf("links = %s", list.Body)
	}
}

func TestFormSubmissionShowsLinkOnPage(t *testing.T) {
	s := store.NewMemory()
	form := url.Values{"url": {"https://example.org"}}.Encode()
	rec := do(t, s, http.MethodPost, "/shorten", "application/x-www-form-urlencoded", form, nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status %d, want 303", rec.Code)
	}
	page := do(t, s, http.MethodGet, rec.Header().Get("Location"), "", "", nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "https://example.org") {
		t.Fatalf("page missing link: %d %s", page.Code, page.Body)
	}
}

func TestInvalidURLsAreRejected(t *testing.T) {
	for _, bad := range []string{"", "not a url", "ftp://example.com", "javascript:alert(1)"} {
		s := store.NewMemory()
		api := do(t, s, http.MethodPost, "/api/links", "application/json", `{"url":"`+bad+`"}`, nil)
		if api.Code != http.StatusBadRequest {
			t.Errorf("API accepted %q: status %d", bad, api.Code)
		}
		form := url.Values{"url": {bad}}.Encode()
		web := do(t, s, http.MethodPost, "/shorten", "application/x-www-form-urlencoded", form, nil)
		if web.Code != http.StatusBadRequest {
			t.Errorf("form accepted %q: status %d", bad, web.Code)
		}
	}
}

func TestUnknownCodeIs404(t *testing.T) {
	rec := do(t, store.NewMemory(), http.MethodGet, "/doesnotexist", "", "", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d, want 404", rec.Code)
	}
}

func TestShortURLUsesForwardedHostAndScheme(t *testing.T) {
	s := store.NewMemory()
	hdr := map[string]string{"Host": "short.example", "X-Forwarded-Proto": "https"}
	req := httptest.NewRequest(http.MethodPost, "/api/links", strings.NewReader(`{"url":"https://example.com"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-Proto", hdr["X-Forwarded-Proto"])
	req.Host = hdr["Host"]
	rec := httptest.NewRecorder()
	New(s, "v").ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), `"short_url":"https://short.example/`) {
		t.Fatalf("short_url not built from forwarded headers: %s", rec.Body)
	}
}

func TestInfoEndpointAndPanel(t *testing.T) {
	rec := do(t, store.NewMemory(), http.MethodGet, "/api/info", "", "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"version":"test123"`) {
		t.Fatalf("unexpected /api/info response: %d %s", rec.Code, rec.Body.String())
	}

	rec = do(t, store.NewMemory(), http.MethodGet, "/", "", "", nil)
	if !strings.Contains(rec.Body.String(), "test123") || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("page should show the version and must not be cached")
	}
}
