package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type countingResponseWriter struct {
	http.ResponseWriter
	writeHeaderCalls int
}

func (w *countingResponseWriter) WriteHeader(code int) {
	w.writeHeaderCalls++
	w.ResponseWriter.WriteHeader(code)
}

func TestTimeoutDoesNotWriteHeaderAfterHandlerResponse(t *testing.T) {
	h := Timeout(10 * time.Millisecond)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("partial"))
	}))

	cw := &countingResponseWriter{ResponseWriter: httptest.NewRecorder()}
	h.ServeHTTP(cw, httptest.NewRequest("GET", "/", nil))
	if cw.writeHeaderCalls != 1 {
		t.Fatalf("WriteHeader called %d times, want 1 (handler only, no extra 504)", cw.writeHeaderCalls)
	}
	if got := cw.ResponseWriter.(*httptest.ResponseRecorder).Code; got != http.StatusOK {
		t.Fatalf("status = %d, want 200", got)
	}
}
