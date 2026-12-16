//go:build !windows

package app

import "io"

func doctor(io.Writer) error                      { return errWindows }
func setup(io.Writer) error                       { return errWindows }
func runEmulator(string, io.Writer) error         { return errWindows }
func installWithAdb(string, io.Writer) error      { return errWindows }
func stopEmulator() error                         { return errWindows }
func wipeOS() error                               { return errWindows }
func pullPackage(string) ([]string, error)        { return nil, errWindows }
func maybePause(func() (string, bool), io.Writer) {}
