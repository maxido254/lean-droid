package ini

import (
	"os"
	"path/filepath"
	"testing"
)

func TestApplyUpdatesInPlaceAndAppends(t *testing.T) {
	in := "# comment\r\nhw.ramSize = 2048\r\nkeep.me=1\r\nhw.ramSize=1\r\n"
	got := Apply(in, map[string]string{"hw.ramSize": "4096", "hw.gpu.mode": "host"})
	want := "# comment\nhw.ramSize=4096\nkeep.me=1\nhw.gpu.mode=host\n"
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestApplyEmpty(t *testing.T) {
	if got := Apply("", map[string]string{"a": "1"}); got != "a=1\n" {
		t.Errorf("got %q", got)
	}
}

func TestApplyKeepsValuesContainingEquals(t *testing.T) {
	got := Apply("path=C:\\a=b\n", map[string]string{"x": "1"})
	if got != "path=C:\\a=b\nx=1\n" {
		t.Errorf("got %q", got)
	}
}

func TestGet(t *testing.T) {
	if v, ok := Get("a = 1\nb=2\n", "a"); !ok || v != "1" {
		t.Errorf("got %q %v", v, ok)
	}
	if _, ok := Get("a=1", "z"); ok {
		t.Error("unexpected hit")
	}
}

func TestUpdateFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.ini")
	os.WriteFile(p, []byte("a=1\n"), 0o644)
	if err := Update(p, map[string]string{"a": "2", "b": "3"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if string(b) != "a=2\nb=3\n" {
		t.Errorf("got %q", b)
	}
	entries, _ := os.ReadDir(filepath.Dir(p))
	if len(entries) != 1 {
		t.Errorf("temp file left behind: %v", entries)
	}
	if err := Update(filepath.Join(t.TempDir(), "missing.ini"), nil); err == nil {
		t.Error("expected error for missing file")
	}
}
