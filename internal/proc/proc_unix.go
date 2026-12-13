// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

//go:build !windows && !linux

package proc

import (
	"os/exec"
	"time"
)

func childSysProc(*exec.Cmd) {}

// childCPU is not read on this system: only output counts as a sign of life.
func childCPU(int) (time.Duration, bool) { return 0, false }
