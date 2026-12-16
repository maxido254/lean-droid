package app

import "testing"

func TestRoundHalfToEven(t *testing.T) {
	cases := []struct {
		in   float64
		want int
	}{
		{0.5, 0},
		{1.5, 2},
		{2.5, 2},
		{8.5, 8},
		{9.5, 10},
		{9.6, 10},
		{9.4, 9},
	}
	for _, c := range cases {
		if got := roundHalfToEven(c.in); got != c.want {
			t.Fatalf("round(%v)=%d want %d", c.in, got, c.want)
		}
	}
}

func TestAutoPreset(t *testing.T) {
	// 16 GB, 16 threads: 30% of RAM rounds to 5120 MB, cores cap at 8.
	p := AutoPreset(16384, 16)
	if p.RAM != 5120 || p.Cores != 8 || p.W != 1920 || p.H != 1080 || p.DPI != 320 || p.Name != "Auto" {
		t.Fatalf("%+v", p)
	}
	// Small PC clamps to the floor.
	p = AutoPreset(8000, 2)
	if p.RAM != 3072 || p.Cores != 2 {
		t.Fatalf("%+v", p)
	}
	// Huge PC clamps to the ceiling.
	p = AutoPreset(65536, 32)
	if p.RAM != 8192 || p.Cores != 8 {
		t.Fatalf("%+v", p)
	}
}

func TestNamedPresets(t *testing.T) {
	p, err := ResolvePreset("GAMING", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Gaming" || p.RAM != 5120 || p.Cores != 5 || p.W != 1920 || p.DPI != 320 {
		t.Fatalf("%+v", p)
	}
	p, err = ResolvePreset("lean", 0, 0)
	if err != nil || p.RAM != 3072 || p.Cores != 3 || p.W != 1280 || p.H != 720 || p.DPI != 240 {
		t.Fatalf("%+v %v", p, err)
	}
	p, err = ResolvePreset("Balanced", 0, 0)
	if err != nil || p.RAM != 4096 || p.Cores != 4 || p.W != 1600 || p.H != 900 || p.DPI != 280 {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := ResolvePreset("ultra", 0, 0); err == nil {
		t.Fatal("expected error")
	}
}
