package env

import "testing"

func TestCmdLineQuotesSemicolons(t *testing.T) {
	got, err := CmdLine(`C:\Users\A B\sdk\bin\sdkmanager.bat`, []string{"emulator", "system-images;android-34;google_apis_playstore;x86_64"})
	if err != nil {
		t.Fatal(err)
	}
	want := `cmd.exe /d /s /c ""C:\Users\A B\sdk\bin\sdkmanager.bat" "emulator" "system-images;android-34;google_apis_playstore;x86_64""`
	if got != want {
		t.Errorf("\ngot  %s\nwant %s", got, want)
	}
}

func TestCmdLineRejectsInjection(t *testing.T) {
	for _, bad := range []string{`a" & calc & "`, "%PATH%", "x\ny"} {
		if _, err := CmdLine("p.bat", []string{bad}); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
