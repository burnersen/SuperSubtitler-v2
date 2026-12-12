// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// Building block "lock file" (kit 03-error-handling.md, F17). Files:
// lock.go, lock_windows.go, lock_other.go, lock_test.go.
//
// Several runs at the same time (two terminals, two PCs on one shared drive)
// split the work: whoever takes the lock of an item works on it, the others
// skip it. A lock whose process is gone is taken over. "Gone" means that the
// process ID and the program name no longer match a running process,
// because Windows reuses process IDs. A lock of another computer is never
// taken over: from here nobody can see whether it still runs.
//
// Adapted from NVENCForge (isLockOwnerAlive).

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// errLocked: another run works on this item right now.
var errLocked = errors.New("another run works on it")

// lockInfo is the content of a lock file.
type lockInfo struct {
	PID      int       `json:"pid"`
	Program  string    `json:"program"`  // file name of the exe, e.g. Name.exe
	Computer string    `json:"computer"` // host name
	Started  time.Time `json:"started"`
}

// lockUnreadableAge: a lock file that cannot be read is taken as being
// written right now, unless it is older than this (a crash while writing).
const lockUnreadableAge = time.Minute

// takeLock creates the lock file path for this process. When another run
// holds it, the error is errLocked. The returned function removes the lock
// again, but only while it is still this process's lock.
func takeLock(path string) (release func() error, err error) {
	me := currentLockInfo()
	data, err := json.Marshal(me)
	if err != nil {
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		err = createLockFile(path, data)
		if err == nil {
			return func() error { return releaseLock(path, data) }, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, fmt.Errorf("lock %s: %w", path, err)
		}
		old, readErr := os.ReadFile(path)
		if errors.Is(readErr, fs.ErrNotExist) {
			continue // released in the meantime: try again
		}
		if !lockCanBeTakenOver(path, old, me.Computer) {
			return nil, fmt.Errorf("%s: %w", path, errLocked)
		}
		// Remove the old lock only if it is still the one judged above, so
		// a fresh lock of a third run is never removed.
		if now, _ := os.ReadFile(path); bytes.Equal(now, old) { // ignore: a read error means it changed or is gone
			if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, fmt.Errorf("take over the lock %s: %w", path, err)
			}
		}
	}
	return nil, fmt.Errorf("%s: %w", path, errLocked)
}

// lockCanBeTakenOver judges an existing lock file.
func lockCanBeTakenOver(path string, content []byte, computer string) bool {
	var info lockInfo
	if err := json.Unmarshal(content, &info); err != nil || info.PID <= 0 {
		st, statErr := os.Stat(path)
		return statErr == nil && time.Since(st.ModTime()) > lockUnreadableAge
	}
	if info.Computer != "" && !strings.EqualFold(info.Computer, computer) {
		return false
	}
	return !processRuns(info.PID, info.Program)
}

func createLockFile(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()       // ignore: the write error is the one that counts
		_ = os.Remove(path) // ignore: cleanup after an error
		return err
	}
	return f.Close()
}

func releaseLock(path string, mine []byte) error {
	now, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("release the lock %s: %w", path, err)
	}
	if !bytes.Equal(now, mine) {
		return nil // taken over by another run meanwhile: not ours any more
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("release the lock %s: %w", path, err)
	}
	return nil
}

func currentLockInfo() lockInfo {
	host, _ := os.Hostname() // ignore: without a name the lock counts as this computer's
	program := ""
	if exe, err := os.Executable(); err == nil {
		program = filepath.Base(exe)
	}
	return lockInfo{PID: os.Getpid(), Program: program, Computer: host, Started: time.Now().UTC()}
}
