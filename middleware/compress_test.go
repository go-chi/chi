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
	"time"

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
			name:              "x-gzip is aliased to gzip",
			path:              "/gethtml",
			acceptedEncodings: []string{"x-gzip"},
			expectedEncoding:  "gzip",
		},
		{
			name:              "x-gzip with zero quality falls back to deflate",
			path:              "/getcss",
			acceptedEncodings: []string{"x-gzip;q=0", "deflate"},
			expectedEncoding:  "deflate",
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

func TestMatchAcceptEncoding(t *testing.T) {
	tests := []struct {
		name     string
		accepted []string
		encoding string
		want     bool
	}{
		{name: "exact match", accepted: []string{"gzip"}, encoding: "gzip", want: true},
		{name: "case insensitive with whitespace", accepted: []string{" GZIP ; Q=0.5 "}, encoding: "gzip", want: true},
		{name: "whitespace around equals", accepted: []string{"\tGZIP ; Q \t= \t1.000\t"}, encoding: "gzip", want: true},
		{name: "zero quality", accepted: []string{"gzip;q=0"}, encoding: "gzip"},
		{name: "zero quality with dot", accepted: []string{"gzip;q=0."}, encoding: "gzip"},
		{name: "zero quality with decimals", accepted: []string{"gzip; q=0.000"}, encoding: "gzip"},
		{name: "positive quality", accepted: []string{"gzip;q=0.001"}, encoding: "gzip", want: true},
		{name: "one with dot", accepted: []string{"gzip;q=1."}, encoding: "gzip", want: true},
		{name: "encoding is not a substring", accepted: []string{"br"}, encoding: "b"},
		{name: "encoding suffix is not a match", accepted: []string{"bgzip"}, encoding: "gzip"},
		{name: "encoding prefix is not a match", accepted: []string{"gzipper"}, encoding: "gzip"},
		{name: "custom token punctuation", accepted: []string{"My-Coding+1"}, encoding: "my-coding+1", want: true},
		{name: "invalid token punctuation", accepted: []string{"bad/coding"}, encoding: "bad/coding"},
		{name: "Unicode lookalike", accepted: []string{"ſtatic"}, encoding: "static"},
		{name: "non-ASCII whitespace", accepted: []string{"gzip\u00a0"}, encoding: "gzip"},
		{name: "invalid quality", accepted: []string{"gzip;q=invalid"}, encoding: "gzip"},
		{name: "quality above one", accepted: []string{"gzip;q=1.1"}, encoding: "gzip"},
		{name: "bare quality parameter", accepted: []string{"gzip;q"}, encoding: "gzip"},
		{name: "empty parameter", accepted: []string{"gzip;"}, encoding: "gzip"},
		{name: "unknown parameter", accepted: []string{"gzip;level=1"}, encoding: "gzip"},
		{name: "duplicate quality parameters", accepted: []string{"gzip;q=1;q=0.5"}, encoding: "gzip"},
		{name: "malformed member cannot veto valid member", accepted: []string{"gzip;q=0;q=1", "gzip"}, encoding: "gzip", want: true},
		{name: "zero vetoes earlier positive", accepted: []string{"gzip", "gzip;q=0"}, encoding: "gzip"},
		{name: "zero vetoes later positive", accepted: []string{"gzip;q=0, GZIP;q=1"}, encoding: "gzip"},
		{name: "x-gzip alias for gzip", accepted: []string{"x-gzip"}, encoding: "gzip", want: true},
		{name: "x-gzip alias case insensitive", accepted: []string{"X-GZIP"}, encoding: "gzip", want: true},
		{name: "x-gzip alias with zero quality", accepted: []string{"x-gzip;q=0"}, encoding: "gzip"},
		{name: "x-gzip alias with positive quality", accepted: []string{"x-gzip;q=0.5"}, encoding: "gzip", want: true},
		{name: "x-gzip alias with whitespace and uppercase quality", accepted: []string{" X-GZIP ; Q=0.5 "}, encoding: "gzip", want: true},
		{name: "explicit gzip zero quality overrides x-gzip alias", accepted: []string{"gzip;q=0", "x-gzip;q=0.8"}, encoding: "gzip"},
		{name: "x-gzip alias before explicit gzip zero quality", accepted: []string{"x-gzip;q=0.8", "gzip;q=0"}, encoding: "gzip"},
		{name: "explicit gzip overrides x-gzip zero quality", accepted: []string{"x-gzip;q=0", "gzip"}, encoding: "gzip", want: true},
		{name: "explicit gzip before x-gzip zero quality", accepted: []string{"gzip", "x-gzip;q=0"}, encoding: "gzip", want: true},
		{name: "malformed gzip does not suppress alias", accepted: []string{"gzip;q=no", "x-gzip"}, encoding: "gzip", want: true},
		{name: "alias zero vetoes positive alias", accepted: []string{"x-gzip, X-GZIP;q=0"}, encoding: "gzip"},
		{name: "x-gzip alias with wildcard rejection", accepted: []string{"x-gzip", "*;q=0"}, encoding: "gzip", want: true},
		{name: "x-gzip zero quality with wildcard", accepted: []string{"x-gzip;q=0", "*"}, encoding: "gzip"},
		{name: "x-gzip does not match deflate", accepted: []string{"x-gzip"}, encoding: "deflate"},
		{name: "x-gzip matches explicit x-gzip encoder", accepted: []string{"x-gzip"}, encoding: "x-gzip", want: true},
		{name: "gzip does not match explicit x-gzip encoder", accepted: []string{"gzip"}, encoding: "x-gzip"},
		{name: "compress does not match explicit x-compress encoder", accepted: []string{"compress"}, encoding: "x-compress"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := matchAcceptEncoding(tt.accepted, tt.encoding); got != tt.want {
				t.Errorf("matchAcceptEncoding(%q, %q) = %t, want %t", tt.accepted, tt.encoding, got, tt.want)
			}
		})
	}

	for _, quality := range []string{".5", "-0", "+1", "0.5000", "1.0000", "1e0", "NaN", "Inf", "0x1p0", "０"} {
		if matchAcceptEncoding([]string{"gzip;q=" + quality}, "gzip") {
			t.Errorf("matched gzip with malformed qvalue %q", quality)
		}
	}
}

