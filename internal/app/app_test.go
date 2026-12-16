package app

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCatalogIsValid(t *testing.T) {
	seen := map[string]bool{}
	for _, g := range Catalog {
		if !ValidPackage(g.Package) {
			t.Errorf("invalid package %q", g.Package)
		}
		if seen[g.Package] {
			t.Errorf("duplicate %q", g.Package)
		}
		seen[g.Package] = true
		if g.Name == "" || g.Genre == "" {
			t.Errorf("incomplete entry %+v", g)
		}
	}
}

func TestValidPackage(t *testing.T) {
	good := []string{"com.example.game", "com.miHoYo.GenshinImpact", "a.b", "com.x_y.z9"}
	bad := []string{"", "nodots", "com..x", "com.x; rm -rf /", "../x.y", "com.x y", "1com.x", "com.x'", "a.b\n", strings.Repeat("a.", 200)}
	for _, s := range good {
		if !ValidPackage(s) {
			t.Errorf("rejected %q", s)
		}
	}
	for _, s := range bad {
		if ValidPackage(s) {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestQueryEscape(t *testing.T) {
	cases := map[string]string{
		"minecraft":   "minecraft",
		" my game ":   "my%20game",
		"a'b;c&d":     "a%27b%3Bc%26d",
		"$(rm -rf /)": "%24%28rm%20-rf%20%2F%29",
		"café":        "caf%C3%A9",
	}
	for in, want := range cases {
		if got := QueryEscape(in); got != want {
			t.Errorf("QueryEscape(%q) = %q, want %q", in, got, want)
		}
	}
	for _, c := range QueryEscape("x';reboot;'\"`$\\|&<>\n") {
		if strings.ContainsRune("';\"`$\\|&<> \n", c) {
			t.Fatalf("unsafe char %q survived", c)
		}
	}
}

func TestParsePackageList(t *testing.T) {
	out := "package:com.mojang.minecraftpe\r\npackage:com.studio.zebra_run\r\npackage:bad name\r\njunk\r\n"
	got := ParsePackageList(out)
	if len(got) != 2 || got[0].Name != "Minecraft" || got[1].Name != "zebra_run" {
		t.Errorf("got %+v", got)
	}
}

func zipOf(t *testing.T, files map[string]string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "b.xapk")
	f, _ := os.Create(p)
	zw := zip.NewWriter(f)
	for n, d := range files {
		w, _ := zw.Create(n)
		w.Write([]byte(d))
	}
	zw.Close()
	f.Close()
	return p
}

func TestExtractBundle(t *testing.T) {
	src := zipOf(t, map[string]string{
		"com.x.game.apk":                        "base",
		"config.arm64_v8a.apk":                  "split",
		"standalones/universal.apk":             "skip me",
		"Android/obb/com.x.game/main.1.obb":     "obb",
		"Android/obb/com.x.game/../../evil.obb": "evil",
		"manifest.json":                         "{}",
	})
	b, err := ExtractBundle(src, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(b.APKs) != 2 {
		t.Errorf("apks = %v", b.APKs)
	}
	if len(b.OBBs) != 1 || b.OBBs[0].Remote != "/sdcard/Android/obb/com.x.game/main.1.obb" {
		t.Errorf("obbs = %+v", b.OBBs)
	}
	for _, a := range b.APKs {
		if !strings.HasPrefix(filepath.Base(a), "part") {
			t.Errorf("local name came from archive: %s", a)
		}
	}
}

func TestExtractBundleErrors(t *testing.T) {
	if _, err := ExtractBundle(zipOf(t, map[string]string{"readme.txt": "x"}), t.TempDir()); err == nil {
		t.Error("expected error when no apk inside")
	}
	bad := filepath.Join(t.TempDir(), "bad.xapk")
	os.WriteFile(bad, []byte("not a zip"), 0o644)
	if _, err := ExtractBundle(bad, t.TempDir()); err == nil {
		t.Error("expected error for non-zip")
	}
}

func TestIsBundle(t *testing.T) {
	for f, want := range map[string]bool{"a.xapk": true, "A.APKS": true, "b.apkm": true, "c.apk": false, "d.zip": false} {
		if IsBundle(f) != want {
			t.Errorf("IsBundle(%q) != %v", f, want)
		}
	}
}

func TestObbRemotePath(t *testing.T) {
	if _, ok := obbRemotePath("Android/obb/pkg/../x.obb"); ok {
		t.Error("accepted traversal")
	}
	if _, ok := obbRemotePath("random/main.obb"); ok {
		t.Error("accepted non-obb path")
	}
	if p, ok := obbRemotePath("x/Android/obb/p.q/m.obb"); !ok || p != "/sdcard/Android/obb/p.q/m.obb" {
		t.Errorf("got %q %v", p, ok)
	}
}

func TestInstallRejectsBeforeAnythingElse(t *testing.T) {
	a := &App{}
	if err := a.Launch(nil, "bad name"); err == nil {
		t.Error("Launch accepted invalid package")
	}
	if err := a.Uninstall(nil, "x"); err == nil {
		t.Error("Uninstall accepted invalid package")
	}
}
