package rssIn

import (
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/livelace/gosquito/pkg/gosquito/core"
)

func newTestPlugin(timeout int) *Plugin {
	return &Plugin{
		Flow: &core.Flow{
			FlowName: "test-flow",
			FlowHash: "test-hash",
		},
		LogFields:          map[string]interface{}{},
		OptionSSLVerify:    true,
		OptionUserAgent:    "gosquito-test",
		OptionTimeout:      timeout,
		OptionProxyURL:     nil,
		OptionInputEncoding: DEFAULT_INPUT_ENCODING,
	}
}

// A slow server keeps the response open: fetchFeed must return on timeout,
// release the connection and not leave a goroutine blocked on the
// unbuffered result channel (H2 regression).
func TestFetchFeedTimeoutReleasesGoroutine(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	defer server.Close()
	go func() {
		time.Sleep(3 * time.Second)
		close(release)
	}()

	before := runtime.NumGoroutine()

	p := newTestPlugin(1)
	start := time.Now()
	_, err := fetchFeed(p, server.URL)
	elapsed := time.Since(start)

	if err == nil || !strings.Contains(err.Error(), "timeout") {
		t.Fatalf("expected timeout error, got: %v", err)
	}
	if elapsed > 3*time.Second {
		t.Fatalf("fetchFeed must return near the timeout, took: %v", elapsed)
	}

	// Give the canceled background goroutine time to finish.
	time.Sleep(500 * time.Millisecond)
	after := runtime.NumGoroutine()
	if after > before+2 {
		t.Fatalf("goroutines leaked: before=%d after=%d", before, after)
	}
}

// The happy path must still parse the feed.
func TestFetchFeedHappyPath(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>t</title>` +
			`<item><title>i1</title></item></channel></rss>`))
	}))
	defer server.Close()

	p := newTestPlugin(5)
	feed, err := fetchFeed(p, server.URL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if feed == nil || len(feed.Items) != 1 || feed.Items[0].Title != "i1" {
		t.Fatalf("unexpected feed: %+v", feed)
	}
}

// The error path (connection refused) must be reported without hanging.
func TestFetchFeedConnectionError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	server.Close() // port is now closed

	p := newTestPlugin(5)
	_, err := fetchFeed(p, server.URL)
	if err == nil {
		t.Fatal("expected error for closed server")
	}
	if strings.Contains(err.Error(), "timeout") {
		t.Fatalf("connection error must not surface as timeout: %v", err)
	}
}
