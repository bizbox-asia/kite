//go:build windows

package launcher

import (
	"os/exec"
	"syscall"
	"unsafe"
)

var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procCreateJobObjectW         = kernel32.NewProc("CreateJobObjectW")
	procSetInformationJobObject  = kernel32.NewProc("SetInformationJobObject")
	procAssignProcessToJobObject = kernel32.NewProc("AssignProcessToJobObject")
	procTerminateJobObject       = kernel32.NewProc("TerminateJobObject")
)

const (
	jobObjectExtendedLimitInformation = 9
	jobObjectLimitKillOnJobClose      = 0x00002000
	processSetQuota                   = 0x0100
	processTerminate                  = 0x0001
	processQueryLimitedInformation    = 0x1000
	stillActive                       = 259
)

type jobObjectBasicLimitInformation struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
}

type jobObjectIOCounters struct {
	ReadOperationCount  uint64
	WriteOperationCount uint64
	OtherOperationCount uint64
	ReadTransferCount   uint64
	WriteTransferCount  uint64
	OtherTransferCount  uint64
}

type jobExtendedLimitInfo struct {
	BasicLimitInformation jobObjectBasicLimitInformation
	IoInfo                jobObjectIOCounters
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}

// configureProcessGroup is a no-op on Windows: attachProcessTree assigns the
// browser process to a Job Object right after start.
func configureProcessGroup(cmd *exec.Cmd) {}

// attachProcessTree creates a Job Object with kill-on-close and assigns the
// browser process to it, so Close tears down the whole Chrome process tree.
func attachProcessTree(b *Browser) {
	if b == nil || b.cmd == nil || b.cmd.Process == nil {
		return
	}
	job, _, _ := procCreateJobObjectW.Call(0, 0)
	if job == 0 {
		return
	}
	var info jobExtendedLimitInfo
	info.BasicLimitInformation.LimitFlags = jobObjectLimitKillOnJobClose
	if ok, _, _ := procSetInformationJobObject.Call(job, jobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info)); ok == 0 {
		_ = syscall.CloseHandle(syscall.Handle(job))
		return
	}
	h, err := syscall.OpenProcess(processSetQuota|processTerminate, false, uint32(b.cmd.Process.Pid))
	if err != nil {
		_ = syscall.CloseHandle(syscall.Handle(job))
		return
	}
	defer syscall.CloseHandle(h)
	if ok, _, _ := procAssignProcessToJobObject.Call(job, uintptr(h)); ok == 0 {
		_ = syscall.CloseHandle(syscall.Handle(job))
		return
	}
	b.jobHandle = job
}

// killProcessTree terminates every process in the browser's Job Object.
func killProcessTree(b *Browser) {
	if b == nil {
		return
	}
	if b.jobHandle != 0 {
		_, _, _ = procTerminateJobObject.Call(b.jobHandle, 1)
	}
	if b.cmd != nil && b.cmd.Process != nil {
		_ = b.cmd.Process.Kill()
	}
}

// releaseProcessTree closes the Job Object handle. Because the job was created
// with JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE, any remaining child process is
// terminated as well.
func releaseProcessTree(b *Browser) {
	if b != nil && b.jobHandle != 0 {
		_ = syscall.CloseHandle(syscall.Handle(b.jobHandle))
		b.jobHandle = 0
	}
}

// ProcessAlive reports whether a process with pid exists.
func ProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	var code uint32
	if err := syscall.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == stillActive
}
