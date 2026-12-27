package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPageRouteMatchesPathCaseSensitively(t *testing.T) {
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	})
	page := PageRoute("/Admin", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	}))(next)

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	rec := httptest.NewRecorder()
	page.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("case-mismatched path returned status %d, want %d", rec.Code, http.StatusNoContent)
	}
	if !called {
		t.Fatal("case-mismatched path was handled by PageRoute")
	}
}

func TestPageRouteMatchesExactPath(t *testing.T) {
	called := false
	page := PageRoute("/Admin", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusAccepted)
	}))(http.NotFoundHandler())

	req := httptest.NewRequest(http.MethodGet, "/Admin", nil)
	rec := httptest.NewRecorder()
	page.ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("exact path returned status %d, want %d", rec.Code, http.StatusAccepted)
	}
	if !called {
		t.Fatal("exact path was not handled by PageRoute")
	}
}
