// Package gate runs on the server, as the forced command of Augur's ssh key.
// It decides what runs there: only commands from its own config, with
// parameters checked again, no shell, and limits the client cannot change.
package gate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"augur/internal/remote"
)

// Load reads and checks the gate config. Any error refuses every command.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf(READ_CONFIG, err)
	}
	var cfg Config
	err = json.Unmarshal(data, &cfg)
	if err != nil {
		return Config{}, fmt.Errorf(PARSE_CONFIG, path, err)
	}
	if len(cfg.Commands) == 0 {
		return Config{}, fmt.Errorf(NO_COMMANDS, path)
	}
	for _, name := range slices.Sorted(maps.Keys(cfg.Commands)) {
		err = cfg.Commands[name].Validate(name, false)
		if err != nil {
			return Config{}, err
		}
	}
	cfg.Limits = cfg.Limits.WithDefaults()
	return cfg, nil
}

// Run executes one request from the client and returns the exit code to
// give back. stdout and stderr are the ssh channel.
func Run(ctx context.Context, cfg Config, line string, stdout *os.File, stderr *os.File) int {
	if os.Geteuid() == ROOT_UID {
		fmt.Fprintf(stderr, REFUSED, errors.New(AS_ROOT))
		return EXIT_REFUSED
	}
	argv, err := resolve(cfg, line)
	if err != nil {
		fmt.Fprintf(stderr, REFUSED, err)
		return EXIT_REFUSED
	}
	err = becomeReaper()
	if err != nil {
		fmt.Fprintf(stderr, FAILED, err)
		return EXIT_FAILED
	}
	timeout := time.Duration(cfg.Limits.TimeoutS) * time.Second
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	shimArgs := slices.Concat([]string{SHIM_ARG, strconv.Itoa(cfg.Limits.Procs), strconv.Itoa(cfg.Limits.MemoryMB * BYTES_PER_MB)}, argv)
	cmd := exec.CommandContext(runCtx, SELF_EXE, shimArgs...)
	cmd.Env = childEnv(cfg.Path)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	cmd.Cancel = func() error {
		return killGroup(cmd.Process)
	}
	cmd.WaitDelay = KILL_GRACE
	runErr := cmd.Run()
	cleanErr := errors.Join(killGroup(cmd.Process), reapOrphans())
	if cleanErr != nil {
		fmt.Fprintf(stderr, FAILED, cleanErr)
	}
	if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		fmt.Fprintf(stderr, TIMED_OUT, timeout)
		return EXIT_TIMEOUT
	}
	return exitCode(cmd, runErr, stderr)
}

// resolve turns the request into an argv with an absolute program path.
func resolve(cfg Config, line string) ([]string, error) {
	call, err := remote.ParseWire(line)
	if err != nil {
		return nil, err
	}
	command, found := cfg.Commands[call.Name]
	if !found {
		return nil, fmt.Errorf(UNKNOWN, call.Name)
	}
	argv, err := command.Argv(call.Values)
	if err != nil {
		return nil, err
	}
	program, err := lookPath(argv[0], cfg.Path)
	if err != nil {
		return nil, err
	}
	argv[0] = program
	return argv, nil
}

// lookPath finds program in path, or in the gate's own PATH when path is
// empty, without touching the environment.
func lookPath(program string, path string) (string, error) {
	if path == "" {
		path = os.Getenv(PATH_KEY)
	}
	if strings.Contains(program, PATH_SEPARATOR) {
		return program, executable(program)
	}
	for _, dir := range filepath.SplitList(path) {
		candidate := filepath.Join(dir, program)
		if executable(candidate) == nil {
			return candidate, nil
		}
	}
	return "", fmt.Errorf(NOT_FOUND, program)
}

func executable(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.IsDir() || info.Mode().Perm()&ANY_EXECUTE == NO_BITS {
		return fmt.Errorf(NOT_EXECUTABLE, path)
	}
	return nil
}

func childEnv(path string) []string {
	if path == "" {
		path = os.Getenv(PATH_KEY)
	}
	env := []string{PATH_ENV + path}
	for _, name := range keptEnv() {
		value, set := os.LookupEnv(name)
		if set {
			env = append(env, name+ENV_ASSIGN+value)
		}
	}
	return env
}

func exitCode(cmd *exec.Cmd, runErr error, stderr io.Writer) int {
	var exitErr *exec.ExitError
	if runErr != nil && !errors.As(runErr, &exitErr) && !errors.Is(runErr, exec.ErrWaitDelay) {
		fmt.Fprintf(stderr, FAILED, runErr)
		return EXIT_FAILED
	}
	code := cmd.ProcessState.ExitCode()
	if code < EXIT_OK {
		return EXIT_FAILED
	}
	return code
}

func killGroup(process *os.Process) error {
	if process == nil {
		return nil
	}
	err := syscall.Kill(-process.Pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}
