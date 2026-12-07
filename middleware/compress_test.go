package middleware

import (
	"compress/flate"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestCompressor(t *testing.T) {
	r := chi.NewRouter()

	compressor := NewCompressor(5, "text/html", "text/css")
	if len(compressor.encoders) != 0 || len(compressor.pooledEncoders) != 2 {
		t.Errorf("gzip and deflate should be pooled")
	}

	compressor.SetEncoder("nop", func(w io.Writer, _ int) io.Writer {
		return w
	})

	if len(compressor.encoders) != 1 {
		t.Errorf("nop encoder should be stored in the encoders map")
	}

	r.Use(compressor.Handler)

	r.Get("/gethtml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("textstring"))
	})

	r.Get("/getcss", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("textstring"))
	})

	r.Get("/getplain", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("textstring"))
	})

	r.Get("/gethtml_case", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "Text/HTML")
		w.Write([]byte("textstring"))
	})

	r.Get("/gethtml_whitespace", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html ; charset=utf-8")
		w.Write([]byte("textstring"))
	})

	ts := httptest.NewServer(r)
	defer ts.Close()

	tests := []struct {
		name              string
		path              string
		expectedEncoding  string
		acceptedEncodings []string
	}{
		{
			name:              "no expected encodings due to no accepted encodings",
			path:              "/gethtml",
			acceptedEncodings: nil,
			expectedEncoding:  "",
		},
		{
			name:              "no expected encodings due to content type",
			path:              "/getplain",
			acceptedEncodings: nil,
			expectedEncoding:  "",
		},
		{
			name:              "gzip is only encoding",
			path:              "/gethtml",
			acceptedEncodings: []string{"gzip"},
			expectedEncoding:  "gzip",
		},
		{
			name:              "gzip is preferred over deflate",
			path:              "/getcss",
			acceptedEncodings: []string{"gzip", "deflate"},
			expectedEncoding:  "gzip",
		},
		{
			name:              "deflate is used",
			path:              "/getcss",
			acceptedEncodings: []string{"deflate"},
			expectedEncoding:  "deflate",
		},
		{

			name:              "nop is preferred",
			path:              "/getcss",
			acceptedEncodings: []string{"nop, gzip, deflate"},
			expectedEncoding:  "nop",
		},
		{
			name:              "case-insensitive content type",
			path:              "/gethtml_case",
			acceptedEncodings: []string{"gzip"},
			expectedEncoding:  "gzip",
		},
		{
			name:              "whitespace before parameter in content type",
			path:              "/gethtml_whitespace",
			acceptedEncodings: []string{"gzip"},
			expectedEncoding:  "gzip",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resp, respString := testRequestWithAcceptedEncodings(t, ts, "GET", tc.path, tc.acceptedEncodings...)
			if respString != "textstring" {
				t.Errorf("response text doesn't match; expected:%q, got:%q", "textstring", respString)
			}
			if got := resp.Header.Get("Content-Encoding"); got != tc.expectedEncoding {
				t.Errorf("expected encoding %q but got %q", tc.expectedEncoding, got)
			}

		})

	}
}

func TestCompressorDefaultTextTypes(t *testing.T) {
	for _, contentType := range []string{"text/markdown", "text/csv", "text/vtt"} {
		t.Run(contentType, func(t *testing.T) {
			r := chi.NewRouter()
			r.Use(Compress(5))
			r.Get("/", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", contentType)
				w.Write([]byte("textstring"))
			})

			ts := httptest.NewServer(r)
			defer ts.Close()

			resp, body := testRequestWithAcceptedEncodings(t, ts, "GET", "/", "gzip")
			if body != "textstring" {
				t.Errorf("response text doesn't match; expected:%q, got:%q", "textstring", body)
			}
			if got := resp.Header.Get("Content-Encoding"); got != "gzip" {
				t.Errorf("expected encoding %q but got %q", "gzip", got)
			}
		})
	}
}

