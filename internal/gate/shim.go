package gate

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"syscall"
	"unsafe"
)

// Shim is the child side of a run: it lowers its own CPU and IO priority,
// sets the process and memory limits, and replaces itself with the command.
// The limits must be set by the process itself before exec to leave no
// window; and since a Go process maps far more than the memory limit, all
// allocation happens first and only raw syscalls run after the limits.
func Shim(args []string, stderr io.Writer) int {
	if len(args) <= SHIM_ARGV_INDEX {
		fmt.Fprintf(stderr, SHIM_USAGE+NEWLINE, SHIM_ARG)
		return EXIT_FAILED
	}
	procs, err := strconv.ParseUint(args[SHIM_PROCS_INDEX], DECIMAL, BITS_64)
	if err != nil {
		fmt.Fprintf(stderr, FAILED, err)
		return EXIT_FAILED
	}
	memory, err := strconv.ParseUint(args[SHIM_MEMORY_INDEX], DECIMAL, BITS_64)
	if err != nil {
		fmt.Fprintf(stderr, FAILED, err)
		return EXIT_FAILED
	}
	argv := args[SHIM_ARGV_INDEX:]
	program, err := syscall.BytePtrFromString(argv[0])
	if err != nil {
		fmt.Fprintf(stderr, FAILED, err)
		return EXIT_FAILED
	}
	argvp, err := syscall.SlicePtrFromStrings(argv)
	if err != nil {
		fmt.Fprintf(stderr, FAILED, err)
		return EXIT_FAILED
	}
	envp, err := syscall.SlicePtrFromStrings(os.Environ())
	if err != nil {
		fmt.Fprintf(stderr, FAILED, err)
		return EXIT_FAILED
	}
	procLimit := syscall.Rlimit{Cur: procs, Max: procs}
	memoryLimit := syscall.Rlimit{Cur: memory, Max: memory}
	runtime.LockOSThread()
	errno := confineSelf(&procLimit, &memoryLimit)
	if errno == NO_ERRNO {
		_, _, errno = syscall.RawSyscall(syscall.SYS_EXECVE, uintptr(unsafe.Pointer(program)), uintptr(unsafe.Pointer(&argvp[0])), uintptr(unsafe.Pointer(&envp[0])))
	}
	fmt.Fprintf(stderr, SHIM_FAILED, argv[0], errno)
	return EXIT_FAILED
}

// confineSelf uses raw syscalls only: nothing here may allocate. Priority
// and IO class are per thread, and exec keeps the calling thread's.
func confineSelf(procLimit *syscall.Rlimit, memoryLimit *syscall.Rlimit) syscall.Errno {
	_, _, errno := syscall.RawSyscall(syscall.SYS_SETPRIORITY, PRIO_PROCESS, SELF, NICE_LOWEST)
	if errno != NO_ERRNO {
		return errno
	}
	_, _, errno = syscall.RawSyscall(syscall.SYS_IOPRIO_SET, IOPRIO_WHO_PROCESS, SELF, IOPRIO_CLASS_IDLE<<IOPRIO_CLASS_SHIFT)
	if errno != NO_ERRNO {
		return errno
	}
	_, _, errno = syscall.RawSyscall6(syscall.SYS_PRLIMIT64, SELF, RLIMIT_NPROC, uintptr(unsafe.Pointer(procLimit)), NO_POINTER, NO_ARG, NO_ARG)
	if errno != NO_ERRNO {
		return errno
	}
	_, _, errno = syscall.RawSyscall6(syscall.SYS_PRLIMIT64, SELF, syscall.RLIMIT_AS, uintptr(unsafe.Pointer(memoryLimit)), NO_POINTER, NO_ARG, NO_ARG)
	return errno
}
