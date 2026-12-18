package runner

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// NewBox confines the run in the cgroup Augur was started in, which must be
// its own: the Nix wrapper starts Augur in a delegated systemd scope. When
// that is not possible it fails, unless the config allows process groups
// only.
func NewBox(cfg BoxConfig) (*Box, error) {
	box, err := cgroupBox(cfg.Limits)
	if err == nil {
		return box, nil
	}
	if !cfg.AllowNoCgroup {
		return nil, fmt.Errorf(NO_CGROUP, err)
	}
	return &Box{limits: cfg.Limits}, nil
}

// Dir is the cgroup that holds the call cgroups; empty without one.
func (box *Box) Dir() string {
	return box.dir
}

// Confined reports whether calls run in their own cgroup with limits.
func (box *Box) Confined() bool {
	return box.dir != ""
}

// Close kills whatever is left in any call cgroup and removes them. A new
// box also uses it to clear what a crashed run left behind.
func (box *Box) Close() error {
	if box.dir == "" {
		return nil
	}
	left, err := filepath.Glob(filepath.Join(box.dir, CALL_PREFIX+GLOB_ANY))
	if err != nil {
		return err
	}
	var errs []error
	for _, dir := range left {
		leftover := &call{dir: dir}
		errs = append(errs, leftover.drain())
	}
	return errors.Join(errs...)
}

func cgroupBox(limits BoxLimits) (*Box, error) {
	dir, err := ownCgroup()
	if err != nil {
		return nil, err
	}
	err = claim(dir, limits)
	if err != nil {
		return nil, err
	}
	return newBoxAt(dir, limits)
}

// claim checks that dir holds Augur alone and has every needed controller,
// then moves Augur into a leaf below it: once controllers are enabled,
// cgroup v2 allows processes only in leaves, and the calls are leaves beside
// Augur's. A cgroup shared with a shell or a terminal is never touched.
func claim(dir string, limits BoxLimits) error {
	err := requireAlone(dir)
	if err != nil {
		return err
	}
	err = requireControllers(dir, limits)
	if err != nil {
		return err
	}
	leaf := filepath.Join(dir, SUPERVISOR_DIR)
	err = os.Mkdir(leaf, CGROUP_DIR_MODE)
	if err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return writeControl(leaf, setting{file: FILE_PROCS, value: SELF_PID})
}

// newBoxAt makes dir the parent of the call cgroups.
func newBoxAt(dir string, limits BoxLimits) (*Box, error) {
	for _, name := range needed(limits) {
		enableErr := writeControl(dir, setting{file: FILE_SUBTREE, value: ENABLE_PREFIX + name})
		if enableErr != nil {
			return nil, fmt.Errorf(ENABLE_FAILED, name, dir, enableErr)
		}
	}
	box := &Box{dir: dir, limits: limits}
	err := box.Close()
	if err != nil {
		return nil, err
	}
	return box, nil
}

// needed lists the controllers the limits use.
func needed(limits BoxLimits) []string {
	var names []string
	if limits.Procs > 0 {
		names = append(names, CONTROLLER_PIDS)
	}
	if limits.MemoryMB > 0 {
		names = append(names, CONTROLLER_MEMORY)
	}
	if limits.CPUPercent > 0 {
		names = append(names, CONTROLLER_CPU)
	}
	return names
}

func requireAlone(dir string) error {
	data, err := os.ReadFile(filepath.Join(dir, FILE_PROCS))
	if err != nil {
		return err
	}
	members := strings.Fields(string(data))
	if !slices.Equal(members, []string{strconv.Itoa(os.Getpid())}) {
		return fmt.Errorf(NOT_OWN, dir)
	}
	return nil
}

func requireControllers(dir string, limits BoxLimits) error {
	data, err := os.ReadFile(filepath.Join(dir, FILE_CONTROLLERS))
	if err != nil {
		return err
	}
	available := strings.Fields(string(data))
	for _, name := range needed(limits) {
		if !slices.Contains(available, name) {
			return fmt.Errorf(MISSING_CONTROLLER, name, dir)
		}
	}
	return nil
}

// ownCgroup is the directory of Augur's cgroup in the cgroup2 mount.
func ownCgroup() (string, error) {
	relative, err := unifiedPath()
	if err != nil {
		return "", err
	}
	mount, err := cgroupMount()
	if err != nil {
		return "", err
	}
	return filepath.Join(mount, relative), nil
}

func unifiedPath() (string, error) {
	data, err := os.ReadFile(SELF_CGROUP)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), LINE_SEPARATOR) {
		path, found := strings.CutPrefix(line, UNIFIED_PREFIX)
		if found {
			return path, nil
		}
	}
	return "", errors.New(NO_UNIFIED)
}

func cgroupMount() (string, error) {
	data, err := os.ReadFile(SELF_MOUNTS)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), LINE_SEPARATOR) {
		mount, found := mountPoint(line)
		if found {
			return mount, nil
		}
	}
	return "", errors.New(NO_CGROUP_MOUNT)
}

// mountPoint reads one mountinfo line: fields, " - ", then the fs type.
func mountPoint(line string) (string, bool) {
	left, right, found := strings.Cut(line, MOUNT_SEPARATOR)
	fields := strings.Fields(left)
	if !found || len(fields) <= MOUNT_POINT_FIELD {
		return "", false
	}
	fsType := strings.Fields(right)
	if len(fsType) == 0 || fsType[0] != CGROUP_FS {
		return "", false
	}
	return fields[MOUNT_POINT_FIELD], true
}

