package middleware

import (
	"net/http"
	"slices"
	"strings"
	"sync"
)

// RouteHeaders is a neat little header-based router that allows you to direct
// the flow of a request through a middleware stack based on a request header.
//
// When multiple header keys have a matching rule, the lexicographically smallest
// stored key wins. Within that key's group, the first matching rule wins.
// Route and RouteAny store lowercase keys. Keys set directly in the HeaderRouter
// map retain their spelling.
//
// Host rules match Request.Host, including any port. Use lowercase patterns
// and include the port if it is present in the authority you want to match.
// When upgrading from the earlier example, remove the rule that passes the
// main router back to itself through middleware.New.
//
// For example, lets say you'd like to setup multiple routers depending on the
// request Host header, you could then do something as so:
//
//	r := chi.NewRouter()
//	rSubdomain := chi.NewRouter()
//
//	// Requests matching "*.example.com" go to rSubdomain, others fall through to r.
//	r.Use(middleware.RouteHeaders().
//		Route("Host", "*.example.com", middleware.New(rSubdomain)).
//		Handler)
//
//	// Define routes on the main router (handles non-subdomain requests)
//	r.Get("/", h)
//
//	// Define routes on the subdomain router
//	rSubdomain.Get("/", h2)
//
// Another example, imagine you want to setup multiple CORS handlers, where for
// your origin servers you allow authorized requests, but for third-party public
// requests, authorization is disabled.
//
//	r := chi.NewRouter()
//	r.Use(middleware.RouteHeaders().
//		Route("Origin", "https://app.skyweaver.net", cors.Handler(cors.Options{
//			AllowedOrigins:   []string{"https://api.skyweaver.net"},
//			AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
//			AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
//			AllowCredentials: true, // <----------<<< allow credentials
//		})).
//		Route("Origin", "*", cors.Handler(cors.Options{
//			AllowedOrigins:   []string{"*"},
//			AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
//			AllowedHeaders:   []string{"Accept", "Content-Type"},
//			AllowCredentials: false, // <----------<<< do not allow credentials
//		})).
//		Handler)
func RouteHeaders() HeaderRouter {
	return HeaderRouter{}
}

type HeaderRouter map[string][]HeaderRoute

func (hr HeaderRouter) Route(header, match string, middlewareHandler func(next http.Handler) http.Handler) HeaderRouter {
	header = strings.ToLower(header)
	k := hr[header]
	if k == nil {
		hr[header] = []HeaderRoute{}
	}
	hr[header] = append(hr[header], HeaderRoute{MatchOne: NewPattern(match), Middleware: middlewareHandler})
	return hr
}

func (hr HeaderRouter) RouteAny(header string, match []string, middlewareHandler func(next http.Handler) http.Handler) HeaderRouter {
	header = strings.ToLower(header)
	k := hr[header]
	if k == nil {
		hr[header] = []HeaderRoute{}
	}
	patterns := []Pattern{}
	for _, m := range match {
		patterns = append(patterns, NewPattern(m))
	}
	hr[header] = append(hr[header], HeaderRoute{MatchAny: patterns, Middleware: middlewareHandler})
	return hr
}

func (hr HeaderRouter) RouteDefault(handler func(next http.Handler) http.Handler) HeaderRouter {
	hr["*"] = []HeaderRoute{{Middleware: handler}}
	return hr
}

func (hr HeaderRouter) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(hr) == 0 {
			// skip if no routes set
			next.ServeHTTP(w, r)
			return
		}

		var bestKey string
		var best *HeaderRoute
		for header, matchers := range hr {
			if best != nil && header >= bestKey {
				continue
			}
			var headerValue string
			if strings.EqualFold(header, "Host") {
				headerValue = r.Host
			} else {
				headerValue = r.Header.Get(header)
			}
			if headerValue == "" {
				continue
			}
			headerValue = strings.ToLower(headerValue)
			for i := range matchers {
				if matchers[i].IsMatch(headerValue) {
					bestKey, best = header, &matchers[i]
					break
				}
			}
		}
		if best != nil {
			best.Middleware(next).ServeHTTP(w, r)
			return
		}

		// if no match, check for "*" default route
		matcher, ok := hr["*"]
		if !ok || matcher[0].Middleware == nil {
			next.ServeHTTP(w, r)
			return
		}
		matcher[0].Middleware(next).ServeHTTP(w, r)
	})
}

// StatefulHandler snapshots the routes and creates each middleware on its first
// match. Later matches reuse the same middleware instance. Each call creates an
// independent set of handlers.
func (hr HeaderRouter) StatefulHandler(next http.Handler) http.Handler {
	routes := make(HeaderRouter, len(hr))
	for header, matchers := range hr {
		routes[header] = slices.Clone(matchers)
		for i := range routes[header] {
			route := &routes[header][i]
			route.MatchAny = slices.Clone(route.MatchAny)
			if middleware := route.Middleware; middleware != nil {
				handler := sync.OnceValue(func() http.Handler { return middleware(next) })
				route.Middleware = func(http.Handler) http.Handler { return handler() }
			}
		}
	}
	return routes.Handler(next)
}

type HeaderRoute struct {
	Middleware func(next http.Handler) http.Handler
	MatchOne   Pattern
	MatchAny   []Pattern
}

func (r HeaderRoute) IsMatch(value string) bool {
	if len(r.MatchAny) > 0 {
		for _, m := range r.MatchAny {
			if m.Match(value) {
				return true
			}
		}
	} else if r.MatchOne.Match(value) {
		return true
	}
	return false
}

type Pattern struct {
	prefix   string
	suffix   string
	wildcard bool
}

func NewPattern(value string) Pattern {
	p := Pattern{}
	p.prefix, p.suffix, p.wildcard = strings.Cut(value, "*")
	return p
}

func (p Pattern) Match(v string) bool {
	if !p.wildcard {
		return p.prefix == v
	}
	return len(v) >= len(p.prefix+p.suffix) && strings.HasPrefix(v, p.prefix) && strings.HasSuffix(v, p.suffix)
}
