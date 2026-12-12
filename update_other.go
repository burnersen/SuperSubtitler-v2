//go:build !windows

// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"errors"
	"fmt"
	"syscall"
	"time"
)

// waitForExit waits until the process pid has ended, at most timeout.
func waitForExit(pid int, timeout time.Duration) error {
	end := time.Now().Add(timeout)
	for {
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
			return nil
		}
		if time.Now().After(end) {
			return fmt.Errorf("the old version (process %d) still runs after %s", pid, timeout)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
