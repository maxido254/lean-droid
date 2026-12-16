package app

import "strings"

// BatchCommandLine is the raw Windows command line that runs a .bat file.
// CreateProcess cannot start a batch file, and cmd.exe does not use
// CommandLineToArgvW quoting, so the line is built for `cmd /s /c`.
// /s strips the first and last quote of the command string.
func BatchCommandLine(cmdExe, bat string, args []string) string {
	var inner strings.Builder
	inner.WriteString(quoteAlways(bat))
	for _, a := range args {
		inner.WriteByte(' ')
		inner.WriteString(cmdQuote(a))
	}
	return cmdQuote(cmdExe) + ` /s /c "` + inner.String() + `"`
}

func quoteAlways(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

func cmdQuote(s string) string {
	if s == "" || strings.ContainsAny(s, " \t\"&|<>^;,=()") {
		return quoteAlways(s)
	}
	return s
}
