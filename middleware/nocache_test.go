package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

func TestNoCachePreservesRequestPreconditionHeaders(t *testing.T) {
	headers := map[string][]string{
		"ETag":                {`"request-tag"`},
		"If-Match":            {`"current"`, `"previous"`},
		"If-None-Match":       {`"stale"`},
		"If-Modified-Since":   {"Thu, 22 Oct 2015 07:28:00 GMT"},
		"If-Unmodified-Since": {"Wed, 21 Oct 2015 07:28:00 GMT"},
		"If-Range":            {`"current"`},
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	for name, values := range headers {
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}

	handler := NoCache(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for name, want := range headers {
			if got := r.Header.Values(name); !slices.Equal(got, want) {
				t.Errorf("%s request header = %q, want %q", name, got, want)
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	assertNoCacheResponseHeaders(t, rec.Result().Header)
}

func TestNoCacheConditionalRequests(t *testing.T) {
	router := chi.NewRouter()
	router.Use(NoCache)
	router.Get("/document", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"current"`)
		http.ServeContent(w, r, "document.txt", time.Time{}, strings.NewReader("document"))
	})

	for _, test := range []struct {
		name    string
		headers map[string]string
		status  int
		body    string
	}{
		{"unconditional", nil, http.StatusOK, "document"},
		{"not modified", map[string]string{"If-None-Match": `"current"`}, http.StatusNotModified, ""},
		{"matching range", map[string]string{"Range": "bytes=0-2", "If-Range": `"current"`}, http.StatusPartialContent, "doc"},
		{"stale range", map[string]string{"Range": "bytes=0-2", "If-Range": `"stale"`}, http.StatusOK, "document"},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/document", nil)
			for name, value := range test.headers {
				req.Header.Set(name, value)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if body := rec.Body.String(); rec.Code != test.status || body != test.body {
				t.Errorf("response = %d %q, want %d %q", rec.Code, body, test.status, test.body)
			}
			assertNoCacheResponseHeaders(t, rec.Result().Header)
		})
	}
}

func TestNoCacheConditionalUpdates(t *testing.T) {
	for _, test := range []struct {
		name   string
		header string
		match  string
		status int
		value  string
	}{
		{"stale update", "If-Match", `"stale"`, http.StatusPreconditionFailed, "original"},
		{"create existing resource", "If-None-Match", "*", http.StatusPreconditionFailed, "original"},
		{"current update", "If-Match", `"current"`, http.StatusNoContent, "updated"},
	} {
		t.Run(test.name, func(t *testing.T) {
			stored := "original"
			handler := NoCache(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				match := r.Header.Get("If-Match")
				if (match != "" && match != `"current"`) || r.Header.Get("If-None-Match") == "*" {
					w.WriteHeader(http.StatusPreconditionFailed)
					return
				}
				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Fatal(err)
				}
				stored = string(body)
				w.WriteHeader(http.StatusNoContent)
			}))

			req := httptest.NewRequest(http.MethodPut, "/document", strings.NewReader("updated"))
			req.Header.Set(test.header, test.match)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != test.status || stored != test.value {
				t.Errorf("status and stored value = %d %q, want %d %q", rec.Code, stored, test.status, test.value)
			}
			assertNoCacheResponseHeaders(t, rec.Result().Header)
		})
	}
}

func assertNoCacheResponseHeaders(t *testing.T, headers http.Header) {
	t.Helper()
	for name, want := range map[string]string{
		"Expires":         "Thu, 01 Jan 1970 00:00:00 GMT",
		"Cache-Control":   "no-cache, no-store, no-transform, must-revalidate, private, max-age=0",
		"Pragma":          "no-cache",
		"X-Accel-Expires": "0",
	} {
		if got := headers.Values(name); len(got) != 1 || got[0] != want {
			t.Errorf("%s response header = %q, want [%q]", name, got, want)
		}
	}
}
