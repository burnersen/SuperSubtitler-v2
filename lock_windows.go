//go:build windows

// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"errors"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	lkKernel32       = syscall.NewLazyDLL("kernel32.dll")
	lkQueryImageName = lkKernel32.NewProc("QueryFullProcessImageNameW")
)

// processRuns reports whether a process with this ID runs and, if program
// is set, whether its exe has that file name.
func processRuns(pid int, program string) bool {
	const queryLimitedInformation = 0x1000
	const stillActive = 259
	h, err := syscall.OpenProcess(queryLimitedInformation, false, uint32(pid))
	if err != nil {
		// It runs, but belongs to another user: count it as running.
		return errors.Is(err, syscall.ERROR_ACCESS_DENIED)
	}
	defer syscall.CloseHandle(h) // ignore: closing a handle that was only read
	var code uint32
	if err := syscall.GetExitCodeProcess(h, &code); err != nil || code != stillActive {
		return false
	}
	if program == "" {
		return true
	}
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	if r, _, _ := lkQueryImageName.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size))); r == 0 {
		return true // the name cannot be read: trust the process ID
	}
	return strings.EqualFold(filepath.Base(syscall.UTF16ToString(buf[:size])), program)
}
