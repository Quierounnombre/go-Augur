package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// Run executes one fixed program in its own box. A non-zero exit is not an
// error: the output goes back to the model either way. On timeout, and
// again after any exit, everything the program started is killed.
func Run(ctx context.Context, req Request) (Result, error) {
	if req.Box == nil {
		return Result{}, errors.New(NO_BOX)
	}
	runCtx, cancel := context.WithTimeout(ctx, req.Timeout)
	defer cancel()
	cmd, err := command(runCtx, req.Binary, req.Args)
	if err != nil {
		return Result{}, err
	}
	jail, err := req.Box.open()
	if err != nil {
		return Result{}, fmt.Errorf(OPEN_FAILED, err)
	}
	out := &capped{max: req.MaxBytes}
	cmd.Dir = req.Dir
	cmd.Env = append(childEnv(), req.Env...)
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.SysProcAttr = jail.procAttr()
	cmd.Cancel = func() error {
		return jail.kill(cmd.Process)
	}
	cmd.WaitDelay = KILL_GRACE
	runErr := cmd.Run()
	limit, err := jail.end(cmd.Process)
	if err != nil {
		return Result{}, fmt.Errorf(END_FAILED, cmd.Path, err)
	}
	result := Result{Output: out.buf.String(), Truncated: out.truncated, ExitCode: cmd.ProcessState.ExitCode(), Limit: limit}
	if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		result.TimedOut = true
		return result, nil
	}
	var exitErr *exec.ExitError
	if runErr != nil && !errors.As(runErr, &exitErr) && !errors.Is(runErr, exec.ErrWaitDelay) {
		return Result{}, fmt.Errorf(RUN_FAILED, cmd.Path, runErr)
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
	case SSH:
		return exec.CommandContext(ctx, SSH_BIN, args...), nil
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
