package app

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMenuExitAndDoctor(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("menu loop is exercised on non-Windows against the stubs")
	}
	var out, errOut bytes.Buffer
	if code := menu(strings.NewReader("0\n"), &out, &errOut); code != 0 {
		t.Fatal(code)
	}
	if !strings.Contains(out.String(), "=== LeanDroid ===") {
		t.Fatal(out.String())
	}
	out.Reset()
	errOut.Reset()
	if code := menu(strings.NewReader("1\n0\n"), &out, &errOut); code != 0 {
		t.Fatal(code)
	}
	if !strings.Contains(errOut.String(), "Windows") {
		t.Fatal(errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := menu(strings.NewReader("6\n\n9\ncom.example\n0\n"), &out, &errOut); code != 0 {
		t.Fatal(code)
	}
	if !strings.Contains(errOut.String(), "ApkPath") || !strings.Contains(errOut.String(), "Windows") {
		t.Fatal(errOut.String())
	}
}

func TestInstallValidation(t *testing.T) {
	var out bytes.Buffer
	if err := installAPK("", &out); err == nil || !strings.Contains(err.Error(), "ApkPath") {
		t.Fatal(err)
	}
	if err := installAPK(filepath.Join(t.TempDir(), "missing.apk"), &out); err == nil {
		t.Fatal("expected missing file")
	}
	bundle := filepath.Join(t.TempDir(), "game.xapk")
	if err := os.WriteFile(bundle, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	err := installAPK(bundle, &out)
	if err == nil || !strings.Contains(err.Error(), "xapk/apks/apkm") {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	apk := filepath.Join(t.TempDir(), "game.apk")
	if err := os.WriteFile(apk, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	err = installAPK(apk, &out)
	if err == nil || !strings.Contains(err.Error(), "Windows") {
		t.Fatal(err)
	}
}

func TestMainInspect(t *testing.T) {
	apk := writeTinyAPK(t)
	var out, errOut bytes.Buffer
	if code := Main([]string{"leandroid", "inspect", apk, "--json"}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatal(code, errOut.String())
	}
	var doc struct {
		Engine []string `json:"engine"`
		Dex    int      `json:"dex_files"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err, out.String())
	}
	if strings.Join(doc.Engine, ",") != "Unity" || doc.Dex != 1 {
		t.Fatalf("%+v", doc)
	}

	out.Reset()
	errOut.Reset()
	if code := Main([]string{"apkinspect"}, strings.NewReader(""), &out, &errOut); code != 1 {
		t.Fatal(code)
	}
	if !strings.Contains(out.String(), "APK") {
		t.Fatal(out.String())
	}

	bad := filepath.Join(t.TempDir(), "bad.apk")
	if err := os.WriteFile(bad, []byte("junk"), 0644); err != nil {
		t.Fatal(err)
	}
	if code := Main([]string{"leandroid", "inspect", bad}, strings.NewReader(""), &out, &errOut); code != 2 {
		t.Fatal(code, errOut.String())
	}

	if runtime.GOOS != "windows" {
		errOut.Reset()
		if code := Main([]string{"leandroid", "doctor"}, strings.NewReader(""), &out, &errOut); code != 1 {
			t.Fatal(code)
		}
		if code := Main([]string{"leandroid"}, strings.NewReader(""), &out, &errOut); code != 1 {
			t.Fatal(code)
		}
	}
	out.Reset()
	if code := Main([]string{"leandroid", "--help"}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatal(code)
	}
	if !strings.Contains(out.String(), "LeanDroid") {
		t.Fatal(out.String())
	}
}

func writeTinyAPK(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "g.apk")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	h := make([]byte, 64)
	copy(h[:4], []byte{0x7f, 'E', 'L', 'F'})
	binary.LittleEndian.PutUint16(h[18:20], 0xB7)
	fw, err := w.Create("lib/arm64-v8a/libunity.so")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(h); err != nil {
		t.Fatal(err)
	}
	dx, err := w.Create("classes.dex")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dx.Write([]byte("com/google/android/gms")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}
