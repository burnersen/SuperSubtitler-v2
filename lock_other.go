//go:build !windows

// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// processRuns reports whether a process with this ID runs and, if program
// is set, whether its exe has that file name (Linux: /proc/<pid>/exe).
func processRuns(pid int, program string) bool {
	if err := syscall.Kill(pid, 0); err != nil && !errors.Is(err, syscall.EPERM) {
		return false
	}
	if program == "" {
		return true
	}
	exe, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	if err != nil {
		return true // no /proc or no right to look: trust the process ID
	}
	return filepath.Base(strings.TrimSuffix(exe, " (deleted)")) == program
}
