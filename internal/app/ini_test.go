package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetIni(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.ini")
	original := "hw.ramSize=1024\r\nhw.gpu.enabled=no\r\n# comment\r\nother=1\r\n"
	if err := os.WriteFile(path, []byte(original), 0644); err != nil {
		t.Fatal(err)
	}
	err := SetIni(path, map[string]string{
		"hw.ramSize":  "3072",
		"hw.keyboard": "yes",
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	if strings.Contains(text, "hw.ramSize=1024") || !strings.Contains(text, "hw.ramSize=3072") {
		t.Fatal(text)
	}
	if !strings.Contains(text, "hw.gpu.enabled=no") || !strings.Contains(text, "# comment") || !strings.Contains(text, "other=1") {
		t.Fatal(text)
	}
	if !strings.Contains(text, "hw.keyboard=yes") {
		t.Fatal(text)
	}
	if err := SetIni(path, map[string]string{"hw.ramSize": "4096"}); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(path)
	if strings.Count(string(got), "hw.ramSize=") != 1 {
		t.Fatal(string(got))
	}
}