func TestCompressorRegistrationNormalization(t *testing.T) {
	t.Run("mixed-case and whitespace custom type", func(t *testing.T) {
		r := chi.NewRouter()
		r.Use(NewCompressor(5, " Text/HTML ").Handler)
		r.Get("/html", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("textstring"))
		})
		r.Get("/plain", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain")
			w.Write([]byte("textstring"))
		})

		ts := httptest.NewServer(r)
		defer ts.Close()

		resp, body := testRequestWithAcceptedEncodings(t, ts, "GET", "/html", "gzip")
		if body != "textstring" {
			t.Errorf("response text doesn't match; expected:%q, got:%q", "textstring", body)
		}
		if got := resp.Header.Get("Content-Encoding"); got != "gzip" {
			t.Errorf("expected encoding %q but got %q", "gzip", got)
		}

		resp, body = testRequestWithAcceptedEncodings(t, ts, "GET", "/plain", "gzip")
		if body != "textstring" {
			t.Errorf("response text doesn't match; expected:%q, got:%q", "textstring", body)
		}
		if got := resp.Header.Get("Content-Encoding"); got != "" {
			t.Errorf("expected encoding %q but got %q", "", got)
		}
	})

	t.Run("uppercase wildcard", func(t *testing.T) {
		r := chi.NewRouter()
		r.Use(NewCompressor(5, "TEXT/*").Handler)
		r.Get("/html", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("textstring"))
		})
		r.Get("/json", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte("textstring"))
		})

		ts := httptest.NewServer(r)
		defer ts.Close()

		resp, body := testRequestWithAcceptedEncodings(t, ts, "GET", "/html", "gzip")
		if body != "textstring" {
			t.Errorf("response text doesn't match; expected:%q, got:%q", "textstring", body)
		}
		if got := resp.Header.Get("Content-Encoding"); got != "gzip" {
			t.Errorf("expected encoding %q but got %q", "gzip", got)
		}

		resp, body = testRequestWithAcceptedEncodings(t, ts, "GET", "/json", "gzip")
		if body != "textstring" {
			t.Errorf("response text doesn't match; expected:%q, got:%q", "textstring", body)
		}
		if got := resp.Header.Get("Content-Encoding"); got != "" {
			t.Errorf("expected encoding %q but got %q", "", got)
		}
	})
}

func TestCompressorBlankRegistration(t *testing.T) {
	for _, tt := range []struct {
		name        string
		types       []string
		contentType string
		encoding    string
	}{
		{name: "blank registration", types: []string{" \t"}},
		{name: "empty registration", types: []string{""}},
		{name: "blank response type", types: []string{"", " "}, contentType: " \t"},
		{name: "no default fallback", types: []string{"", " "}, contentType: "text/html"},
		{name: "normalized match with blanks", types: []string{"", " \t", " Text/HTML "}, contentType: "Text/HTML ; charset=UTF-8", encoding: "gzip"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			handler := NewCompressor(5, tt.types...).Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tt.contentType != "" {
					w.Header().Set("Content-Type", tt.contentType)
				}
				w.WriteHeader(http.StatusOK)
				io.WriteString(w, "textstring")
			}))

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("Accept-Encoding", "gzip")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			resp := rec.Result()
			if got := resp.Header.Get("Content-Encoding"); got != tt.encoding {
				t.Errorf("Content-Encoding = %q, want %q", got, tt.encoding)
			}
			if got := resp.Header.Get("Content-Type"); got != tt.contentType {
				t.Errorf("Content-Type = %q, want %q", got, tt.contentType)
			}
			if got := decodeResponseBody(t, resp); got != "textstring" {
				t.Errorf("body = %q, want %q", got, "textstring")
			}
		})
	}
}

