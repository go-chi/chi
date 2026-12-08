package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestRouteHeaders(t *testing.T) {
	t.Run("empty router should call next handler exactly once", func(t *testing.T) {
		var callCount atomic.Int32

		hr := RouteHeaders()

		handler := hr.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			callCount.Add(1)
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest("GET", "/", nil)
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if callCount.Load() != 1 {
			t.Errorf("expected next handler to be called exactly once, but was called %d times", callCount.Load())
		}
	})

	t.Run("matching header should route to correct middleware", func(t *testing.T) {
		var matchedRoute string

		hr := RouteHeaders().
			Route("Host", "example.com", func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					matchedRoute = "example.com"
					next.ServeHTTP(w, r)
				})
			}).
			Route("Host", "other.com", func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					matchedRoute = "other.com"
					next.ServeHTTP(w, r)
				})
			})

		handler := hr.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest("GET", "/", nil)
		req.Host = "example.com"
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if matchedRoute != "example.com" {
			t.Errorf("expected matched route to be 'example.com', got '%s'", matchedRoute)
		}
	})

	t.Run("wildcard pattern should match", func(t *testing.T) {
		var matched bool

		hr := RouteHeaders().
			Route("Host", "*.example.com", func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					matched = true
					next.ServeHTTP(w, r)
				})
			})

		handler := hr.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest("GET", "/", nil)
		req.Host = "api.example.com"
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if !matched {
			t.Error("expected wildcard pattern to match")
		}
	})

	t.Run("default route should be used when no match", func(t *testing.T) {
		var usedDefault bool

		hr := RouteHeaders().
			Route("Host", "example.com", func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					next.ServeHTTP(w, r)
				})
			}).
			RouteDefault(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					usedDefault = true
					next.ServeHTTP(w, r)
				})
			})

		handler := hr.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest("GET", "/", nil)
		req.Host = "other.com"
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if !usedDefault {
			t.Error("expected default route to be used when no match")
		}
	})

	t.Run("RouteAny should match any of the provided patterns", func(t *testing.T) {
		var matched bool

		hr := RouteHeaders().
			RouteAny("Content-Type", []string{"application/json", "application/xml"}, func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					matched = true
					next.ServeHTTP(w, r)
				})
			})

		handler := hr.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		// Test with application/json
		req := httptest.NewRequest("POST", "/", nil)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if !matched {
			t.Error("expected RouteAny to match 'application/json'")
		}

		// Reset and test with application/xml
		matched = false
		req = httptest.NewRequest("POST", "/", nil)
		req.Header.Set("Content-Type", "application/xml")
		rec = httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if !matched {
			t.Error("expected RouteAny to match 'application/xml'")
		}
	})

	t.Run("no match and no default should call next handler", func(t *testing.T) {
		var nextCalled bool

		hr := RouteHeaders().
			Route("Host", "example.com", func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					t.Error("unexpected Host match")
				})
			})

		handler := hr.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			nextCalled = true
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest("GET", "/", nil)
		req.Host = "other.com"
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if !nextCalled {
			t.Error("expected next handler to be called when no match and no default")
		}
	})

	t.Run("MixedCaseHeaderPatternMatching", func(t *testing.T) {
		matched := false
		routes := RouteHeaders().Route("X-Tier", "Gold", func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				matched = true
				next.ServeHTTP(w, r)
			})
		})

		handler := routes.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		req := httptest.NewRequest("GET", "/", nil)
		req.Header.Set("X-Tier", "Gold")
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if !matched {
			t.Error("expected RouteHeaders to match mixed-case pattern with mixed-case header value")
		}
	})
}

func TestRouteHeadersHostWithPort(t *testing.T) {
	matched := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler := RouteHeaders().
		Route("Host", "*.example.com:8080", New(matched)).
		Handler(http.NotFoundHandler())

	for _, tt := range []struct {
		host   string
		status int
	}{
		{"api.example.com:8080", http.StatusNoContent},
		{"api.example.com", http.StatusNotFound},
		{"api.example.com:8081", http.StatusNotFound},
	} {
		t.Run(tt.host, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Host = tt.host
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.status {
				t.Errorf("status = %d, want %d", rec.Code, tt.status)
			}
		})
	}
}

func TestRouteHeadersHostAuthority(t *testing.T) {
	respond := func(status int) func(http.Handler) http.Handler {
		return New(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
		}))
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := RouteHeaders().
		RouteAny("Host", []string{"example.com", "*.example.net"}, respond(http.StatusNoContent)).
		Route("X-Region", "local", respond(http.StatusAccepted)).
		RouteDefault(respond(http.StatusNotFound)).
		Handler(next)
	direct := HeaderRouter{
		"HoSt": {{MatchOne: NewPattern("example.com"), Middleware: respond(http.StatusNoContent)}},
	}.Handler(next)

	for _, tt := range []struct {
		name       string
		handler    http.Handler
		host       string
		hostHeader string
		region     string
		status     int
	}{
		{"authority wins", handler, "Example.COM", "other.example", "", http.StatusNoContent},
		{"wildcard authority", handler, "deep.api.example.net", "", "", http.StatusNoContent},
		{"port is part of authority", handler, "api.example.net:8080", "", "", http.StatusNotFound},
		{"map-only Host is ignored", handler, "", "example.com", "", http.StatusNotFound},
		{"ordinary header matches", handler, "other.example", "", "LOCAL", http.StatusAccepted},
		{"ordinary header misses", handler, "other.example", "", "remote", http.StatusNotFound},
		{"direct map key", direct, "example.com", "", "", http.StatusNoContent},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Host = tt.host
			if tt.hostHeader != "" {
				req.Header.Set("Host", tt.hostHeader)
			}
			if tt.region != "" {
				req.Header.Set("X-Region", tt.region)
			}
			rec := httptest.NewRecorder()
			tt.handler.ServeHTTP(rec, req)

			if rec.Code != tt.status {
				t.Errorf("status = %d, want %d", rec.Code, tt.status)
			}
		})
	}
}

