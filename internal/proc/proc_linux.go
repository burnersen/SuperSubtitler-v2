// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package proc

import (
	"os/exec"
	"syscall"
)

// childSysProc: the child ends with this program, even when it is killed
// (Linux's counterpart of the job object on Windows).
func childSysProc(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
}
