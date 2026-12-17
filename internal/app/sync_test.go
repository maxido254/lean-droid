package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"

	"leandroid/internal/env"
)

func TestParseRemote(t *testing.T) {
	out := "1234 1700000000 ./a.jpg\r\n55 1700000001 ./sub dir/my file.txt\n9 1700000002 ./.thumbnails/x\nnot a line\n7 notanumber ./bad\n"
	got := parseRemote(out)
	want := map[string]fileInfo{
		"a.jpg":               {1234, 1700000000},
		"sub dir/my file.txt": {55, 1700000001},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseRemote = %v, want %v", got, want)
	}
}

func TestPlanSync(t *testing.T) {
	local := map[string]fileInfo{
		"only-local": {1, 10}, "same": {5, 10}, "newer-local": {8, 30}, "older-local": {8, 10},
	}
	remote := map[string]fileInfo{
		"only-remote": {1, 10}, "same": {5, 99}, "newer-local": {9, 20}, "older-local": {9, 20},
	}
	p := planSync(local, remote)
	if !reflect.DeepEqual(p.pull, []string{"older-local", "only-remote"}) {
		t.Errorf("pull = %v", p.pull)
	}
	if !reflect.DeepEqual(p.push, []string{"newer-local", "only-local"}) {
		t.Errorf("push = %v", p.push)
	}
}

func TestShellQuote(t *testing.T) {
	if got := shellQuote("it's here"); got != `'it'\''s here'` {
		t.Errorf("shellQuote = %s", got)
	}
}

// fakeAdb behaves like adb talking to a phone whose /sdcard is a temp folder.
const fakeAdb = `#!/bin/bash
map() { echo "${1//\/sdcard/$FAKE_SDCARD}"; }
case "$1" in
  shell) shift; bash -c "$(map "$*")" ;;
  pull)  shift; [ "$1" = "-a" ] && shift; cp -p "$(map "$1")" "$2" ;;
  push)  shift; cp -p "$1" "$(map "$2")" ;;
  *) echo "unsupported: $*" >&2; exit 1 ;;
esac
`

func write(t *testing.T, p, content string, mtime int64) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	mt := time.Unix(mtime, 0)
	os.Chtimes(p, mt, mt)
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("missing %s: %v", p, err)
	}
	return string(b)
}

func TestSyncBothWaysAndIsIdempotent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a bash stand-in for adb")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not available")
	}
	tmp := t.TempDir()
	script := filepath.Join(tmp, "adb")
	if err := os.WriteFile(script, []byte(fakeAdb), 0o755); err != nil {
		t.Fatal(err)
	}
	phone, desktop := filepath.Join(tmp, "phone"), filepath.Join(tmp, "desktop")
	adb := env.Adb{Path: script, Env: append(os.Environ(), "FAKE_SDCARD="+phone)}
	ctx := context.Background()

	write(t, filepath.Join(phone, "Pictures", "cat.jpg"), "cat", 1700000000)
	write(t, filepath.Join(phone, "Download", "my doc's file.txt"), "doc", 1700000000)
	write(t, filepath.Join(phone, "Pictures", ".thumbnails", "t.jpg"), "hidden", 1700000000)
	write(t, filepath.Join(desktop, "Pictures", "from-pc.png"), "png", 1700000000)

	res, err := syncWith(ctx, adb, desktop)
	if err != nil {
		t.Fatal(err)
	}
	if res.Pulled != 2 || res.Pushed != 1 {
		t.Errorf("first sync = %+v, want 2 pulled, 1 pushed", res)
	}
	if read(t, filepath.Join(desktop, "Pictures", "cat.jpg")) != "cat" ||
		read(t, filepath.Join(desktop, "Download", "my doc's file.txt")) != "doc" ||
		read(t, filepath.Join(phone, "Pictures", "from-pc.png")) != "png" {
		t.Error("files did not arrive on both sides")
	}
	if _, err := os.Stat(filepath.Join(desktop, "Pictures", ".thumbnails")); err == nil {
		t.Error("hidden Android files were synced")
	}
	if left, _ := filepath.Glob(filepath.Join(phone, "Pictures", ".*"+partSuffix)); len(left) != 0 {
		t.Errorf("temporary files left on phone: %v", left)
	}

	res, err = syncWith(ctx, adb, desktop)
	if err != nil || res.Pulled != 0 || res.Pushed != 0 {
		t.Errorf("second sync = %+v %v, want nothing to do", res, err)
	}

	// A bigger, newer copy on the phone replaces the Desktop copy.
	write(t, filepath.Join(phone, "Pictures", "cat.jpg"), "a much bigger cat", 1700000500)
	res, _ = syncWith(ctx, adb, desktop)
	if res.Pulled != 1 || read(t, filepath.Join(desktop, "Pictures", "cat.jpg")) != "a much bigger cat" {
		t.Errorf("update not pulled: %+v", res)
	}

	// Deleting on one side never deletes on the other.
	os.Remove(filepath.Join(desktop, "Pictures", "from-pc.png"))
	res, _ = syncWith(ctx, adb, desktop)
	if res.Pulled != 1 { // it is copied back, not deleted from the phone
		t.Errorf("after delete = %+v", res)
	}
	read(t, filepath.Join(phone, "Pictures", "from-pc.png"))
}
