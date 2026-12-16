// Package ui prints coloured status lines and download progress.
package ui

import (
	"fmt"
	"io"
	"os"
	"strings"
)

var (
	// Out receives all normal output. Tests may replace it.
	Out io.Writer = os.Stdout
	// Color is set at startup when the terminal understands ANSI escapes.
	Color bool
	// Interactive is true when stdout is a terminal (enables \r progress).
	Interactive bool
)

// Init detects terminal capabilities. Call once from main.
func Init() {
	if fi, err := os.Stdout.Stat(); err == nil && fi.Mode()&os.ModeCharDevice != 0 {
		Interactive = true
		Color = enableVT() && os.Getenv("NO_COLOR") == ""
	}
}

func paint(code, s string) string {
	if !Color {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func Headerf(format string, a ...any) { fmt.Fprintln(Out, paint("1;36", fmt.Sprintf(format, a...))) }
func Okf(format string, a ...any) {
	fmt.Fprintln(Out, paint("32", "  OK   ")+fmt.Sprintf(format, a...))
}
func Warnf(format string, a ...any) {
	fmt.Fprintln(Out, paint("33", "  WARN ")+fmt.Sprintf(format, a...))
}
func Failf(format string, a ...any) {
	fmt.Fprintln(Out, paint("31", "  FAIL ")+fmt.Sprintf(format, a...))
}
func Infof(format string, a ...any) { fmt.Fprintln(Out, fmt.Sprintf(format, a...)) }
func Stepf(format string, a ...any) { fmt.Fprintln(Out, paint("1", "==> ")+fmt.Sprintf(format, a...)) }

// Errorf prints a fatal error to stderr.
func Errorf(format string, a ...any) {
	msg := paint("31", "Error: ") + fmt.Sprintf(format, a...)
	fmt.Fprintln(os.Stderr, msg)
}

// Progress is an io.Writer that reports download progress.
type Progress struct {
	Label string
	Total int64 // may be <= 0 when unknown
	done  int64
	last  int
}

func (p *Progress) Write(b []byte) (int, error) {
	p.done += int64(len(b))
	pct := -1
	if p.Total > 0 {
		pct = int(p.done * 100 / p.Total)
	}
	step := pct / 5 * 5
	if p.Total <= 0 {
		step = int(p.done >> 25) // every 32 MiB when size is unknown
	}
	if step != p.last {
		p.last = step
		p.print(pct)
	}
	return len(b), nil
}

func (p *Progress) print(pct int) {
	mb := float64(p.done) / (1 << 20)
	var line string
	if pct >= 0 {
		line = fmt.Sprintf("  %s  %3d%%  %.0f MB", p.Label, pct, mb)
	} else {
		line = fmt.Sprintf("  %s  %.0f MB", p.Label, mb)
	}
	if Interactive {
		fmt.Fprint(Out, "\r"+line+strings.Repeat(" ", 4))
	} else {
		fmt.Fprintln(Out, line)
	}
}

// Finish ends the progress line.
func (p *Progress) Finish() {
	p.print(100)
	if Interactive {
		fmt.Fprintln(Out)
	}
}
