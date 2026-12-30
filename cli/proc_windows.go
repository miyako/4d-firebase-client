//go:build windows

package main

import "os/exec"

func prepareCommand(command *exec.Cmd) {}

func terminateProcess(command *exec.Cmd) {
	if command.Process != nil {
		_ = command.Process.Kill()
	}
}
