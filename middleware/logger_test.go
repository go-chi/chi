package middleware

import (
	"bufio"
	"bytes"
	"io"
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

func TestRequestLoggerEscapesRequestFields(t *testing.T) {
	var logs bytes.Buffer
	logger := log.New(&logs, "", 0)
	handler := RequestID(RequestLogger(&DefaultLogFormatter{Logger: logger, NoColor: true})(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, GetReqID(r.Context())+"|"+r.RequestURI)
		}),
	))
	server := httptest.NewServer(handler)
	defer server.Close()

	for _, tc := range []struct {
		name, id, path, wantID, wantPath string
	}{
		{"ordinary", "ordinary-id", "/ordinary", "[ordinary-id]", "/ordinary"},
		{"id line separator", "id\u2028forged", "/ordinary", "[id\\u2028forged]", "/ordinary"},
		{"id next line", "id\u0085forged", "/ordinary", "[id\\u0085forged]", "/ordinary"},
		{"uri line separator", "ordinary-id", "/a\u2028forged", "[ordinary-id]", "/a\\u2028forged"},
		{"uri next line", "ordinary-id", "/a\u0085forged", "[ordinary-id]", "/a\\u0085forged"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logs.Reset()
			conn, err := net.Dial("tcp", server.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if _, err := io.WriteString(conn, "GET "+tc.path+" HTTP/1.1\r\nHost: localhost\r\nX-Request-Id: "+tc.id+"\r\nConnection: close\r\n\r\n"); err != nil {
				t.Fatal(err)
			}
			response, err := io.ReadAll(conn)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.HasPrefix(response, []byte("HTTP/1.1 200 OK")) {
				t.Fatalf("request rejected: %q", response)
			}
			if !bytes.HasSuffix(response, []byte(tc.id+"|"+tc.path)) {
				t.Errorf("handler values changed: response = %q", response)
			}
			if got := logs.String(); !strings.Contains(got, tc.wantID) || !strings.Contains(got, tc.wantPath) || strings.ContainsAny(got, "\u2028\u0085") {
				t.Errorf("log = %q, want %q and %q without line separators", got, tc.wantID, tc.wantPath)
			}
		})
	}
}
