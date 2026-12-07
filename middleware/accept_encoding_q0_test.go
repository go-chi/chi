package middleware

import "testing"

func TestMatchAcceptEncodingRejectsQZero(t *testing.T) {
	for _, accepted := range [][]string{
		{"gzip;q=0"},
		{"gzip;q=0.0"},
		{"gzip; q=0"},
	} {
		if matchAcceptEncoding(accepted, "gzip") {
			t.Errorf("matchAcceptEncoding(%q, gzip) = true, want false for q=0", accepted)
		}
	}
}

func TestMatchAcceptEncodingRejectsSubstring(t *testing.T) {
	for _, accepted := range [][]string{
		{"xgzip"},
		{"notgzip"},
		{"gzipper"},
	} {
		if matchAcceptEncoding(accepted, "gzip") {
			t.Errorf("matchAcceptEncoding(%q, gzip) = true, want false (substring, not token)", accepted)
		}
	}
}
