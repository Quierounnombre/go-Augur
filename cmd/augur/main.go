// Command augur is a read-only scout: it explores a repo with a model and
// records what it learns, finds and proposes in a plan file.
package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"unsafe"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdin *os.File, stdout io.Writer, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, USAGE)
		return EXIT_ERROR
	}
	switch args[0] {
	case CMD_SCAN:
		return scan(ctx, args[1:], stdin, stdout, stderr)
	case CMD_INIT:
		return initKey(stdin, stdout, stderr)
	case CMD_MCP:
		return serveMCP(ctx, args[1:], stdin, stdout, stderr)
	}
	fmt.Fprint(stderr, USAGE)
	return EXIT_ERROR
}

// String and Set make listFlag a flag.Value.
func (list *listFlag) String() string {
	return strings.Join(*list, LIST_SEP)
}

func (list *listFlag) Set(value string) error {
	*list = append(*list, value)
	return nil
}

// Ask prints the question and accepts y or yes.
func (asker terminalAsker) Ask(question string) (bool, error) {
	fmt.Fprint(asker.out, question)
	line, err := asker.in.ReadString('\n')
	if err != nil && line == "" {
		return false, fmt.Errorf("read answer: %w", err)
	}
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == YES_SHORT || answer == YES_LONG, nil
}

// isTerminal asks the kernel for terminal settings: /dev/null is a
// character device too, so the file mode alone is not enough.
func isTerminal(file *os.File) bool {
	var termios syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&termios)))
	return errno == NO_ERRNO
}

func newAsker(stdin *os.File, stderr io.Writer) *terminalAsker {
	if !isTerminal(stdin) {
		return nil
	}
	return &terminalAsker{in: bufio.NewReader(stdin), out: stderr}
}
