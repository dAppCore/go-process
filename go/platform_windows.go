//go:build windows

package process

import (
	"sync"
	"syscall"

	core "github.com/dappcore/go"
	"golang.org/x/sys/windows"
)

// groupJobs holds the Job Object each KillGroup process was started into, by
// leader pid: Windows has no process groups, and a job is how a whole tree
// (the leader and everything it spawns) is terminated at once.
var groupJobs = struct {
	sync.Mutex
	byPID map[int]windows.Handle
}{byPID: map[int]windows.Handle{}}

// attachProcessGroup puts a just-started leader into a new Job Object, so its
// children join it as they're spawned and processKillGroup can end them all.
// Go starts the child running, so one it spawns in the instant before the
// assignment escapes the job; best effort, and the leader itself always
// stays killable.
func attachProcessGroup(pid int) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return
	}
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		_ = windows.CloseHandle(job)
		return
	}
	defer windows.CloseHandle(process)
	if err := windows.AssignProcessToJobObject(job, process); err != nil {
		_ = windows.CloseHandle(job)
		return
	}
	groupJobs.Lock()
	groupJobs.byPID[pid] = job
	groupJobs.Unlock()
}

// releaseProcessGroup closes the leader's job once it has been waited on.
// Closing doesn't kill survivors (no KILL_ON_JOB_CLOSE), as on Unix, where a
// group outlives its leader.
func releaseProcessGroup(pid int) {
	groupJobs.Lock()
	job, ok := groupJobs.byPID[pid]
	delete(groupJobs.byPID, pid)
	groupJobs.Unlock()
	if ok {
		_ = windows.CloseHandle(job)
	}
}

// processSignal reports success for positive PIDs on Windows, where POSIX
// signals are not available through syscall.
func processSignal(pid int, sig syscall.Signal) core.Result {
	if pid <= 0 {
		return core.Fail(syscall.EINVAL)
	}
	return core.Ok(nil)
}

// processKillGroup terminates the leader's whole tree through its Job Object,
// or just the leader when it has none (not started with KillGroup, or the
// assignment failed).
func processKillGroup(pid int) core.Result {
	if pid <= 0 {
		return core.Fail(syscall.EINVAL)
	}
	groupJobs.Lock()
	job, ok := groupJobs.byPID[pid]
	groupJobs.Unlock()
	if ok {
		return core.ResultOf(nil, windows.TerminateJobObject(job, 1))
	}
	handle, err := syscall.OpenProcess(syscall.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return core.Fail(err)
	}
	defer syscall.CloseHandle(handle)
	return core.ResultOf(nil, syscall.TerminateProcess(handle, 1))
}

// processSignalGroup reports success for positive PIDs on Windows. Windows
// has no POSIX process-group signal primitive.
func processSignalGroup(pid int, sig syscall.Signal) core.Result {
	if pid <= 0 {
		return core.Fail(syscall.EINVAL)
	}
	return core.Ok(nil)
}

// signalCannotBeCaught reports signals callers must not handle gracefully.
func signalCannotBeCaught(sig syscall.Signal) bool {
	return sig == syscall.SIGKILL
}

// createNoWindow is CREATE_NO_WINDOW: the child gets no console of its own.
const createNoWindow = 0x08000000

// applyProcessGroup starts the child without a console window. Its output is
// always piped back to the service, so a console would only be an empty
// black window flashing up over a GUI app (-H windowsgui) for every command.
// The group itself is a Job Object, attached once the child is running
// (attachProcessGroup).
func applyProcessGroup(cmd *core.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// exitWasSignaled is always false on Windows.
func exitWasSignaled(status any) bool {
	return false
}

// exitSignalName is empty on Windows.
func exitSignalName(status any) string {
	return ""
}