func TestCompressorWildcards(t *testing.T) {
	tests := []struct {
		name       string
		recover    string
		types      []string
		typesCount int
		wcCount    int
	}{
		{
			name:       "defaults",
			typesCount: len(defaultCompressibleContentTypes),
		},
		{
			name:       "no wildcard",
			types:      []string{"text/plain", "text/html"},
			typesCount: 2,
		},
		{
			name:    "invalid wildcard #1",
			types:   []string{"audio/*wav"},
			recover: "middleware/compress: Unsupported content-type wildcard pattern 'audio/*wav'. Only '<type>/*' supported",
		},
		{
			name:    "invalid wildcard mixed case preserves caller input",
			types:   []string{"Audio/*WAV"},
			recover: "middleware/compress: Unsupported content-type wildcard pattern 'Audio/*WAV'. Only '<type>/*' supported",
		},
		{
			name:    "invalid wildcard #2",
			types:   []string{"application*/*"},
			recover: "middleware/compress: Unsupported content-type wildcard pattern 'application*/*'. Only '<type>/*' supported",
		},
		{
			name:    "catch-all wildcard #1",
			types:   []string{"*/*"},
			recover: "middleware/compress: Unsupported content-type wildcard pattern '*/*'. Only '<type>/*' supported",
		},
		{
			name:    "catch-all wildcard #2",
			types:   []string{"/*"},
			recover: "middleware/compress: Unsupported content-type wildcard pattern '/*'. Only '<type>/*' supported",
		},
		{
			name:    "valid wildcard",
			types:   []string{"text/*"},
			wcCount: 1,
		},
		{
			name:    "uppercase wildcard",
			types:   []string{"TEXT/*"},
			wcCount: 1,
		},
		{
			name:       "mixed",
			types:      []string{"audio/wav", "text/*"},
			typesCount: 1,
			wcCount:    1,
		},
		{
			name:       "mixed-case type with whitespace",
			types:      []string{" Text/HTML "},
			typesCount: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if tt.recover == "" {
					tt.recover = "<nil>"
				}
				if r := recover(); tt.recover != fmt.Sprintf("%v", r) {
					t.Errorf("Unexpected value recovered: %v", r)
				}
			}()
			compressor := NewCompressor(5, tt.types...)
			if len(compressor.allowedTypes) != tt.typesCount {
				t.Errorf("expected %d allowedTypes, got %d", tt.typesCount, len(compressor.allowedTypes))
			}
			if len(compressor.allowedWildcards) != tt.wcCount {
				t.Errorf("expected %d allowedWildcards, got %d", tt.wcCount, len(compressor.allowedWildcards))
			}
		})
	}
}

func testRequestWithAcceptedEncodings(t *testing.T, ts *httptest.Server, method, path string, encodings ...string) (*http.Response, string) {
	req, err := http.NewRequest(method, ts.URL+path, nil)
	if err != nil {
		t.Fatal(err)
		return nil, ""
	}
	if len(encodings) > 0 {
		encodingsString := strings.Join(encodings, ",")
		req.Header.Set("Accept-Encoding", encodingsString)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
		return nil, ""
	}

	respBody := decodeResponseBody(t, resp)
	defer resp.Body.Close()

	return resp, respBody
}

func decodeResponseBody(t *testing.T, resp *http.Response) string {
	var reader io.ReadCloser
	switch resp.Header.Get("Content-Encoding") {
	case "gzip":
		var err error
		reader, err = gzip.NewReader(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
	case "deflate":
		reader = flate.NewReader(resp.Body)
	default:
		reader = resp.Body
	}
	respBody, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
		return ""
	}
	reader.Close()

	return string(respBody)
}

type flushErrorRecorder struct {
	*httptest.ResponseRecorder
	err error
}

func (w *flushErrorRecorder) FlushError() error {
	w.Flush()
	return w.err
}

func TestCompressFlushError(t *testing.T) {
	for _, encoding := range []string{"identity", "gzip"} {
		t.Run(encoding, func(t *testing.T) {
			want := io.ErrClosedPipe
			rec := &flushErrorRecorder{httptest.NewRecorder(), want}
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("Accept-Encoding", encoding)
			Compress(5)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/plain")
				if _, err := io.WriteString(w, "hello"); err != nil {
					t.Fatal(err)
				}
				if got := http.NewResponseController(w).Flush(); got != want {
					t.Errorf("Flush() = %v, want %v", got, want)
				}
			})).ServeHTTP(rec, req)
		})
	}
}

type failingFlushEncoder struct{ io.Writer }

func (failingFlushEncoder) Flush() error { return io.ErrShortWrite }

func TestCompressEncoderFlushError(t *testing.T) {
	rec := httptest.NewRecorder()
	cw := &compressResponseWriter{ResponseWriter: rec, w: failingFlushEncoder{rec}, compressible: true}
	if got := http.NewResponseController(cw).Flush(); got != io.ErrShortWrite {
		t.Errorf("Flush() = %v, want %v", got, io.ErrShortWrite)
	}
	if rec.Flushed {
		t.Error("flushed transport after encoder failure")
	}
}
