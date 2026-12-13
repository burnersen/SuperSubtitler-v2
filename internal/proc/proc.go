// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package proc

// Package proc runs other programs (FFmpeg, the speech engine). It is the
// building block "child process" of dev-starterkit (kit 03-error-handling.md F18, 08-security.md
// S7). Files: child.go, child_windows.go, child_other.go, child_test.go.
//
// runChild starts another program and keeps it in hand:
//
//   - an argument list, never a shell (S7);
//   - Windows: no console window pops up, and the child is in a job object,
//     so it ends with this program, even after a crash;
//   - with Idle the child runs at the lowest priority, so the PC stays usable;
//   - a watchdog stops a child that gives no sign of life for Silence, so
//     a batch goes on instead of hanging. A sign of life is output, or
//     processor time used (a child at the lowest priority next to a busy
//     program works slowly and quietly, it does not hang); without output
//     it is stopped after 3 x Silence whatever it does;
//   - on a cancel or the watchdog it stops cleanly first (Stop, for FFmpeg
//     a "q" on stdin), and only after Grace for good;
//   - an exit code from 0xC0000000 up is Windows ending or refusing the
//     program, not an error in the input (ExplainExitCode).
//
// Adapted from NVENCForge (watchdog, idle priority, graceful "q") and
// CryptBridge (job object).

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

// ErrSilent: the watchdog stopped a child that gave no sign of life.
var ErrSilent = errors.New("the program gave no sign of life")

type Options struct {
	Stdout, Stderr io.Writer     // where the output goes (nil: discarded); both count as a sign of life
	Stdin          io.Reader     // what the child reads (nil: nothing); not together with Stop
	Silence        time.Duration // watchdog: stop after this long without output; 0 = no watchdog
	Grace          time.Duration // after Stop, wait this long before the hard end; 0 = 10 seconds
	Stop           func(stdin io.Writer) error
	Idle           bool // lowest priority
	Dir            string
	Env            []string // nil: the environment of this program
}

// FFmpegStop is the clean stop for FFmpeg: it finishes the file it writes.
func FFmpegStop(stdin io.Writer) error {
	_, err := io.WriteString(stdin, "q")
	return err
}

// runChild runs program with args until it ends, ctx is cancelled or the
// watchdog fires. The error names the program; errors.Is works with
// context.Canceled, context.DeadlineExceeded and ErrSilent.
func Run(ctx context.Context, opt Options, program string, args ...string) error {
	name := filepath.Base(program)
	cmd := exec.Command(program, args...)
	cmd.Dir, cmd.Env = opt.Dir, opt.Env
	// After the end, wait at most this long for the output pipes: a grandchild
	// that keeps them open must not hold up the batch.
	cmd.WaitDelay = 5 * time.Second
	act := &childActivity{last: time.Now(), checked: time.Now()}
	cmd.Stdout = act.writer(opt.Stdout)
	cmd.Stderr = act.writer(opt.Stderr)
	var stdin io.WriteCloser
	if opt.Stop == nil {
		cmd.Stdin = opt.Stdin
	} else {
		var err error
		if stdin, err = cmd.StdinPipe(); err != nil {
			return fmt.Errorf("start %s: %w", name, err)
		}
	}
	childPrepare(cmd, opt.Idle)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", name, err)
	}
	childStarted(cmd, opt.Idle)

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	tick := time.Second
	if opt.Silence > 0 && opt.Silence/4 < tick {
		tick = max(opt.Silence/4, 10*time.Millisecond)
	}
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	pid := cmd.Process.Pid
	cpuMark, _ := childCPU(pid)
	enough := min(time.Second, opt.Silence/20) // processor time in a Silence that counts as working
	for {
		select {
		case err := <-done:
			return childResult(name, err)
		case <-ctx.Done():
			return childStop(cmd, stdin, opt, done, fmt.Errorf("%s stopped: %w", name, ctx.Err()))
		case <-ticker.C:
			if opt.Silence <= 0 || act.quietFor() <= opt.Silence {
				continue
			}
			if cpu, ok := childCPU(pid); ok && cpu-cpuMark >= enough && act.silentFor() <= 3*opt.Silence {
				cpuMark = cpu
				act.working() // quiet, but it works: watched again for the next Silence
				continue
			}
			cpu, ok := childCPU(pid)
			why := "no output and no processor time"
			if ok && cpu-cpuMark >= enough {
				why = fmt.Sprintf("no output for %s although it used the processor (a loop?)", act.silentFor().Round(time.Second))
			} else if !ok {
				why = "no output (processor time unknown here)"
			}
			return childStop(cmd, stdin, opt, done, fmt.Errorf("%s stopped after %s: %s: %w", name, opt.Silence, why, ErrSilent))
		}
	}
}

