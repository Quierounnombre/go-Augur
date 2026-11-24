package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"augur/internal/config"
)

// initKey stores the API key. On a terminal it reads from a hidden prompt;
// otherwise from stdin, so `pass show openrouter | augur init` works. The
// key is never a command-line argument.
func initKey(stdin *os.File, stdout io.Writer, stderr io.Writer) int {
	key, err := readKey(stdin, stderr)
	if err != nil {
		fmt.Fprintf(stderr, ERROR_LINE, err)
		return EXIT_ERROR
	}
	saved, err := config.SaveKey(key)
	if err != nil {
		fmt.Fprintf(stderr, ERROR_LINE, err)
		return EXIT_ERROR
	}
	fmt.Fprintf(stdout, "key saved to %s\n", saved)
	return EXIT_OK
}

func readKey(stdin *os.File, stderr io.Writer) (string, error) {
	reader := bufio.NewReader(stdin)
	if !isTerminal(stdin) {
		return firstLine(reader)
	}
	fmt.Fprint(stderr, "API key: ")
	err := stty(stdin, "-echo")
	if err != nil {
		return "", err
	}
	key, readErr := firstLine(reader)
	fmt.Fprintln(stderr)
	err = stty(stdin, "echo")
	if err != nil {
		return "", err
	}
	return key, readErr
}

func firstLine(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadString('\n')
	if err != nil && line == "" {
		return "", fmt.Errorf("read key: %w", err)
	}
	return strings.TrimSpace(line), nil
}

func stty(terminal *os.File, mode string) error {
	cmd := exec.Command(STTY, mode)
	cmd.Stdin = terminal
	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("stty %s: %w", mode, err)
	}
	return nil
}
