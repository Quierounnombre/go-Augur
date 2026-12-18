package gate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// becomeReaper makes every descendant that loses its parent a child of the
// gate, so one that left the process group with setsid can still be found.
func becomeReaper() error {
	_, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, PR_SET_CHILD_SUBREAPER, ENABLE, NO_ARG)
	if errno != NO_ERRNO {
		return errno
	}
	return nil
}

// reapOrphans kills and collects everything re-parented to the gate, until
// nothing is left or the deadline passes.
func reapOrphans() error {
	deadline := time.Now().Add(REAP_WAIT)
	for {
		collect()
		children, err := orphans()
		if err != nil {
			return err
		}
		if len(children) == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf(LEFT_RUNNING, REAP_WAIT)
		}
		for _, pid := range children {
			killErr := syscall.Kill(pid, syscall.SIGKILL)
			if killErr != nil && !errors.Is(killErr, syscall.ESRCH) {
				return killErr
			}
		}
		time.Sleep(REAP_POLL)
	}
}

// orphans lists the gate's children from every one of its threads.
func orphans() ([]int, error) {
	files, err := filepath.Glob(filepath.Join(TASKS_DIR, GLOB_ANY, CHILDREN_FILE))
	if err != nil {
		return nil, err
	}
	var pids []int
	for _, file := range files {
		data, readErr := os.ReadFile(file)
		if readErr != nil {
			return nil, readErr
		}
		for _, field := range strings.Fields(string(data)) {
			pid, convErr := strconv.Atoi(field)
			if convErr != nil {
				return nil, convErr
			}
			pids = append(pids, pid)
		}
	}
	return pids, nil
}

// collect reaps every child that has exited, without waiting.
func collect() {
	var status syscall.WaitStatus
	for {
		pid, err := syscall.Wait4(ANY_CHILD, &status, syscall.WNOHANG, nil)
		if err != nil || pid <= NO_PID {
			return
		}
	}
}
