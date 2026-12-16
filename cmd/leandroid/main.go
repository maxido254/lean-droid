package main

import (
	"os"

	"github.com/maxido254/lean-droid/internal/app"
)

func main() {
	os.Exit(app.Main(os.Args, os.Stdin, os.Stdout, os.Stderr))
}
