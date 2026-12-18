// Package sandbox confines Augur's own process with Landlock: once
// Restrict returns, Augur and every program it starts can reach only the
// paths in the rules. It cannot be undone.
package sandbox

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

// Error makes Sentinel an error that errors.Is can match.
func (sentinel Sentinel) Error() string {
	return string(sentinel)
}

// ABI is the kernel's Landlock version, or an error without Landlock.
func ABI() (int, error) {
	abi, _, errno := syscall.Syscall(SYS_LANDLOCK_CREATE_RULESET, NO_ARG, NO_ARG, CREATE_RULESET_VERSION)
	if errno != NO_ERRNO {
		return 0, fmt.Errorf(UNAVAILABLE, errors.Join(ERR_UNAVAILABLE, errno))
	}
	if int(abi) < MIN_ABI {
		return 0, fmt.Errorf(UNAVAILABLE, ERR_UNAVAILABLE)
	}
	return int(abi), nil
}

// Restrict applies the rules to every thread of the process, after setting
// no_new_privs so nothing it starts can gain privileges.
func Restrict(rules Rules) error {
	abi, err := ABI()
	if err != nil {
		return err
	}
	handled := handledAccess(abi)
	attr := make([]byte, RULESET_ATTR_SIZE)
	binary.NativeEndian.PutUint64(attr, handled)
	fd, _, errno := syscall.Syscall(SYS_LANDLOCK_CREATE_RULESET, uintptr(unsafe.Pointer(&attr[0])), RULESET_ATTR_SIZE, NO_FLAGS)
	if errno != NO_ERRNO {
		return fmt.Errorf(CREATE_FAILED, errno)
	}
	ruleset := os.NewFile(fd, "landlock-ruleset")
	defer ruleset.Close()
	err = addAll(int(fd), rules, handled)
	if err != nil {
		return err
	}
	_, _, errno = syscall.AllThreadsSyscall(syscall.SYS_PRCTL, PR_SET_NO_NEW_PRIVS, ENABLE, NO_ARG)
	if errno != NO_ERRNO {
		return fmt.Errorf(CGO_HINT, errno)
	}
	_, _, errno = syscall.AllThreadsSyscall(SYS_LANDLOCK_RESTRICT_SELF, fd, NO_FLAGS, NO_ARG)
	if errno != NO_ERRNO {
		return fmt.Errorf(CGO_HINT, errno)
	}
	return nil
}

// handledAccess is every right this kernel knows: a right it handles and
// no rule grants is denied.
func handledAccess(abi int) uint64 {
	handled := ABI_V1_ACCESS
	if abi >= ABI_REFER {
		handled |= ACCESS_REFER
	}
	if abi >= ABI_TRUNCATE {
		handled |= ACCESS_TRUNCATE
	}
	if abi >= ABI_IOCTL_DEV {
		handled |= ACCESS_IOCTL_DEV
	}
	return handled
}

func addAll(fd int, rules Rules, handled uint64) error {
	groups := []struct {
		paths  []string
		access uint64
	}{
		{rules.ReadExec, READ_EXEC},
		{rules.Read, READ},
		{rules.ReadWrite, READ_WRITE},
		{rules.Devices, DEVICES},
	}
	for _, group := range groups {
		for _, path := range group.paths {
			err := addPath(fd, path, group.access&handled)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// addPath grants access beneath path. Files take only file rights.
func addPath(fd int, path string, access uint64) error {
	target, err := syscall.Open(path, O_PATH|syscall.O_CLOEXEC, NO_FLAGS)
	if errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ENOTDIR) {
		return nil
	}
	if err != nil {
		return fmt.Errorf(ADD_FAILED, path, err)
	}
	defer syscall.Close(target)
	var stat syscall.Stat_t
	err = syscall.Fstat(target, &stat)
	if err != nil {
		return fmt.Errorf(ADD_FAILED, path, err)
	}
	if stat.Mode&syscall.S_IFMT != syscall.S_IFDIR {
		access &= FILE_ACCESS
	}
	// struct landlock_path_beneath_attr is packed: u64 access, s32 fd.
	attr := make([]byte, PATH_BENEATH_SIZE)
	binary.NativeEndian.PutUint64(attr, access)
	binary.NativeEndian.PutUint32(attr[ACCESS_SIZE:], uint32(target))
	_, _, errno := syscall.Syscall6(SYS_LANDLOCK_ADD_RULE, uintptr(fd), RULE_PATH_BENEATH, uintptr(unsafe.Pointer(&attr[0])), NO_FLAGS, NO_ARG, NO_ARG)
	if errno != NO_ERRNO {
		return fmt.Errorf(ADD_FAILED, path, errno)
	}
	return nil
}
