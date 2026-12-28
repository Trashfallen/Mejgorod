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

func TestCaptionColor(t *testing.T) {
	for rgb, want := range map[uint32]uint32{
		0x0d1015: 0x15100d, 0xe6eaf0: 0xf0eae6,
		0xf4f6f9: 0xf9f6f4, 0x18202b: 0x2b2018,
	} {
		if got := captionColor(rgb); got != want {
			t.Errorf("captionColor(%06x) = %06x, want %06x", rgb, got, want)
		}
	}
}

func TestRejectInvalidWindowInput(t *testing.T) {
	token := strings.Repeat("a", 32)
	for _, line := range []string{"", "443 https://example.com", "65536 " + token + " dark", "1 " + strings.Repeat("/", 32) + " light", "1 " + token + " invalid"} {
		if runWebView(strings.NewReader(line)) == nil {
			t.Fatal("accepted malformed UI endpoint")
		}
	}
}
