package app

import "testing"

func TestBatchCommandLine(t *testing.T) {
	got := BatchCommandLine(
		`C:\Windows\System32\cmd.exe`,
		`C:\Program Files\sdkmanager.bat`,
		[]string{"emulator", "system-images;android-34;google_apis_playstore;x86_64"},
	)
	want := `C:\Windows\System32\cmd.exe /s /c ""C:\Program Files\sdkmanager.bat" emulator "system-images;android-34;google_apis_playstore;x86_64""`
	if got != want {
		t.Fatalf("got %s", got)
	}
	plain := BatchCommandLine(`C:\Windows\System32\cmd.exe`, `C:\sdk\sdkmanager.bat`, []string{"--licenses"})
	want = `C:\Windows\System32\cmd.exe /s /c ""C:\sdk\sdkmanager.bat" --licenses"`
	if plain != want {
		t.Fatalf("got %s", plain)
	}
}
