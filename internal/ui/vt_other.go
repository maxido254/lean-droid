//go:build !windows

package ui

import "os"

func enableVT() bool { return os.Getenv("TERM") != "" && os.Getenv("TERM") != "dumb" }
