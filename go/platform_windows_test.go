//go:build windows

package process

import (
	"context"
	"syscall"
	"testing"
	"time"

	core "github.com/dappcore/go"
)

func testUncatchableSignals() []syscall.Signal {
	return []syscall.Signal{syscall.SIGKILL}
}

func TestPlatformWindowsSignalHelpers(t *testing.T) {
	pid := currentPID()

	if r := processSignal(pid, syscall.Signal(0)); !r.OK {
		t.Fatalf("processSignal current pid: %v", r.Error())
	}

	if r := processSignalGroup(pid, syscall.Signal(0)); !r.OK {
		t.Fatalf("processSignalGroup current pid: %v", r.Error())
	}

	cmd := &core.Cmd{}
	applyProcessGroup(cmd)
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.HideWindow || cmd.SysProcAttr.CreationFlags&createNoWindow == 0 {
		t.Fatalf("applyProcessGroup should start children without a console window: %+v", cmd.SysProcAttr)
	}

	if exitWasSignaled(nil) {
		t.Fatalf("exitWasSignaled reported a signal on Windows")
	}
}

func TestPlatformWindowsKillGroupRejectsInvalidPID(t *testing.T) {
	if r := processKillGroup(0); r.OK {
		t.Fatalf("processKillGroup accepted invalid pid")
	}
}

// TestPlatformWindowsKillGroupEndsTheTree: killing a KillGroup process ends
// its children too. Without the Job Object only cmd.exe died, and the ping it
// spawned held the output pipe open for a minute, so Done never came.
func TestPlatformWindowsKillGroupEndsTheTree(t *testing.T) {
	svc, _ := newTestService(t)
	proc := requireResultValue[*Process](t, svc.StartWithOptions(context.Background(), RunOptions{
		Command:   "cmd",
		Args:      []string{"/c", "ping -n 60 127.0.0.1"},
		Detach:    true,
		KillGroup: true,
	}))
	time.Sleep(500 * time.Millisecond) // let cmd.exe spawn ping

	requireTrue(t, proc.killTree().OK)

	select {
	case <-proc.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("killTree left the child holding the output pipe: the group was not killed")
	}
}
