package env

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"leandroid/internal/ui"
)

// CmdLine builds the command line used to run a .bat file through cmd.exe.
// cmd.exe treats ';' and '=' as argument separators in batch files, and the
// SDK identifiers contain ';' ("system-images;android-34;..."), so every
// argument is quoted explicitly, and the whole line is wrapped for /s.
func CmdLine(program string, args []string) (string, error) {
	var b strings.Builder
	b.WriteString(`cmd.exe /d /s /c "`)
	for i, a := range append([]string{program}, args...) {
		if strings.ContainsAny(a, "\"%\r\n") {
			return "", fmt.Errorf("unsupported character in argument %q", a)
		}
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(`"` + a + `"`)
	}
	b.WriteString(`"`)
	return b.String(), nil
}

// Tool runs an Android SDK command-line tool (sdkmanager, avdmanager) with
// output streamed to the terminal and optional canned stdin (for licence and
// confirmation prompts).
func Tool(ctx context.Context, environ []string, stdin string, program string, args ...string) error {
	cmd, err := toolCommand(ctx, program, args)
	if err != nil {
		return err
	}
	cmd.Env = environ
	cmd.Stdout, cmd.Stderr = ui.Out, ui.Out
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s failed: %w", baseName(program), err)
	}
	return nil
}

func baseName(p string) string {
	i := strings.LastIndexAny(p, `/\`)
	return p[i+1:]
}

// Output runs a command and returns combined stdout+stderr.
func Output(ctx context.Context, environ []string, program string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, program, args...)
	hideWindow(cmd)
	cmd.Env = environ
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	err := cmd.Run()
	return buf.String(), err
}

// Stream runs a command with its output going to w.
func Stream(ctx context.Context, environ []string, w io.Writer, program string, args ...string) error {
	cmd := exec.CommandContext(ctx, program, args...)
	hideWindow(cmd)
	cmd.Env = environ
	cmd.Stdout, cmd.Stderr = w, w
	return cmd.Run()
}
