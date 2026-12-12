// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestSecondRunGetsErrLocked(t *testing.T) {
	path := filepath.Join(t.TempDir(), "film.mkv.lock")
	release, err := takeLock(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := takeLock(path); !errors.Is(err, errLocked) {
		t.Fatalf("second take: want errLocked, got %v", err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("release must remove the lock: %v", err)
	}
}

func TestReleaseLeavesALockThatIsNotOursAnyMore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	release, err := takeLock(path)
	if err != nil {
		t.Fatal(err)
	}
	other := writeLock(t, path, lockInfo{PID: 1, Program: "other.exe", Computer: "other-pc"})
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if now, _ := os.ReadFile(path); string(now) != string(other) { // ignore: compared right here
		t.Fatal("release removed the lock of another run")
	}
}

func TestLockOfAnEndedProcessIsTakenOver(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	me := currentLockInfo()
	writeLock(t, path, lockInfo{PID: endedPID(t), Program: me.Program, Computer: me.Computer})
	release, err := takeLock(path)
	if err != nil {
		t.Fatalf("a lock of an ended process must be taken over: %v", err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
}

func TestReusedProcessIDWithAnotherProgramCountsAsEnded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	me := currentLockInfo()
	writeLock(t, path, lockInfo{PID: os.Getpid(), Program: "some-other-program.exe", Computer: me.Computer})
	if _, err := takeLock(path); err != nil {
		t.Fatalf("a running process with another name is not the owner: %v", err)
	}
}

func TestLockOfAnotherComputerIsNeverTakenOver(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	me := currentLockInfo()
	writeLock(t, path, lockInfo{PID: endedPID(t), Program: me.Program, Computer: me.Computer + "-elsewhere"})
	if _, err := takeLock(path); !errors.Is(err, errLocked) {
		t.Fatalf("want errLocked, got %v", err)
	}
}

func TestUnreadableLockIsTakenOverOnlyWhenOld(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	if err := os.WriteFile(path, []byte("{half writ"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := takeLock(path); !errors.Is(err, errLocked) {
		t.Fatalf("a fresh unreadable lock may be written right now: want errLocked, got %v", err)
	}
	old := time.Now().Add(-2 * lockUnreadableAge)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := takeLock(path); err != nil {
		t.Fatalf("an old unreadable lock is left over from a crash: %v", err)
	}
}

func TestProcessRunsKnowsItself(t *testing.T) {
	me := currentLockInfo()
	if !processRuns(me.PID, me.Program) || !processRuns(me.PID, "") {
		t.Fatal("this process must count as running")
	}
	if processRuns(endedPID(t), "") {
		t.Fatal("an ended process must not count as running")
	}
}

func writeLock(t *testing.T, path string, info lockInfo) []byte {
	t.Helper()
	data, err := json.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return data
}

// endedPID starts this test program once, doing nothing, and returns the ID
// of the process that has ended.
func endedPID(t *testing.T) int {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	return cmd.ProcessState.Pid()
}
