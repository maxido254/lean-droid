package app

import "testing"

func TestParse(t *testing.T) {
	opt, err := Parse([]string{"LeanDroid.exe"})
	if err != nil || opt.Action != "menu" {
		t.Fatalf("%+v %v", opt, err)
	}

	opt, err = Parse([]string{"LeanDroid.exe", "-Action", "Run", "-Preset", "Gaming"})
	if err != nil || opt.Action != "run" || opt.Preset != "gaming" {
		t.Fatalf("%+v %v", opt, err)
	}

	opt, err = Parse([]string{"LeanDroid.exe", "run", "--preset=lean"})
	if err != nil || opt.Action != "run" || opt.Preset != "lean" {
		t.Fatalf("%+v %v", opt, err)
	}

	opt, err = Parse([]string{"LeanDroid.exe", "install", `C:\games\a.apk`})
	if err != nil || opt.Action != "install" || opt.ApkPath != `C:\games\a.apk` {
		t.Fatalf("%+v %v", opt, err)
	}

	opt, err = Parse([]string{"LeanDroid.exe", `C:\games\a.apk`})
	if err != nil || opt.Action != "install" || opt.ApkPath != `C:\games\a.apk` {
		t.Fatalf("drop %+v %v", opt, err)
	}

	opt, err = Parse([]string{"LeanDroid.exe", "-Action", "Inspect", "-Package", "com.studio.game"})
	if err != nil || opt.Action != "inspect" || opt.Package != "com.studio.game" {
		t.Fatalf("%+v %v", opt, err)
	}

	opt, err = Parse([]string{"apkinspect.exe", "base.apk", "split.apk", "--json"})
	if err != nil || opt.Action != "inspect" || !opt.JSON || len(opt.Files) != 2 {
		t.Fatalf("%+v %v", opt, err)
	}

	opt, err = Parse([]string{"LeanDroid.exe", "inspect", "game.apk", "--json"})
	if err != nil || opt.Action != "inspect" || !opt.JSON || len(opt.Files) != 1 || opt.Files[0] != "game.apk" {
		t.Fatalf("%+v %v", opt, err)
	}

	if _, err := Parse([]string{"LeanDroid.exe", "-Preset", "nope"}); err == nil {
		t.Fatal("expected bad preset")
	}
	if _, err := Parse([]string{"LeanDroid.exe", "--nope"}); err == nil {
		t.Fatal("expected bad flag")
	}
	opt, err = Parse([]string{"LeanDroid.exe", "--help"})
	if err != nil || opt.Action != "help" {
		t.Fatal(opt, err)
	}
	opt, err = Parse([]string{"LeanDroid.exe", "--version"})
	if err != nil || opt.Action != "version" {
		t.Fatal(opt, err)
	}
}
