package middleware

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
)

func TestRouteHeadersPreservesMiddlewareState(t *testing.T) {
	for _, mode := range []string{"route", "any", "default", "direct", "unmatched"} {
		t.Run(mode, func(t *testing.T) {
			countRequests := func(next http.Handler) http.Handler {
				var count atomic.Int64
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("X-Request-Count", strconv.FormatInt(count.Add(1), 10))
					next.ServeHTTP(w, r)
				})
			}
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})
			var handler http.Handler
			switch mode {
			case "route":
				handler = RouteHeaders().Route("X-Region", "eu", countRequests).StatefulHandler(next)
			case "any":
				handler = RouteHeaders().RouteAny("X-Region", []string{"eu", "us"}, countRequests).StatefulHandler(next)
			case "default":
				handler = RouteHeaders().RouteDefault(countRequests).StatefulHandler(next)
			case "direct":
				handler = countRequests(next)
			case "unmatched":
				handler = RouteHeaders().Route("X-Region", "us", countRequests).StatefulHandler(next)
			}
			server := httptest.NewServer(handler)
			defer server.Close()
			for i := 1; i <= 3; i++ {
				req, err := http.NewRequest(http.MethodGet, server.URL, nil)
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("X-Region", "eu")
				resp, err := server.Client().Do(req)
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				want := strconv.Itoa(i)
				if mode == "unmatched" {
					want = ""
				}
				if got := resp.Header.Get("X-Request-Count"); got != want {
					t.Fatalf("request %d: counter = %q, want %q", i, got, want)
				}
				if resp.StatusCode != http.StatusNoContent {
					t.Fatalf("status = %d", resp.StatusCode)
				}
			}
		})
	}
}

func TestRouteHeadersStatefulHandlerBindsWinningMiddlewareOnce(t *testing.T) {
	var selected, fallback atomic.Int64
	wrap := func(calls *atomic.Int64, status int) func(http.Handler) http.Handler {
		return func(http.Handler) http.Handler {
			calls.Add(1)
			return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
			})
		}
	}
	hr := RouteHeaders().
		RouteAny("Origin", []string{"https://example.com"}, wrap(&selected, http.StatusNoContent)).
		Route("X-Region", "local", wrap(&fallback, http.StatusAccepted))
	first := hr.StatefulHandler(http.NotFoundHandler())
	second := hr.StatefulHandler(http.NotFoundHandler())
	if got := selected.Load() + fallback.Load(); got != 0 {
		t.Fatalf("binding called %d factories, want none", got)
	}
	hr["origin"][0].MatchAny[0] = NewPattern("https://other.example")
	request := func(handler http.Handler) int {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Origin", "https://example.com")
		req.Header.Set("X-Region", "local")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w.Code
	}

	var wg sync.WaitGroup
	statuses := make(chan int, 4)
	for range cap(statuses) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses <- request(first)
		}()
	}
	wg.Wait()
	close(statuses)
	for code := range statuses {
		if code != http.StatusNoContent {
			t.Errorf("first binding status = %d, want %d", code, http.StatusNoContent)
		}
	}
	if got := selected.Load(); got != 1 {
		t.Errorf("first binding called the selected factory %d times, want 1", got)
	}
	if code := request(second); code != http.StatusNoContent {
		t.Errorf("second binding status = %d, want %d", code, http.StatusNoContent)
	}
	if got := selected.Load(); got != 2 {
		t.Errorf("selected factory called %d times across two bindings, want 2", got)
	}
	if got := fallback.Load(); got != 0 {
		t.Errorf("nonwinning factory called %d times, want none", got)
	}
}