func TestRouteHeadersSubdomainExample(t *testing.T) {
	main := chi.NewRouter()
	subdomain := chi.NewRouter()
	main.Use(RouteHeaders().Route("Host", "*.example.com", New(subdomain)).Handler)
	main.Get("/", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "main")
	})
	subdomain.Get("/", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "subdomain")
	})

	server := httptest.NewServer(main)
	defer server.Close()
	for _, tt := range []struct{ host, body string }{
		{"api.example.com", "subdomain"},
		{"example.com", "main"},
	} {
		t.Run(tt.host, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, server.URL, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Host = tt.host
			resp, err := server.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusOK || string(body) != tt.body {
				t.Errorf("response = %d %q, want %d %q", resp.StatusCode, body, http.StatusOK, tt.body)
			}
		})
	}
}

func TestPattern(t *testing.T) {
	tests := []struct {
		pattern  string
		value    string
		expected bool
	}{
		{"example.com", "example.com", true},
		{"example.com", "other.com", false},
		{"*.example.com", "api.example.com", true},
		{"*.example.com", "example.com", false},
		{"api.*", "api.example.com", true},
		{"*", "anything", true},
		{"prefix*suffix", "prefixmiddlesuffix", true},
		{"prefix*suffix", "prefixsuffix", true},
		{"prefix*suffix", "wrongmiddlesuffix", false},
	}

	for _, tt := range tests {
		t.Run(tt.pattern+"_"+tt.value, func(t *testing.T) {
			p := NewPattern(tt.pattern)
			if got := p.Match(tt.value); got != tt.expected {
				t.Errorf("Pattern(%q).Match(%q) = %v, want %v", tt.pattern, tt.value, got, tt.expected)
			}
		})
	}
}

func TestRouteHeadersDeterministicPrecedence(t *testing.T) {
	type rule struct {
		key, pattern, name string
	}
	region := rule{"X-Region", "example.com", "region"}
	origin := rule{"Origin", "https://example.com", "origin"}
	wildcard := rule{"Origin", "*", "origin wildcard"}
	for _, tt := range []struct {
		name   string
		rules  []rule
		direct bool
		want   string
	}{
		{"earlier key and first matching rule", []rule{region, origin, wildcard}, false, "origin"},
		{"reverse key registration", []rule{origin, wildcard, region}, false, "origin"},
		{"earlier key misses", []rule{{"Origin", "https://other.example", "other"}, region}, false, "region"},
		{"Host and ordinary header", []rule{origin, {"Host", "example.com", "host"}}, false, "host"},
		{"direct mixed-case keys", []rule{{"origin", origin.pattern, origin.name}, region}, true, "region"},
		{"direct empty key", []rule{region, {"", "local", "empty key"}}, true, "empty key"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var factories, handlers []string
			hr := RouteHeaders()
			for _, rule := range tt.rules {
				middleware := func(next http.Handler) http.Handler {
					factories = append(factories, rule.name)
					return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						handlers = append(handlers, rule.name)
					})
				}
				if tt.direct {
					hr[rule.key] = append(hr[rule.key], HeaderRoute{MatchOne: NewPattern(rule.pattern), Middleware: middleware})
				} else {
					hr.Route(rule.key, rule.pattern, middleware)
				}
			}
			handler := hr.Handler(http.NotFoundHandler())
			if len(factories) != 0 {
				t.Fatalf("binding Handler called factories %v", factories)
			}
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Host = "example.com"
			req.Header.Set("X-Region", "example.com")
			req.Header.Set("Origin", "https://example.com")
			req.Header.Set("", "local")
			for i := 0; i < 100; i++ {
				factories, handlers = factories[:0], handlers[:0]
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, req)
				if len(factories) != 1 || factories[0] != tt.want || len(handlers) != 1 || handlers[0] != tt.want {
					t.Fatalf("request %d called factories %v and handlers %v, want only %q", i, factories, handlers, tt.want)
				}
				if rec.Code != http.StatusOK {
					t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
				}
			}
		})
	}
}

func TestRouteHeadersChangesAfterHandlerBinding(t *testing.T) {
	respond := func(status int) func(http.Handler) http.Handler {
		return New(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
		}))
	}

	hr := RouteHeaders()
	handler := hr.Handler(http.NotFoundHandler())
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Region", "local")
	req.Header.Set("Origin", "https://example.com")
	check := func(want int) {
		t.Helper()
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("status = %d, want %d", rec.Code, want)
		}
	}

	check(http.StatusNotFound)
	hr.Route("X-Region", "local", respond(http.StatusAccepted))
	check(http.StatusAccepted)
	hr.Route("Origin", "https://example.com", respond(http.StatusNoContent))
	check(http.StatusNoContent)
	hr["origin"][0].MatchOne = NewPattern("https://other.example")
	check(http.StatusAccepted)
	delete(hr, "x-region")
	hr.RouteDefault(respond(http.StatusTemporaryRedirect))
	check(http.StatusTemporaryRedirect)
	hr.RouteDefault(respond(http.StatusGone))
	check(http.StatusGone)
	delete(hr, "*")
	check(http.StatusNotFound)
}