func TestCompressorAcceptEncoding(t *testing.T) {
	const body = "encodable response"
	compressor := NewCompressor(5)
	// Use a pass-through writer to test selection for the optional custom coding.
	compressor.SetEncoder("compress", func(w io.Writer, level int) io.Writer { return w })
	handler := compressor.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		io.WriteString(w, body)
	}))

	for _, tt := range []struct {
		name  string
		lines []string
		want  string
	}{
		{"absent header", nil, ""},
		{"empty header", []string{""}, ""},
		{"wildcard only", []string{"*"}, ""},
		{"identity only", []string{"identity"}, ""},
		{"unsupported token", []string{"bgzip"}, ""},
		{"refused coding", []string{"gzip;q=0."}, ""},
		{"exact weighted coding", []string{" GZIP ; Q = 0.001"}, "gzip"},
		{"malformed member ignored", []string{"gzip;q=.5, deflate"}, "deflate"},
		{"later line accepted", []string{"unknown", "gzip"}, "gzip"},
		{"combined refusal", []string{"gzip, GZIP;q=0, deflate"}, "deflate"},
		{"repeated line refusal", []string{"gzip", "GZIP;q=0", "deflate"}, "deflate"},
		{"legacy gzip", []string{"X-GZIP"}, "gzip"},
		{"canonical refusal wins", []string{"x-gzip", "gzip;q=0", "deflate"}, "deflate"},
		{"configured encoder order", []string{"gzip;q=1, compress;q=0.001"}, "compress"},
		{"legacy custom compress", []string{"X-COMPRESS"}, "compress"},
		{"canonical custom refusal wins", []string{"x-compress, compress;q=0"}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			for _, line := range tt.lines {
				req.Header.Add("Accept-Encoding", line)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			resp := rec.Result()
			if got := resp.Header.Get("Content-Encoding"); got != tt.want {
				resp.Body.Close()
				t.Fatalf("Content-Encoding = %q, want %q", got, tt.want)
			}
			if got := decodeResponseBody(t, resp); got != body {
				t.Errorf("body = %q, want %q", got, body)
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

func TestCompressorETag(t *testing.T) {
	body := strings.Repeat("hello chi\n", 500)

	tests := []struct {
		name           string
		etag           string
		acceptEncoding string
		expectedETag   string
		expectedRanges string
	}{
		{"strong ETag is weakened when compressed", `"v1"`, "gzip", `W/"v1"`, ""},
		{"weak ETag is kept when compressed", `W/"v1"`, "gzip", `W/"v1"`, ""},
		{"no ETag is added", "", "gzip", "", ""},
		{"strong ETag is kept when not compressed", `"v1"`, "", `"v1"`, "bytes"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := Compress(5)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.etag != "" {
					w.Header().Set("ETag", tc.etag)
				}
				http.ServeContent(w, r, "file.txt", time.Time{}, strings.NewReader(body))
			}))

			get := func(header, value string) *httptest.ResponseRecorder {
				r := httptest.NewRequest("GET", "/", nil)
				r.Header.Set("Accept-Encoding", tc.acceptEncoding)
				if header != "" {
					r.Header.Set(header, value)
				}
				if header == "If-Range" {
					r.Header.Set("Range", "bytes=10-")
				}
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				return w
			}

			w := get("", "")
			if got := w.Header().Get("ETag"); got != tc.expectedETag {
				t.Errorf("expected ETag %q but got %q", tc.expectedETag, got)
			}
			if got := w.Header().Get("Accept-Ranges"); got != tc.expectedRanges {
				t.Errorf("expected Accept-Ranges %q but got %q", tc.expectedRanges, got)
			}
			if tc.expectedETag == "" {
				return
			}

			if got := get("If-None-Match", tc.expectedETag).Code; got != http.StatusNotModified {
				t.Errorf("expected the ETag to revalidate with 304 but got %d", got)
			}

			// Resuming a compressed download must restart it, not append raw bytes.
			expectedCode := http.StatusOK
			if tc.acceptEncoding == "" {
				expectedCode = http.StatusPartialContent
			}
			if got := get("If-Range", tc.expectedETag).Code; got != expectedCode {
				t.Errorf("expected status %d for If-Range but got %d", expectedCode, got)
			}
		})
	}
}
