package main

import (
	"flag"
	"io"
	"reflect"
	"testing"
)

func TestParseInterspersed(t *testing.T) {
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	asJSON := fs.Bool("json", false, "")
	pkg := fs.String("package", "", "")
	pos, err := parseInterspersed(fs, []string{"a.apk", "--json", "b.apk", "--package", "com.x.y", "c.apk"})
	if err != nil {
		t.Fatal(err)
	}
	if !*asJSON || *pkg != "com.x.y" || !reflect.DeepEqual(pos, []string{"a.apk", "b.apk", "c.apk"}) {
		t.Errorf("json=%v pkg=%q pos=%v", *asJSON, *pkg, pos)
	}
	fs2 := flag.NewFlagSet("t", flag.ContinueOnError)
	fs2.SetOutput(io.Discard)
	if _, err := parseInterspersed(fs2, []string{"--nope"}); err == nil {
		t.Error("unknown flag accepted")
	}
}

func TestTranslateLegacy(t *testing.T) {
	cases := []struct{ in, want []string }{
		{[]string{"-Action", "Doctor"}, []string{"doctor"}},
		{[]string{"-Action", "Run", "-Preset", "Gaming"}, []string{"run", "--preset", "Gaming"}},
		{[]string{"-action", "install", "-ApkPath", `C:\g\x.apk`}, []string{"install", `C:\g\x.apk`}},
		{[]string{"-Action", "Inspect", "-Package", "com.a.b"}, []string{"inspect", "--package", "com.a.b"}},
		{[]string{"-Action", "Menu"}, []string{"menu"}},
		{[]string{"run", "--preset", "lean"}, []string{"run", "--preset", "lean"}},
	}
	for _, c := range cases {
		if got := translateLegacy(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("translateLegacy(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}
