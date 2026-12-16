package env

import (
	"archive/zip"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, _ := os.Create(path)
	zw := zip.NewWriter(f)
	for n, d := range files {
		w, _ := zw.Create(n)
		w.Write([]byte(d))
	}
	zw.Close()
	f.Close()
}

func TestUnzip(t *testing.T) {
	dir := t.TempDir()
	z := filepath.Join(dir, "a.zip")
	writeZip(t, z, map[string]string{"top/bin/tool": "x", "top/readme.txt": "hi"})
	out := filepath.Join(dir, "out")
	if err := Unzip(z, out); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "top", "bin", "tool"))
	if err != nil || string(b) != "x" {
		t.Errorf("extract failed: %v %q", err, b)
	}
}

func TestUnzipRejectsZipSlip(t *testing.T) {
	dir := t.TempDir()
	z := filepath.Join(dir, "evil.zip")
	writeZip(t, z, map[string]string{"../escaped.txt": "pwn"})
	if err := Unzip(z, filepath.Join(dir, "out")); err == nil {
		t.Fatal("expected error for path traversal")
	}
	if Exists(filepath.Join(dir, "escaped.txt")) {
		t.Fatal("file escaped extraction dir")
	}
}

func TestDownload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(strings.Repeat("z", 5000)))
	}))
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "sub", "f.bin")
	if err := Download(context.Background(), srv.URL+"/ok", dest, "test"); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(dest); err != nil || fi.Size() != 5000 {
		t.Errorf("bad download: %v %v", fi, err)
	}
	if Exists(dest + ".part") {
		t.Error(".part file left behind")
	}
	bad := filepath.Join(t.TempDir(), "m.bin")
	if err := Download(context.Background(), srv.URL+"/missing", bad, "test"); err == nil {
		t.Error("expected 404 error")
	}
	if Exists(bad) || Exists(bad+".part") {
		t.Error("failed download must leave nothing behind")
	}
}
