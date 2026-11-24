package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
)

// Run executes one fixed program. A non-zero exit is not an error: the
// output goes back to the model either way. A timeout kills the program's
// whole process group.
func Run(ctx context.Context, req Request) (Result, error) {
	runCtx, cancel := context.WithTimeout(ctx, req.Timeout)
	defer cancel()
	cmd, err := command(runCtx, req.Binary, req.Args)
	if err != nil {
		return Result{}, err
	}
	out := &capped{max: req.MaxBytes}
	cmd.Dir = req.Dir
	cmd.Env = append(childEnv(), req.Env...)
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	runErr := cmd.Run()
	result := Result{Output: out.buf.String(), Truncated: out.truncated, ExitCode: cmd.ProcessState.ExitCode()}
	if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		result.TimedOut = true
		return result, nil
	}
	var exitErr *exec.ExitError
	if runErr != nil && !errors.As(runErr, &exitErr) {
		return Result{}, fmt.Errorf("run %s: %w", cmd.Path, runErr)
	}
	return result, nil
}

func command(ctx context.Context, binary Binary, args []string) (*exec.Cmd, error) {
	switch binary {
	case GIT:
		return exec.CommandContext(ctx, GIT_BIN, args...), nil
	case RG:
		return exec.CommandContext(ctx, RG_BIN, args...), nil
	case TREE:
		return exec.CommandContext(ctx, TREE_BIN, args...), nil
	case CURL:
		return exec.CommandContext(ctx, CURL_BIN, args...), nil
	case PING:
		return exec.CommandContext(ctx, PING_BIN, args...), nil
	case GO:
		return exec.CommandContext(ctx, GO_BIN, args...), nil
	}
	return nil, fmt.Errorf("unknown binary %d", binary)
}

// childEnv is Augur's environment without the API key.
func childEnv() []string {
	return slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, ENV_SEPARATOR)
		return slices.Contains(strippedEnv(), name)
	})
}

// Write keeps what fits and reports full success so the program is never
// blocked or killed by a short write.
func (out *capped) Write(data []byte) (int, error) {
	room := out.max - out.buf.Len()
	if room <= 0 {
		out.truncated = out.truncated || len(data) > 0
		return len(data), nil
	}
	if len(data) > room {
		out.buf.Write(data[:room])
		out.truncated = true
		return len(data), nil
	}
	out.buf.Write(data)
	return len(data), nil
}
