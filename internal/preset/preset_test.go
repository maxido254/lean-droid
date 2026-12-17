package preset

import "testing"

func TestAuto(t *testing.T) {
	cases := []struct {
		ramMB, threads int
		wantRAM, cores int
	}{
		{16384, 16, 5120, 6}, // 30% of 16 GB = 4915 -> 5120 (nearest 512), 40% of 16 = 6
		{32768, 32, 8192, 6}, // capped at 8 GB / 6 cores
		{8192, 8, 3072, 3},   // floor of 3 GB; 40% of 8 = 3 cores
		{16384, 12, 5120, 4}, // a 12-thread laptop: 4 cores, not 7
		{4096, 4, 2048, 2},   // small host: never more than half the RAM
		{65536, 4, 8192, 2},  // lots of RAM, few threads
		{16384, 2, 5120, 2},  // min 2 cores
	}
	for _, c := range cases {
		p := Auto(c.ramMB, c.threads)
		if p.RAMMB != c.wantRAM || p.Cores != c.cores {
			t.Errorf("Auto(%d,%d) = %d MB/%d cores, want %d/%d", c.ramMB, c.threads, p.RAMMB, p.Cores, c.wantRAM, c.cores)
		}
		if p.RAMMB%512 != 0 {
			t.Errorf("RAM %d not a multiple of 512", p.RAMMB)
		}
	}
}

func TestResolve(t *testing.T) {
	p, err := Resolve("Gaming", 16384, 16)
	if err != nil || p.RAMMB != 5120 || p.H != 1080 {
		t.Errorf("gaming = %+v %v", p, err)
	}
	if p, _ := Resolve("", 16384, 16); p.Name != "Auto" {
		t.Errorf("empty should be auto, got %s", p.Name)
	}
	if _, err := Resolve("ultra", 1, 1); err == nil {
		t.Error("expected error")
	}
}

func TestAVDSettings(t *testing.T) {
	s := Lean().AVDSettings()
	if s["hw.ramSize"] != "3072" || s["hw.gpu.mode"] != "host" || s["hw.lcd.width"] != "1280" {
		t.Errorf("settings = %v", s)
	}
}

func Lean() Preset { p, _ := Resolve("lean", 0, 0); return p }

func TestSmoothHasRAMOfGamingButSmallScreen(t *testing.T) {
	sm, err := Resolve("smooth", 16384, 8)
	if err != nil {
		t.Fatal(err)
	}
	g, _ := Resolve("gaming", 16384, 8)
	l, _ := Resolve("lean", 16384, 8)
	if sm.RAMMB < g.RAMMB || sm.W != l.W || sm.H != l.H {
		t.Errorf("smooth = %+v", sm)
	}
}
