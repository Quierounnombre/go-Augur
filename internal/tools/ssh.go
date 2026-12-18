package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"augur/internal/config"
	"augur/internal/remote"
	"augur/internal/runner"
)

// handleSSHCommands shows the model everything it may run, and nothing else.
func handleSSHCommands(_ context.Context, env *Env, _ json.RawMessage) (string, error) {
	err := requireTrusted(env)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	for _, name := range slices.Sorted(maps.Keys(env.Config.SSH.Hosts)) {
		host := env.Config.SSH.Hosts[name]
		fmt.Fprintf(&out, SSH_HOST_LINE, name, host.User, host.Address, host.Port, host.TimeoutS)
		for _, command := range slices.Sorted(maps.Keys(host.Commands)) {
			describeCommand(&out, command, host.Commands[command])
		}
	}
	return out.String(), nil
}

func describeCommand(out *strings.Builder, name string, command remote.Command) {
	approval := SSH_RUNS
	if command.Asks() {
		approval = SSH_ASKS
	}
	fmt.Fprintf(out, SSH_COMMAND_LINE, name, strings.Join(command.Run, WORD_SEPARATOR), approval)
	for _, param := range slices.Sorted(maps.Keys(command.Params)) {
		fmt.Fprintf(out, SSH_PARAM_LINE, param, command.Params[param])
	}
}

// handleSSHRun runs one configured command. The model picks names and
// parameter values; the command line and every ssh option are Augur's.
func handleSSHRun(ctx context.Context, env *Env, args json.RawMessage) (string, error) {
	err := requireTrusted(env)
	if err != nil {
		return "", err
	}
	var input struct {
		Host    string            `json:"host"`
		Command string            `json:"command"`
		Params  map[string]string `json:"params"`
	}
	err = decode(args, &input)
	if err != nil {
		return "", err
	}
	host, found := env.Config.SSH.Hosts[input.Host]
	if !found {
		return "", fmt.Errorf(SSH_UNKNOWN_HOST, input.Host)
	}
	command, found := host.Commands[input.Command]
	if !found {
		return "", fmt.Errorf(SSH_UNKNOWN_COMMAND, input.Command, input.Host)
	}
	argv, err := command.Argv(input.Params)
	if err != nil {
		return "", err
	}
	if command.Asks() {
		approved, answer := env.confirm(fmt.Sprintf(SSH_QUESTION, input.Host, strings.Join(argv, WORD_SEPARATOR), YES_NO_SUFFIX))
		if !approved {
			return "", errors.New(answer)
		}
	}
	line := remoteLine(host, remote.Call{Name: input.Command, Values: input.Params}, argv)
	timeout := time.Duration(host.TimeoutS)*time.Second + SSH_MARGIN
	return env.runFor(ctx, runner.Request{Binary: runner.SSH, Args: sshArgs(host, line), Timeout: timeout})
}

// remoteLine is what the server receives: the call for augur-gate, or the
// wrapped command for the remote shell.
func remoteLine(host config.SSHHost, request remote.Call, argv []string) string {
	if host.Gate {
		return remote.Wire(request)
	}
	return strings.Join(remote.Direct(argv, host.Limits), WORD_SEPARATOR)
}

// sshArgs: -F /dev/null keeps ~/.ssh/config out (no ProxyCommand,
// LocalCommand or ControlPersist); only the configured key and known_hosts
// are used; nothing is forwarded; no terminal; never prompts.
func sshArgs(host config.SSHHost, line string) []string {
	args := []string{SSH_FLAG_CONFIG, DEV_NULL}
	for _, option := range sshOptions(host) {
		args = append(args, SSH_FLAG_OPTION, option)
	}
	return append(args,
		SSH_FLAG_IDENTITY, host.Identity,
		SSH_FLAG_PORT, strconv.Itoa(host.Port),
		SSH_FLAG_USER, host.User,
		END_OF_FLAGS, host.Address, line)
}