// childStop asks the child to stop, waits Grace, then ends it for good.
func childStop(cmd *exec.Cmd, stdin io.WriteCloser, opt Options, done <-chan error, reason error) error {
	grace := opt.Grace
	if grace <= 0 {
		grace = 10 * time.Second
	}
	if opt.Stop != nil && stdin != nil {
		_ = opt.Stop(stdin) // ignore: if the child does not read any more, the hard end follows
		_ = stdin.Close()   // ignore: same
	} else {
		grace = 0
	}
	select {
	case <-done:
		return reason
	case <-time.After(grace):
	}
	_ = cmd.Process.Kill() // ignore: it may have ended a moment ago
	<-done
	return reason
}

func childResult(name string, err error) error {
	if err == nil {
		return nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if why := ExplainExitCode(exit.ExitCode()); why != "" {
			return fmt.Errorf("%s: %s: %w", name, why, err)
		}
		return fmt.Errorf("%s ended with exit code %d: %w", name, exit.ExitCode(), err)
	}
	return fmt.Errorf("%s: %w", name, err)
}

// ExplainExitCode explains the codes Windows gives a process it ended or
// refused (NTSTATUS, from 0xC0000000 up). For any other code it returns "":
// that is the program's own answer. A re-download never helps with these:
// the same file fails the same way.
func ExplainExitCode(code int) string {
	status := uint32(code)
	if status < 0xC0000000 {
		return ""
	}
	why := map[uint32]string{
		0xC0000005: "it crashed (access violation)",
		0xC00000FD: "it crashed (stack overflow)",
		0xC0000135: "a DLL it needs is missing",
		0xC0000139: "a function it needs is missing in a Windows DLL; often this Windows is too old for the program",
		0xC000013A: "it was ended with Ctrl+C or by closing its window",
		0xC0000142: "a DLL could not start (often: no desktop or not enough memory)",
		0xC0000409: "it stopped itself after a serious error",
	}[status]
	if why == "" {
		why = "Windows ended it"
	}
	return fmt.Sprintf("Windows did not let it run: %s (status 0x%08X)", why, status)
}

// childActivity records when the child last wrote something, and when
// the watchdog last saw it work without output.
type childActivity struct {
	mu      sync.Mutex
	last    time.Time // output
	checked time.Time // output or processor time
}

func (a *childActivity) writer(w io.Writer) io.Writer {
	if w == nil {
		w = io.Discard
	}
	return childActivityWriter{a, w}
}

func (a *childActivity) silentFor() time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	return time.Since(a.last)
}

// quietFor is the time since the last sign of life.
func (a *childActivity) quietFor() time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	return time.Since(a.checked)
}

func (a *childActivity) working() {
	a.mu.Lock()
	a.checked = time.Now()
	a.mu.Unlock()
}

type childActivityWriter struct {
	a *childActivity
	w io.Writer
}

func (c childActivityWriter) Write(p []byte) (int, error) {
	c.a.mu.Lock()
	c.a.last = time.Now()
	c.a.checked = c.a.last
	c.a.mu.Unlock()
	return c.w.Write(p)
}
