package main

import (
	"fmt"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"
)

var (
	processKernel       = syscall.NewLazyDLL("kernel32.dll")
	createProcessJob    = processKernel.NewProc("CreateJobObjectW")
	setProcessJob       = processKernel.NewProc("SetInformationJobObject")
	assignProcessJob    = processKernel.NewProc("AssignProcessToJobObject")
	terminateProcessJob = processKernel.NewProc("TerminateJobObject")
	firstProcessThread  = processKernel.NewProc("Thread32First")
	nextProcessThread   = processKernel.NewProc("Thread32Next")
	openProcessThread   = processKernel.NewProc("OpenThread")
	resumeProcessThread = processKernel.NewProc("ResumeThread")
)

type processJobLimits struct {
	PerProcessTime, PerJobTime                                 int64
	Flags                                                      uint32
	MinimumWorkingSet, MaximumWorkingSet                       uintptr
	ActiveProcessLimit                                         uint32
	Affinity                                                   uintptr
	PriorityClass, SchedulingClass                             uint32
	IO                                                         [6]uint64
	ProcessMemory, JobMemory, PeakProcessMemory, PeakJobMemory uintptr
}

type processThreadEntry struct {
	Size, Usage, ThreadID, ProcessID uint32
	BasePriority, DeltaPriority      int32
	Flags                            uint32
}

func resumePrimaryThread(pid uint32) error {
	const snapshotThreads = 4
	const suspendResumeAccess = 2
	snapshot, err := syscall.CreateToolhelp32Snapshot(snapshotThreads, 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(snapshot)
	entry := processThreadEntry{Size: uint32(unsafe.Sizeof(processThreadEntry{}))}
	for next := firstProcessThread; ; next = nextProcessThread {
		ok, _, err := next.Call(uintptr(snapshot), uintptr(unsafe.Pointer(&entry)))
		if ok == 0 {
			return fmt.Errorf("find suspended ORCA thread: %w", err)
		}
		if entry.ProcessID != pid {
			continue
		}
		thread, _, err := openProcessThread.Call(suspendResumeAccess, 0, uintptr(entry.ThreadID))
		if thread == 0 {
			return err
		}
		defer syscall.CloseHandle(syscall.Handle(thread))
		previous, _, err := resumeProcessThread.Call(thread)
		if uint32(previous) == ^uint32(0) {
			return err
		}
		return nil
	}
}

// A private Job Object contains only this stage's process tree. Its handle is
// non-inheritable so backend termination closes it even if ORCA/MPI survives.
func startStageProcess(cmd *exec.Cmd) (func(), error) {
	const extendedLimits = 9
	const killOnJobClose = 0x2000
	const createSuspended = 4
	const processSetQuotaAndTerminate = 0x101
	job, _, err := createProcessJob.Call(0, 0)
	if job == 0 {
		return nil, fmt.Errorf("create Windows ORCA job: %w", err)
	}
	var mu sync.Mutex
	closeJob := func() {
		mu.Lock()
		defer mu.Unlock()
		if job != 0 {
			_ = syscall.CloseHandle(syscall.Handle(job))
			job = 0
		}
	}
	limits := processJobLimits{Flags: killOnJobClose}
	if ok, _, err := setProcessJob.Call(job, extendedLimits, uintptr(unsafe.Pointer(&limits)), unsafe.Sizeof(limits)); ok == 0 {
		closeJob()
		return nil, fmt.Errorf("configure Windows ORCA job: %w", err)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createSuspended}
	cmd.Cancel = func() error {
		mu.Lock()
		defer mu.Unlock()
		if job == 0 {
			return os.ErrProcessDone
		}
		if ok, _, err := terminateProcessJob.Call(job, 1); ok == 0 {
			return err
		}
		return nil
	}
	mu.Lock()
	if err := cmd.Start(); err != nil {
		mu.Unlock()
		closeJob()
		return nil, err
	}
	pid := uint32(cmd.Process.Pid)
	process, startupErr := syscall.OpenProcess(processSetQuotaAndTerminate, false, pid)
	if startupErr == nil {
		if ok, _, err := assignProcessJob.Call(job, uintptr(process)); ok == 0 {
			startupErr = err
		}
		_ = syscall.CloseHandle(process)
	}
	if startupErr == nil {
		startupErr = resumePrimaryThread(pid)
	}
	if startupErr != nil {
		_ = cmd.Process.Kill()
	}
	mu.Unlock()
	if startupErr != nil {
		closeJob()
		_ = cmd.Wait()
		return nil, fmt.Errorf("attach suspended ORCA to Windows job: %w", startupErr)
	}
	return closeJob, nil
}

func acquireQueueLock(path string) (func(), error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	return func() { _ = syscall.CloseHandle(handle) }, nil
}
