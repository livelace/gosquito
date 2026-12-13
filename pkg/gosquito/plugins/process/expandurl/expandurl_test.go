package expandurlProcess

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// A half-closed connection counter verifies that response bodies are closed
// on both paths: redirect "error" (CheckRedirect) and plain response.
func TestGetRedirectFromServerClosesBody(t *testing.T) {
	var openConns int64
	var maxOpen int64

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := atomic.AddInt64(&openConns, 1)
		for {
			max := atomic.LoadInt64(&maxOpen)
			if cur <= max || atomic.CompareAndSwapInt64(&maxOpen, max, cur) {
				break
			}
		}

		// Reasonably large body: if it is not closed, connections stay open.
		w.Header().Set("Content-Length", "65536")
		w.Write(make([]byte, 65536))
		atomic.AddInt64(&openConns, -1)
	}))
	defer server.Close()

	p := &Plugin{OptionTimeout: 5, OptionUserAgent: "gosquito-test"}

	// No redirect: plain 200 response path must close the body.
	for i := 0; i < 10; i++ {
		got, ok := getRedirectFromServer(p, server.URL)
		if ok {
			t.Fatalf("unexpected redirect detected: %s", got)
		}
		if got != server.URL {
			t.Fatalf("url must be returned unchanged, got: %s", got)
		}
	}

	// Redirect path: server replies 302, CheckRedirect produces error,
	// response must still be closed.
	redirectTarget := server.URL + "/target"
	redirectServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", redirectTarget)
		w.WriteHeader(http.StatusFound)
	}))
	defer redirectServer.Close()

	for i := 0; i < 10; i++ {
		got, ok := getRedirectFromServer(p, redirectServer.URL)
		if !ok {
			t.Fatalf("redirect location not detected")
		}
		if got != redirectTarget {
			t.Fatalf("unexpected location: %s", got)
		}
	}

	// Invalid request path must not panic and must return the input url.
	// Port 1 on the loopback refuses instantly, keeping the test fast.
	got, ok := getRedirectFromServer(p, "http://127.0.0.1:1/unreachable")
	if ok || got != "http://127.0.0.1:1/unreachable" {
		t.Fatalf("unreachable host must return input url and false, got: %s, %v", got, ok)
	}

	time.Sleep(50 * time.Millisecond)
}

func TestExpandUrlStopsOnDepth(t *testing.T) {
	var hits int64

	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&hits, 1)
		w.Header().Set("Location", serverURL+"/next")
		w.WriteHeader(http.StatusFound)
	}))
	defer server.Close()
	serverURL = server.URL

	p := &Plugin{OptionTimeout: 5, OptionUserAgent: "gosquito-test"}

	// depth 0: no requests at all.
	got := expandUrl(p, server.URL, "", 0)
	if got != server.URL || atomic.LoadInt64(&hits) != 0 {
		t.Fatalf("depth 0 must return url as is, got: %s, hits: %d", got, hits)
	}

	// depth 2: exactly two levels of redirects.
	got = expandUrl(p, server.URL, "", 2)
	if atomic.LoadInt64(&hits) != 2 {
		t.Fatalf("expected exactly 2 requests, got: %d", hits)
	}
	if got == server.URL {
		t.Fatalf("url must be expanded, got: %s", got)
	}
}
