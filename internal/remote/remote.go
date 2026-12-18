// Package remote is what the ssh tool and augur-gate share: the command
// definitions, how parameters are checked, and what goes over the wire. Both
// sides check the same rules, so the server never trusts the client.
package remote

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// ValidName reports whether name may name a host, command or parameter.
func ValidName(name string) bool {
	return regexp.MustCompile(VALID_NAME).MatchString(name)
}

// SafeWord reports whether word passes a shell unquoted and unchanged.
func SafeWord(word string) bool {
	return regexp.MustCompile(SAFE_WORD).MatchString(word)
}

// Validate checks a command definition. shellSafe requires every word of
// Run to pass a shell unchanged: direct mode sends it through one.
func (cmd Command) Validate(name string, shellSafe bool) error {
	if !ValidName(name) {
		return fmt.Errorf(BAD_NAME, name)
	}
	if len(cmd.Run) == 0 {
		return fmt.Errorf(EMPTY_RUN, name)
	}
	if cmd.Approve != "" && cmd.Approve != APPROVE_ALLOW && cmd.Approve != APPROVE_ASK {
		return fmt.Errorf(BAD_APPROVE, name, APPROVE_ALLOW, APPROVE_ASK)
	}
	used, err := cmd.placeholders(name, shellSafe)
	if err != nil {
		return err
	}
	return cmd.checkParams(name, used)
}

// placeholders returns the parameters Run uses and checks the other words.
func (cmd Command) placeholders(name string, shellSafe bool) (map[string]bool, error) {
	used := map[string]bool{}
	for _, word := range cmd.Run {
		param, isParam := placeholder(word)
		if isParam {
			used[param] = true
		}
		if !isParam && shellSafe && !SafeWord(word) {
			return nil, fmt.Errorf(UNSAFE_WORD, name, word)
		}
	}
	return used, nil
}

// checkParams: every parameter used is declared, every one declared is used
// and has a valid name and regex.
func (cmd Command) checkParams(name string, used map[string]bool) error {
	for param := range used {
		_, declared := cmd.Params[param]
		if !declared {
			return fmt.Errorf(UNDECLARED, name, param)
		}
	}
	for _, param := range slices.Sorted(maps.Keys(cmd.Params)) {
		if !ValidName(param) {
			return fmt.Errorf(BAD_NAME, param)
		}
		if !used[param] {
			return fmt.Errorf(UNUSED, name, param)
		}
		_, err := anchored(cmd.Params[param])
		if err != nil {
			return fmt.Errorf(BAD_REGEX, name, param, err)
		}
	}
	return nil
}

// Asks reports whether the user must approve every run.
func (cmd Command) Asks() bool {
	return cmd.Approve != APPROVE_ALLOW
}

// Argv checks the values, exactly one per parameter, and returns the
// command with them in place.
func (cmd Command) Argv(values map[string]string) ([]string, error) {
	for param := range values {
		_, declared := cmd.Params[param]
		if !declared {
			return nil, fmt.Errorf(UNKNOWN_PARAM, param)
		}
	}
	for _, param := range slices.Sorted(maps.Keys(cmd.Params)) {
		err := checkValue(param, cmd.Params[param], values)
		if err != nil {
			return nil, err
		}
	}
	argv := make([]string, 0, len(cmd.Run))
	for _, word := range cmd.Run {
		param, isParam := placeholder(word)
		if isParam {
			word = values[param]
		}
		argv = append(argv, word)
	}
	return argv, nil
}

func checkValue(param string, pattern string, values map[string]string) error {
	value, given := values[param]
	if !given {
		return fmt.Errorf(MISSING_VALUE, param)
	}
	if !SafeWord(value) || strings.HasPrefix(value, OPTION_PREFIX) || len(value) > MAX_VALUE_LEN {
		return fmt.Errorf(UNSAFE_VALUE, param, MAX_VALUE_LEN)
	}
	matcher, err := anchored(pattern)
	if err != nil {
		return err
	}
	if !matcher.MatchString(value) {
		return fmt.Errorf(NO_MATCH, param, value, pattern)
	}
	return nil
}

// Wire is what Augur sends to augur-gate: the name, then name=value pairs
// in a fixed order. Every part is a safe word, so it needs no quoting.
func Wire(call Call) string {
	words := []string{call.Name}
	for _, param := range slices.Sorted(maps.Keys(call.Values)) {
		words = append(words, param+WIRE_ASSIGN+call.Values[param])
	}
	return strings.Join(words, WIRE_SEPARATOR)
}

// ParseWire reads what Wire wrote. The values are checked later by Argv.
func ParseWire(line string) (Call, error) {
	words := strings.Fields(line)
	if len(words) == 0 {
		return Call{}, errors.New(EMPTY_WIRE)
	}
	call := Call{Name: words[0], Values: map[string]string{}}
	for _, word := range words[1:] {
		param, value, found := strings.Cut(word, WIRE_ASSIGN)
		if !found || param == "" {
			return Call{}, fmt.Errorf(BAD_WIRE_PARAM, word)
		}
		_, seen := call.Values[param]
		if seen {
			return Call{}, fmt.Errorf(DUPLICATE_PARAM, param)
		}
		call.Values[param] = value
	}
	return call, nil
}

// Direct wraps argv for a server without augur-gate: killed with its whole
// process group after the timeout, lowest CPU and IO priority, process and
// memory limits. Every word is safe, so the remote shell runs it unchanged.
func Direct(argv []string, limits Limits) []string {
	return slices.Concat([]string{
		TIMEOUT_BIN, KILL_AFTER, KILL_AFTER_S, strconv.Itoa(limits.TimeoutS),
		NICE_BIN, NICE_FLAG, NICE_LOWEST,
		IONICE_BIN, IONICE_CLASS, IONICE_IDLE,
		PRLIMIT_BIN, fmt.Sprintf(PRLIMIT_PROCS, limits.Procs), fmt.Sprintf(PRLIMIT_AS, limits.MemoryMB*BYTES_PER_MB),
	}, argv)
}

// WithDefaults fills unset limits.
func (limits Limits) WithDefaults() Limits {
	if limits.TimeoutS <= 0 {
		limits.TimeoutS = DEFAULT_TIMEOUT_S
	}
	if limits.Procs <= 0 {
		limits.Procs = DEFAULT_PROCS
	}
	if limits.MemoryMB <= 0 {
		limits.MemoryMB = DEFAULT_MEMORY_MB
	}
	return limits
}

func placeholder(word string) (string, bool) {
	inner, opened := strings.CutPrefix(word, PLACEHOLDER_OPEN)
	param, closed := strings.CutSuffix(inner, PLACEHOLDER_CLOSE)
	return param, opened && closed && param != ""
}

func anchored(pattern string) (*regexp.Regexp, error) {
	return regexp.Compile(fmt.Sprintf(ANCHOR_FORMAT, pattern))
}
