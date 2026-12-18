package sandbox

import "syscall"

// Landlock ABI, from linux/landlock.h. The syscall numbers are the same on
// every architecture.
const (
	SYS_LANDLOCK_CREATE_RULESET = 444
	SYS_LANDLOCK_ADD_RULE       = 445
	SYS_LANDLOCK_RESTRICT_SELF  = 446
	CREATE_RULESET_VERSION      = 1
	RULE_PATH_BENEATH           = 1
	PR_SET_NO_NEW_PRIVS         = 38
	O_PATH                      = 0x200000
	NO_FLAGS                    = 0
	NO_ERRNO                    = syscall.Errno(0)
	NO_ARG                      = 0
	ENABLE                      = 1
	MIN_ABI                     = 1
	ABI_REFER                   = 2
	ABI_TRUNCATE                = 3
	ABI_IOCTL_DEV               = 5
	RULESET_ATTR_SIZE           = 8
	PATH_BENEATH_SIZE           = 12
	ACCESS_SIZE                 = 8

	ACCESS_EXECUTE     uint64 = 1 << 0
	ACCESS_WRITE_FILE  uint64 = 1 << 1
	ACCESS_READ_FILE   uint64 = 1 << 2
	ACCESS_READ_DIR    uint64 = 1 << 3
	ACCESS_REMOVE_DIR  uint64 = 1 << 4
	ACCESS_REMOVE_FILE uint64 = 1 << 5
	ACCESS_MAKE_CHAR   uint64 = 1 << 6
	ACCESS_MAKE_DIR    uint64 = 1 << 7
	ACCESS_MAKE_REG    uint64 = 1 << 8
	ACCESS_MAKE_SOCK   uint64 = 1 << 9
	ACCESS_MAKE_FIFO   uint64 = 1 << 10
	ACCESS_MAKE_BLOCK  uint64 = 1 << 11
	ACCESS_MAKE_SYM    uint64 = 1 << 12
	ACCESS_REFER       uint64 = 1 << 13
	ACCESS_TRUNCATE    uint64 = 1 << 14
	ACCESS_IOCTL_DEV   uint64 = 1 << 15

	ABI_V1_ACCESS = ACCESS_EXECUTE | ACCESS_WRITE_FILE | ACCESS_READ_FILE | ACCESS_READ_DIR |
		ACCESS_REMOVE_DIR | ACCESS_REMOVE_FILE | ACCESS_MAKE_CHAR | ACCESS_MAKE_DIR | ACCESS_MAKE_REG |
		ACCESS_MAKE_SOCK | ACCESS_MAKE_FIFO | ACCESS_MAKE_BLOCK | ACCESS_MAKE_SYM

	// What each kind of rule grants.
	READ        = ACCESS_READ_FILE | ACCESS_READ_DIR
	READ_EXEC   = READ | ACCESS_EXECUTE
	READ_WRITE  = READ | ACCESS_WRITE_FILE | ACCESS_REMOVE_DIR | ACCESS_REMOVE_FILE | ACCESS_MAKE_DIR | ACCESS_MAKE_REG | ACCESS_MAKE_SYM | ACCESS_MAKE_SOCK | ACCESS_MAKE_FIFO | ACCESS_TRUNCATE | ACCESS_REFER
	DEVICES     = READ | ACCESS_WRITE_FILE | ACCESS_TRUNCATE | ACCESS_IOCTL_DEV
	FILE_ACCESS = ACCESS_EXECUTE | ACCESS_WRITE_FILE | ACCESS_READ_FILE | ACCESS_TRUNCATE | ACCESS_IOCTL_DEV

	// ERR_UNAVAILABLE means the kernel has no Landlock.
	ERR_UNAVAILABLE Sentinel = "landlock unavailable"

	UNAVAILABLE   = "landlock is not available (kernel 5.13+ with landlock enabled): %w"
	ADD_FAILED    = "landlock rule for %s: %w"
	CGO_HINT      = "restrict all threads: %w (Augur must be built with CGO_ENABLED=0)"
	CREATE_FAILED = "create landlock ruleset: %w"
)
