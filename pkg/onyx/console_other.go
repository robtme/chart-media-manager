//go:build !windows

package onyx

import "os/exec"

// hideConsole is a no-op: only Windows opens a console window for a GUI app's child process.
func hideConsole(*exec.Cmd) {}
