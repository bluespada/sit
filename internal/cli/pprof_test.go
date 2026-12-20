package cli

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPprofMuxShouldServeIndex(t *testing.T) {
	server := httptest.NewServer(pprofMux())
	defer server.Close()

	res, err := http.Get(server.URL + "/debug/pprof/")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if res.StatusCode != http.StatusOK || !strings.Contains(string(body), "Types of profiles") {
		t.Fatalf("status=%d body=%q, want pprof index", res.StatusCode, string(body))
	}
}

func TestServePprofShouldRejectBadAddress(t *testing.T) {
	if stop, err := servePprof("bad addr", io.Discard); err == nil {
		stop()
		t.Fatal("servePprof should reject a bad address")
	}
}

func TestHelpShouldMentionDebugPprof(t *testing.T) {
	var stdout, stderr strings.Builder

	code := Run([]string{"-h"}, &stdout, &stderr)

	if code != 0 || !strings.Contains(stderr.String()+stdout.String(), "debug-pprof") {
		t.Fatalf("code=%d help=%q, want debug-pprof in usage", code, stderr.String()+stdout.String())
	}
}
