// LeanDroid - lightweight Android gaming launcher for Windows.
//
// Double-click for the graphical app, or use the command line:
//
//	LeanDroid.exe                 graphical app (default)
//	LeanDroid.exe doctor          check this PC
//	LeanDroid.exe setup           one-time install
//	LeanDroid.exe run --preset gaming
//	LeanDroid.exe install game.apk
//	LeanDroid.exe inspect game.apk --json
package main

import "os"

// version is set at build time with -ldflags "-X main.version=1.2.3".
var version = "dev"

func main() { os.Exit(run(os.Args[1:])) }
