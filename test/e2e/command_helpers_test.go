package e2e

import (
	"context"
	"errors"
	"os/exec"
	"syscall"
	"time"
)

// groupCommand is exec.CommandContext for the specs' subprocesses: the command leads its own process group, and a spec
// timeout kills the whole group, so go run's lab, sh -c's children and ssh's go with it; WaitDelay bounds the wait for
// their pipes after that (the 14f-2 review)
func groupCommand(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
			return err
		}
		return nil
	}
	cmd.WaitDelay = 10 * time.Second
	return cmd
}
