package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestCleanPath(t *testing.T) {
	r := chi.NewRouter()
	r.Use(CleanPath)
	r.Get("/users/1", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/users////1", nil)
	r.ServeHTTP(w, req)

	if w.Result().StatusCode != http.StatusOK {
		t.Errorf("clean path: unexpected response code: %v", w.Result().StatusCode)
	}
}

func TestCleanPathTrailingSlash(t *testing.T) {
	var route string
	r := chi.NewRouter()
	r.Use(CleanPath)
	r.Get("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { route = "root" }))
	r.Get("/items", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { route = "items" }))
	r.Get("/users/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { route = "users" }))
	r.Get("/users/{id}", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { route = "user " + chi.URLParam(r, "id") }))

	tests := []struct {
		path  string
		code  int
		route string
	}{
		{"/", http.StatusOK, "root"},
		{"//", http.StatusOK, "root"},
		{"/items", http.StatusOK, "items"},
		{"/items/", http.StatusNotFound, ""},
		{"/users/", http.StatusOK, "users"},
		{"/users///", http.StatusOK, "users"},
		{"/users/./", http.StatusOK, "users"},
		{"/users//1", http.StatusOK, "user 1"},
	}
	for _, tt := range tests {
		route = ""
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", tt.path, nil)
		r.ServeHTTP(w, req)

		if w.Code != tt.code || route != tt.route {
			t.Errorf("clean path %q: got %d %q, want %d %q", tt.path, w.Code, route, tt.code, tt.route)
		}
	}
}
