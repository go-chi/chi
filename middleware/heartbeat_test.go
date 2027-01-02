package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestHeartbeat(t *testing.T) {
	endpoint := "/ping"

	r := chi.NewRouter()
	r.Use(Heartbeat(endpoint))
	r.Handle(endpoint, http.NotFoundHandler())

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, endpoint, http.NoBody)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("heartbeat: unexpected response code: %v", w.Code)
	}
	if w.Body.String() != "." {
		t.Errorf("heartbeat: unexpected response body: %q", w.Body.String())
	}
	if got := w.Header().Get("Content-Type"); got != "text/plain" {
		t.Errorf("heartbeat: unexpected Content-Type: %q", got)
	}
}

type writeCountingResponseWriter struct {
	http.ResponseWriter
	writeCalls int
}

func (w *writeCountingResponseWriter) Write(p []byte) (int, error) {
	w.writeCalls++
	return w.ResponseWriter.Write(p)
}

func TestHeartbeatHead(t *testing.T) {
	endpoint := "/ping"

	r := chi.NewRouter()
	r.Use(Heartbeat(endpoint))
	r.Handle(endpoint, http.NotFoundHandler())

	t.Run("recorder", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodHead, endpoint, http.NoBody)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("heartbeat HEAD: unexpected response code: %v", w.Code)
		}
		if got := w.Header().Get("Content-Type"); got != "text/plain" {
			t.Errorf("heartbeat HEAD: unexpected Content-Type: %q", got)
		}
		if w.Body.Len() != 0 {
			t.Errorf("heartbeat HEAD: expected empty response body, got %q", w.Body.String())
		}
	})

	t.Run("server", func(t *testing.T) {
		writeCalls := make(chan int, 1)
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			spy := &writeCountingResponseWriter{ResponseWriter: w}
			r.ServeHTTP(spy, req)
			writeCalls <- spy.writeCalls
		}))
		defer ts.Close()

		res, err := ts.Client().Head(ts.URL + endpoint)
		if err != nil {
			t.Fatalf("heartbeat HEAD request failed: %v", err)
		}
		defer res.Body.Close()

		calls := <-writeCalls
		if res.StatusCode != http.StatusOK {
			t.Errorf("heartbeat HEAD: unexpected response code: %v", res.StatusCode)
		}
		if ct := res.Header.Get("Content-Type"); ct != "text/plain" {
			t.Errorf("heartbeat HEAD: unexpected Content-Type: %q", ct)
		}
		if calls != 0 {
			t.Errorf("heartbeat HEAD: expected 0 Write calls, got %d", calls)
		}
	})
}
