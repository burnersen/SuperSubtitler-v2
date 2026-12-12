// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

//go:build !windows

package proc

import (
	"os/exec"
	"syscall"
)

func childPrepare(cmd *exec.Cmd, _ bool) { childSysProc(cmd) }

func childStarted(cmd *exec.Cmd, idle bool) {
	if idle {
		_ = syscall.Setpriority(syscall.PRIO_PROCESS, cmd.Process.Pid, 19) // ignore: then it runs at normal priority
	}
}
