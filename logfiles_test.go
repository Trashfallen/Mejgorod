package main

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLogPrivacy(t *testing.T) {
	for _, s := range []string{
		"Get \"https://example.test/sub/HIDDEN?x=y\": timeout",
		"ss://HIDDEN@host:443#tag", "hy2://abc@host:443?obfs-password=HIDDEN",
		`{"private-key":"HIDDEN"}`, "Authorization: Bearer HIDDEN",
		"Password = 'p, HIDDEN'", "obfs-password: HIDDEN",
		"PrivateKey=HIDDEN\nPreSharedKey = HIDDEN", "pubLic-key: HIDDEN",
		"https%3A%2F%2Fhost%2Fsub%2FHIDDEN", "Bearer HIDDEN", "token=HIDDEN", "secret: HIDDEN", "password=\"x HIDDEN\"",
		"-----BEGIN PRIVATE KEY-----\nHIDDEN\n-----END PRIVATE KEY-----",
		"ошибка: пароль = HIDDEN", "tuic://" + sampleUUID + ":HIDDEN@host:443",
		sampleUUID, sampleKey("h"),
	} {
		got := redactLog(s)
		if strings.Contains(got, "HIDDEN") || strings.Contains(got, sampleUUID) || strings.Contains(got, sampleKey("h")) {
			t.Errorf("unmasked: %q", got)
		}
	}
	if got := redactLog("dial tcp 192.0.2.1:443: i/o timeout"); !strings.Contains(got, "192.0.2.1:443") || logHint(got) == "" {
		t.Fatal(got)
	}
}

func TestLogRetention(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "mejgorod-20200101-123.log")
	other := filepath.Join(dir, "other.log")
	for _, file := range []string{old, other} {
		if err := os.WriteFile(file, []byte("old"), 0600); err != nil {
			t.Fatal(err)
		}
		stamp := time.Now().AddDate(0, 0, -10)
		if err := os.Chtimes(file, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	b := newLogBuf(10)
	defer b.closeFiles()
	if problem := b.configureFiles(dir, LogOptions{true, 2, 1}); problem != "" {
		t.Fatal(problem)
	}
	if fileExists(old) || !fileExists(other) {
		t.Fatal("age cleanup")
	}
	for i := 0; i < 80; i++ {
		b.Add("core", "info", strings.Repeat("a ", 10000)+" password=HIDDEN")
	}
	b.Add("app", "error", "connection refused")
	if b.fileProblem() != "" {
		t.Fatal(b.fileProblem())
	}
	b.configureFiles(dir, LogOptions{false, 2, 1})
	b.Add("app", "info", "OFF")
	entries, _ := os.ReadDir(dir)
	size := 0
	last := false
	for _, f := range entries {
		if !managedLog.MatchString(f.Name()) {
			continue
		}
		buf, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		size += len(buf)
		if bytes.Contains(buf, []byte("HIDDEN")) || bytes.Contains(buf, []byte("OFF")) {
			t.Fatal("unexpected data")
		}
		if bytes.Contains(buf, []byte("connection refused")) {
			last = true
		}
	}
	if size > 1<<20 || size < 512<<10 || !last {
		t.Fatalf("rotation %d %v", size, last)
	}
	lines, seq := b.After(0)
	if seq != 82 || len(lines) != 10 || lines[8].Hint == "" {
		t.Fatal("buffer")
	}
}

func TestLogAPI(t *testing.T) {
	dir := t.TempDir()
	a := &App{paths: Paths{Data: dir}, settings: loadSettings(filepath.Join(dir, "settings.json")), core: &Core{}, logs: newLogBuf(10)}
	defer a.logs.closeFiles()
	a.logs.Add("core", "warning", "lookup: no such host")
	a.logs.Add("app", "info", "https://example.test/sub/HIDDEN")
	for _, ext := range []string{"log", "txt", "zip", "bad"} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/logs/export?format="+ext, strings.NewReader(`{"seq":[1]}`))
		a.hLogExport(w, r)
		if ext == "bad" {
			if w.Code != 400 {
				t.Fatal(w.Code)
			}
			continue
		}
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		if ext != "zip" {
			if !strings.Contains(w.Body.String(), "DNS") || strings.Contains(w.Body.String(), "[app]") {
				t.Fatal(w.Body.String())
			}
			continue
		}
		z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
		if err != nil || len(z.File) != 2 {
			t.Fatal(err)
		}
		for _, f := range z.File {
			r, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			b, err := io.ReadAll(r)
			r.Close()
			s := string(b)
			if err != nil || strings.Contains(s, "HIDDEN") || strings.Contains(s, a.settings.Get().Secret) {
				t.Fatal(err, s)
			}
			if f.Name == "mejgorod.log" && !strings.Contains(s, "[app]") {
				t.Fatal(s)
			}
		}
	}
	for _, body := range []string{`{"enabled":true,"days":0,"maxMB":1}`, `{"enabled":false,"days":3,"maxMB":15}`} {
		w := httptest.NewRecorder()
		a.hLogOptions(w, httptest.NewRequest("PUT", "/api/logs/options", strings.NewReader(body)))
		if strings.Contains(body, ":0") && w.Code != 400 || strings.Contains(body, ":3") && w.Code != 200 {
			t.Fatal(w.Code)
		}
	}
	if got := loadSettings(a.settings.path).Get().Logs; got != (LogOptions{false, 3, 15}) {
		t.Fatal(got)
	}
}
