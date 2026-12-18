package tools

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"

	"augur/internal/runner"
	"augur/internal/scope"
)

func handleTree(ctx context.Context, env *Env, args json.RawMessage) (string, error) {
	var input struct {
		Path  string `json:"path"`
		Depth int    `json:"depth"`
	}
	err := decode(args, &input)
	if err != nil {
		return "", err
	}
	target, err := env.dirArg(input.Path)
	if err != nil {
		return "", err
	}
	depth := strconv.Itoa(clamp(input.Depth, DEFAULT_DEPTH, MAX_DEPTH))
	return env.run(ctx, runner.TREE, []string{"--gitignore", "--noreport", FLAG_LIMIT, depth, END_OF_FLAGS, target}, nil)
}

// dirArg resolves a directory for tree: relative when inside the repo,
// absolute when inside a granted directory.
func (env *Env) dirArg(input string) (string, error) {
	if input == "" {
		return CURRENT_DIR, nil
	}
	resolved, err := env.Scope.Resolve(input)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf(STAT_FAILED, input, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is a file; use read", input)
	}
	return env.Scope.Rel(resolved), nil
}

func handleGlob(ctx context.Context, env *Env, args json.RawMessage) (string, error) {
	var input struct {
		Pattern string `json:"pattern"`
	}
	err := decode(args, &input)
	if err != nil {
		return "", err
	}
	if input.Pattern == "" {
		return "", errors.New(EMPTY_PATTERN)
	}
	result, err := runner.Run(ctx, runner.Request{
		Box:      env.Box,
		Binary:   runner.RG,
		Args:     []string{"--files", FLAG_GLOB, input.Pattern, END_OF_FLAGS, CURRENT_DIR},
		Dir:      env.Scope.Root(),
		Timeout:  env.Config.Limits.ToolTimeout(),
		MaxBytes: env.Config.Limits.OutputBytes(),
	})
	if err != nil {
		return "", err
	}
	if result.ExitCode == RG_NO_MATCH && result.Output == "" {
		return "no files match " + input.Pattern, nil
	}
	var kept []string
	for _, line := range strings.Split(strings.TrimSpace(result.Output), NEWLINE) {
		if !scope.IsDenied(line) {
			kept = append(kept, strings.TrimPrefix(line, CURRENT_DIR+SLASH))
		}
	}
	result.Output = strings.Join(kept, NEWLINE)
	return describe(result, env.Config.Limits.ToolTimeout()), nil
}

func handleGrep(ctx context.Context, env *Env, args json.RawMessage) (string, error) {
	var input struct {
		Pattern string `json:"pattern"`
		Path    string `json:"path"`
		Include string `json:"include"`
	}
	err := decode(args, &input)
	if err != nil {
		return "", err
	}
	if input.Pattern == "" {
		return "", errors.New(EMPTY_PATTERN)
	}
	target, err := env.searchTarget(input.Path)
	if err != nil {
		return "", err
	}
	rgArgs := []string{"--line-number", "--no-heading", "--color", "never", "--max-columns", strconv.Itoa(MAX_LINE_CHARS)}
	if input.Include != "" {
		rgArgs = append(rgArgs, FLAG_GLOB, input.Include)
	}
	// Exclusions go last: in ripgrep the last matching glob wins.
	for _, pattern := range scope.SecretGlobs() {
		rgArgs = append(rgArgs, FLAG_GLOB, "!"+pattern)
	}
	rgArgs = append(rgArgs, "-e", input.Pattern, END_OF_FLAGS, target)
	result, err := runner.Run(ctx, runner.Request{
		Box:      env.Box,
		Binary:   runner.RG,
		Args:     rgArgs,
		Dir:      env.Scope.Root(),
		Timeout:  env.Config.Limits.ToolTimeout(),
		MaxBytes: env.Config.Limits.OutputBytes(),
	})
	if err != nil {
		return "", err
	}
	if result.ExitCode == RG_NO_MATCH && result.Output == "" {
		return "no matches for " + input.Pattern, nil
	}
	return describe(result, env.Config.Limits.ToolTimeout()), nil
}

// searchTarget is like dirArg but also accepts a single file.
func (env *Env) searchTarget(input string) (string, error) {
	if input == "" {
		return CURRENT_DIR, nil
	}
	resolved, err := env.Scope.Resolve(input)
	if err != nil {
		return "", err
	}
	return env.Scope.Rel(resolved), nil
}

func handleRead(_ context.Context, env *Env, args json.RawMessage) (string, error) {
	var input struct {
		Path   string `json:"path"`
		Offset int    `json:"offset"`
		Limit  int    `json:"limit"`
	}
	err := decode(args, &input)
	if err != nil {
		return "", err
	}
	resolved, err := env.Scope.Resolve(input.Path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf(STAT_FAILED, input.Path, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("%s is a directory; use tree", input.Path)
	}
	file, err := os.Open(resolved)
	if err != nil {
		return "", fmt.Errorf("open %s: %w", input.Path, err)
	}
	defer file.Close()
	limits := env.Config.Limits
	page := readPage{
		offset:   clamp(input.Offset, FIRST_LINE, math.MaxInt),
		limit:    clamp(input.Limit, limits.ToolOutputLines, limits.ToolOutputLines),
		maxBytes: limits.OutputBytes(),
	}
	return page.render(bufio.NewReader(file))
}

func (page readPage) render(reader *bufio.Reader) (string, error) {
	head, err := reader.Peek(BINARY_SNIFF)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, bufio.ErrBufferFull) {
		return "", fmt.Errorf("read: %w", err)
	}
	if bytes.IndexByte(head, NUL_BYTE) >= 0 {
		return "binary file, not shown", nil
	}
	var out strings.Builder
	number := 0
	next := 0
	for {
		line, readErr := reader.ReadString('\n')
		if line == "" && readErr != nil {
			break
		}
		number++
		if number < page.offset || next > 0 {
			continue
		}
		if number >= page.offset+page.limit || out.Len() >= page.maxBytes {
			next = number
			continue
		}
		fmt.Fprintf(&out, LINE_FORMAT, number, shorten(strings.TrimRight(line, "\r\n")))
	}
	return page.footer(out.String(), number, next), nil
}

func (page readPage) footer(body string, total int, next int) string {
	if total == EMPTY_COUNT {
		return "(empty file)"
	}
	if page.offset > total {
		return fmt.Sprintf("offset %d is past the end; the file has %d lines", page.offset, total)
	}
	if next > 0 {
		return body + fmt.Sprintf("[Output truncated. Continue reading with offset: %d]", next)
	}
	return body + fmt.Sprintf("(end of file, %d lines)", total)
}

func shorten(line string) string {
	if len(line) <= MAX_LINE_CHARS {
		return line
	}
	return line[:MAX_LINE_CHARS] + TRUNCATED_LINE
}
