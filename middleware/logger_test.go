package middleware

import (
	"bufio"
	"bytes"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type testLoggerWriter struct {
	*httptest.ResponseRecorder
}

func (cw testLoggerWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return nil, nil, nil
}

type testLoggerUnwrapWriter struct {
	http.ResponseWriter
}

func (w testLoggerUnwrapWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func TestRequestLogger(t *testing.T) {
	testHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, ok := w.(http.Hijacker)
		if !ok {
			t.Errorf("http.Hijacker is unavailable on the writer. add the interface methods.")
		}
	})

	r := httptest.NewRequest("GET", "/", nil)
	w := testLoggerWriter{
		ResponseRecorder: httptest.NewRecorder(),
	}

	handler := DefaultLogger(testHandler)
	handler.ServeHTTP(w, r)
}

func TestRequestLoggerReadFrom(t *testing.T) {
	data := []byte("file data")
	testHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "file", time.Time{}, bytes.NewReader(data))
	})

	r := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()

	handler := DefaultLogger(testHandler)
	handler.ServeHTTP(w, r)

	assertEqual(t, data, w.Body.Bytes())
}

func TestRequestLoggerImplicitStatus(t *testing.T) {
	var writer bytes.Buffer
	formatter := &DefaultLogFormatter{Logger: log.New(&writer, "", 0), NoColor: true}
	handler := RequestLogger(formatter)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Result", "done")
	}))

	server := httptest.NewServer(handler)
	defer server.Close()
	response, err := server.Client().Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK || response.Header.Get("X-Result") != "done" {
		t.Fatalf("unexpected HTTP response: %d %v", response.StatusCode, response.Header)
	}
	server.Close()
	if !strings.Contains(writer.String(), " - 200 0B in ") {
		t.Fatalf("request log does not report the response status: %q", writer.String())
	}
}

func TestRequestLoggerDoesNotAssumeSuccessAfterHijack(t *testing.T) {
	underlying := testLoggerWriter{httptest.NewRecorder()}
	for _, tt := range []struct {
		name   string
		writer http.ResponseWriter
	}{
		{"direct", underlying},
		{"unwrapped", testLoggerUnwrapWriter{underlying}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var writer bytes.Buffer
			formatter := &DefaultLogFormatter{Logger: log.New(&writer, "", 0), NoColor: true}
			handler := RequestLogger(formatter)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _, err := http.NewResponseController(w).Hijack()
				if err != nil {
					t.Fatal(err)
				}
			}))
			handler.ServeHTTP(tt.writer, httptest.NewRequest(http.MethodGet, "/", nil))
			if !strings.Contains(writer.String(), " - 000 0B in ") {
				t.Fatalf("hijacked request log assumes a status: %q", writer.String())
			}
		})
	}
}

func TestRequestLoggerDoesNotAssumeSuccessAfterPanic(t *testing.T) {
	var writer bytes.Buffer
	formatter := &DefaultLogFormatter{Logger: log.New(&writer, "", 0), NoColor: true}
	handler := RequestLogger(formatter)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic(http.ErrAbortHandler)
	}))
	func() {
		defer func() {
			if recover() != http.ErrAbortHandler {
				t.Error("expected the handler panic to propagate")
			}
		}()
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	}()
	if !strings.Contains(writer.String(), " - 000 0B in ") {
		t.Fatalf("aborted request log assumes a status: %q", writer.String())
	}
}
