package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A reply the engine cuts short (it stopped while answering) must come back as an error, not as half a JSON
// document with status 200.
func TestAPIReplyCutShortIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000")
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"connections":[{"id":"1"`))
		w.(http.Flusher).Flush()
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			conn.Close()
		}
	}))
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, "http://")
	if b, _, err := apiReqTo(apiClient, addr, "GET", "/connections", nil); err == nil {
		t.Fatalf("cut-short reply accepted: %q", b)
	}

	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"connections":[]}`))
	}))
	defer ok.Close()
	b, code, err := apiReqTo(apiClient, strings.TrimPrefix(ok.URL, "http://"), "GET", "/connections", nil)
	if err != nil || code != 200 || string(b) != `{"connections":[]}` {
		t.Fatalf("whole reply: %q %d %v", b, code, err)
	}
}
