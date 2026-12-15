package middleware

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type pushOnlyResponseWriter struct {
	http.ResponseWriter
	push func(string, *http.PushOptions) error
}

func (w pushOnlyResponseWriter) Push(target string, opts *http.PushOptions) error {
	return w.push(target, opts)
}

func TestWrapResponseWriterPreservesPushWithoutFlush(t *testing.T) {
	wantErr := errors.New("push failed")
	opts := &http.PushOptions{Method: http.MethodHead}
	calls := 0
	original := pushOnlyResponseWriter{
		ResponseWriter: httptest.NewRecorder(),
		push: func(target string, gotOpts *http.PushOptions) error {
			calls++
			if target != "/asset" || gotOpts != opts {
				t.Fatalf("Push(%q, %v), want Push(/asset, %v)", target, gotOpts, opts)
			}
			return wantErr
		},
	}

	wrapped := NewWrapResponseWriter(original, 2)
	if _, ok := wrapped.(http.Flusher); ok {
		t.Error("wrapper must not claim to support Flush")
	}
	pusher, ok := wrapped.(http.Pusher)
	if !ok {
		t.Fatal("wrapper dropped http.Pusher")
	}
	if err := pusher.Push("/asset", opts); err != wantErr {
		t.Fatalf("Push error = %v, want %v", err, wantErr)
	}
	if calls != 1 {
		t.Fatalf("Push called %d times, want 1", calls)
	}
}