// open gives the next call its own cgroup with the limits.
func (box *Box) open() (*call, error) {
	if box.dir == "" {
		return &call{}, nil
	}
	box.calls++
	jail := &call{dir: filepath.Join(box.dir, fmt.Sprintf(CALL_NAME, box.calls))}
	err := os.Mkdir(jail.dir, CGROUP_DIR_MODE)
	if err != nil {
		return nil, err
	}
	err = jail.limit(box.limits)
	if err == nil {
		jail.fd, err = os.Open(jail.dir)
	}
	if err != nil {
		return nil, errors.Join(err, jail.drain())
	}
	return jail, nil
}

// limit writes the limits. OOM kills the whole call, and swap is off where
// the kernel accounts it, so a memory hog dies instead of thrashing.
func (jail *call) limit(limits BoxLimits) error {
	var settings []setting
	if limits.Procs > 0 {
		settings = append(settings, setting{file: FILE_PIDS_MAX, value: strconv.Itoa(limits.Procs)})
	}
	if limits.MemoryMB > 0 {
		settings = append(settings,
			setting{file: FILE_MEMORY_MAX, value: strconv.Itoa(limits.MemoryMB * BYTES_PER_MB)},
			setting{file: FILE_OOM_GROUP, value: OOM_GROUP_ON})
	}
	if limits.CPUPercent > 0 {
		quota := limits.CPUPercent * CPU_PERIOD_US / PERCENT
		settings = append(settings, setting{file: FILE_CPU_MAX, value: fmt.Sprintf(CPU_MAX_FORMAT, quota, CPU_PERIOD_US)})
	}
	if limits.MemoryMB > 0 && exists(filepath.Join(jail.dir, FILE_SWAP_MAX)) {
		settings = append(settings, setting{file: FILE_SWAP_MAX, value: NO_SWAP})
	}
	for _, value := range settings {
		err := writeControl(jail.dir, value)
		if err != nil {
			return err
		}
	}
	return nil
}

// procAttr starts the program in its own process group, inside the call
// cgroup from its first instruction, and kills it if Augur dies.
func (jail *call) procAttr() *syscall.SysProcAttr {
	attr := &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	if jail.fd != nil {
		attr.UseCgroupFD = true
		attr.CgroupFD = int(jail.fd.Fd())
	}
	return attr
}

// kill stops the whole call: every process in its cgroup, or in its
// process group without one.
func (jail *call) kill(process *os.Process) error {
	if jail.dir != "" {
		return jail.killCgroup()
	}
	if process == nil {
		return nil
	}
	err := syscall.Kill(-process.Pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

// killCgroup uses cgroup.kill, or kills each process on kernels before 5.14.
func (jail *call) killCgroup() error {
	err := writeControl(jail.dir, setting{file: FILE_KILL, value: KILL_ALL})
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	data, err := os.ReadFile(filepath.Join(jail.dir, FILE_PROCS))
	if err != nil {
		return err
	}
	for _, field := range strings.Fields(string(data)) {
		pid, convErr := strconv.Atoi(field)
		if convErr != nil {
			return convErr
		}
		killErr := syscall.Kill(pid, syscall.SIGKILL)
		if killErr != nil && !errors.Is(killErr, syscall.ESRCH) {
			return killErr
		}
	}
	return nil
}

// end runs once the program has exited: nothing it started may outlive it.
func (jail *call) end(process *os.Process) (string, error) {
	if jail.dir == "" {
		return "", jail.kill(process)
	}
	limit := jail.limitHit()
	return limit, jail.drain()
}

// drain kills everything in the call cgroup until it is empty, then removes
// it. Killing again on each poll also catches a fork racing the kill.
func (jail *call) drain() error {
	deadline := time.Now().Add(EMPTY_WAIT)
	for !jail.empty() {
		if time.Now().After(deadline) {
			return fmt.Errorf(NOT_EMPTY, jail.dir, EMPTY_WAIT)
		}
		err := jail.killCgroup()
		if err != nil {
			return err
		}
		time.Sleep(EMPTY_POLL)
	}
	if jail.fd != nil {
		jail.fd.Close()
	}
	return os.Remove(jail.dir)
}

// empty reports whether no process is left. An unreadable events file
// counts as not empty, so drain keeps killing until its deadline.
func (jail *call) empty() bool {
	data, err := os.ReadFile(filepath.Join(jail.dir, FILE_EVENTS))
	if err != nil {
		return false
	}
	return slices.Contains(strings.Split(string(data), LINE_SEPARATOR), EMPTY_EVENT)
}

// limitHit names the limit the call ran into, if any.
func (jail *call) limitHit() string {
	if eventCount(jail.dir, FILE_PIDS_EVENTS, EVENT_PIDS_MAX) > 0 {
		return LIMIT_PROCS
	}
	if eventCount(jail.dir, FILE_MEMORY_EVENTS, EVENT_OOM_KILL) > 0 {
		return LIMIT_MEMORY
	}
	return ""
}

// eventCount reads one counter of an events file; a missing file or key
// counts as zero (the controller is not in use).
func eventCount(dir string, file string, key string) int {
	data, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(data), LINE_SEPARATOR) {
		name, value, found := strings.Cut(line, EVENT_SEPARATOR)
		count, convErr := strconv.Atoi(value)
		if found && name == key && convErr == nil {
			return count
		}
	}
	return 0
}

func writeControl(dir string, value setting) error {
	return os.WriteFile(filepath.Join(dir, value.file), []byte(value.value), CGROUP_FILE_MODE)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
