package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestWebProfileIsolation(t *testing.T) {
	base := t.TempDir()
	t.Setenv("LOCALAPPDATA", base)
	got, err := webProfile()
	if err != nil || got != filepath.Join(base, "Mejgorod", "WebView2") {
		t.Fatalf("profile %q: %v", got, err)
	}
	for _, bad := range []string{"", "data", "."} {
		t.Setenv("LOCALAPPDATA", bad)
		if _, err := webProfile(); err == nil {
			t.Fatal("accepted unsafe profile root", bad)
		}
	}
}

func TestRejectInvalidWindowInput(t *testing.T) {
	for _, line := range []string{"", "443 https://example.com", "65536 " + strings.Repeat("a", 32), "1 " + strings.Repeat("/", 32)} {
		if runWebView(strings.NewReader(line)) == nil {
			t.Fatal("accepted malformed UI endpoint")
		}
	}
}
