//go:build !windows

package app

import (
	"fmt"
	"io"
)

func launchGUI() int {
	fmt.Fprintln(io.Discard, "gui is windows only")
	return 1
}
