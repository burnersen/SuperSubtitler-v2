// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os/exec"
	"syscall"
)

// openURL opens the web page in the standard browser.
func openURL(url string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

// showInFolder opens the file manager at path (a file is selected).
func showInFolder(path string) error {
	return exec.Command("explorer", "/select,", path).Start()
}

// hasDesktop: Windows always has one.
func hasDesktop() bool { return true }

// detach lets a started program run on after this one ends, with a
// console of its own (its messages and Ctrl+C).
func detach(cmd *exec.Cmd) {
	const createNewConsole = 0x00000010
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewConsole}
}
