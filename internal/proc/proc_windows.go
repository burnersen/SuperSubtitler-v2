//go:build windows

// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package proc

import (
	"os/exec"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	chCreateNoWindow    = 0x08000000
	chIdlePriorityClass = 0x00000040

	chJobExtendedLimitInformation = 9
	chJobLimitKillOnJobClose      = 0x00002000
	chProcessSetQuota             = 0x0100
	chProcessTerminate            = 0x0001
)

var (
	chKernel32        = syscall.NewLazyDLL("kernel32.dll")
	chCreateJobObject = chKernel32.NewProc("CreateJobObjectW")
	chSetJobInfo      = chKernel32.NewProc("SetInformationJobObject")
	chAssignToJob     = chKernel32.NewProc("AssignProcessToJobObject")
)

// chJobLimits is JOBOBJECT_EXTENDED_LIMIT_INFORMATION of 64 bit Windows
// (144 bytes; TestChildStructSizes).
type chJobLimits struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
	IoCounters              [6]uint64
	ProcessMemoryLimit      uintptr
	JobMemoryLimit          uintptr
	PeakProcessMemoryUsed   uintptr
	PeakJobMemoryUsed       uintptr
}

// childJob is one job object for the whole program. Its handle is never
// closed: Windows closes it when this program ends, also after a crash, and
// then ends every child in it (kill on job close). Windows itself keeps the
// children of an ended program running.
var childJob = sync.OnceValue(func() syscall.Handle {
	h, _, _ := chCreateJobObject.Call(0, 0)
	if h == 0 {
		return 0
	}
	limits := chJobLimits{LimitFlags: chJobLimitKillOnJobClose}
	if r, _, _ := chSetJobInfo.Call(h, chJobExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), unsafe.Sizeof(limits)); r == 0 {
		_ = syscall.CloseHandle(syscall.Handle(h)) // ignore: cleanup after an error
		return 0
	}
	return syscall.Handle(h)
})

// childPrepare: no console window, and the lowest priority if asked.
func childPrepare(cmd *exec.Cmd, idle bool) {
	flags := uint32(chCreateNoWindow)
	if idle {
		flags |= chIdlePriorityClass
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: flags}
}

// childStarted puts the child into the job object. Without a job object
// (very old Windows, or this program is in a job that forbids it) the child
// still runs, it only does not end with this program.
func childStarted(cmd *exec.Cmd, _ bool) {
	job := childJob()
	if job == 0 {
		return
	}
	p, err := syscall.OpenProcess(chProcessSetQuota|chProcessTerminate, false, uint32(cmd.Process.Pid))
	if err != nil {
		return
	}
	defer syscall.CloseHandle(p)                 // ignore: closing a handle after use
	chAssignToJob.Call(uintptr(job), uintptr(p)) // ignore: see above, the child runs either way
}

// childCPU is the processor time the child has used (kernel and user).
func childCPU(pid int) (time.Duration, bool) {
	const queryLimitedInformation = 0x1000
	h, err := syscall.OpenProcess(queryLimitedInformation, false, uint32(pid))
	if err != nil {
		return 0, false
	}
	defer syscall.CloseHandle(h) // ignore: closing a handle after use
	var created, exited, kernel, user syscall.Filetime
	if err := syscall.GetProcessTimes(h, &created, &exited, &kernel, &user); err != nil {
		return 0, false
	}
	ticks := func(f syscall.Filetime) int64 { return int64(f.HighDateTime)<<32 | int64(f.LowDateTime) }
	return time.Duration(ticks(kernel)+ticks(user)) * 100, true // 100 ns units
}
