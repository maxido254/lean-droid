package gui

import (
	"io"
	"strings"
)

func nopBody(s string) io.ReadCloser { return io.NopCloser(strings.NewReader(s)) }
