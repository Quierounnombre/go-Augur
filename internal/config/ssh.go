package config

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"augur/internal/remote"
)

// Validate checks what Load cannot fix with a default. Any error stops
// Augur before it runs anything.
func (cfg Config) Validate() error {
	for _, name := range slices.Sorted(maps.Keys(cfg.SSH.Hosts)) {
		err := validateHost(name, cfg.SSH.Hosts[name])
		if err != nil {
			return fmt.Errorf(SSH_HOST_ERROR, name, err)
		}
	}
	return nil
}

func sshDefaults(ssh SSH) SSH {
	hosts := map[string]SSHHost{}
	for name, host := range ssh.Hosts {
		host.Port = orDefault(host.Port, DEFAULT_SSH_PORT)
		host.Limits = host.Limits.WithDefaults()
		if host.KnownHosts == "" {
			host.KnownHosts = DEFAULT_KNOWN_HOSTS
		}
		host.Identity = expandOrKeep(host.Identity)
		host.KnownHosts = expandOrKeep(host.KnownHosts)
		hosts[name] = host
	}
	return SSH{Hosts: hosts}
}

// expandOrKeep expands ~/; a failure leaves the path relative, which
// validation then refuses.
func expandOrKeep(path string) string {
	expanded, err := expandHome(path)
	if err != nil {
		return path
	}
	return expanded
}

// validateHost: the address and user go on ssh's command line and the
// commands, in direct mode, through the server's shell.
func validateHost(name string, host SSHHost) error {
	if !remote.ValidName(name) {
		return errors.New(BAD_HOST_NAME)
	}
	if !plainWord(host.Address) || strings.Contains(host.Address, USER_HOST_SEPARATOR) {
		return fmt.Errorf(BAD_ADDRESS, host.Address)
	}
	if !plainWord(host.User) || strings.Contains(host.User, USER_HOST_SEPARATOR) {
		return fmt.Errorf(BAD_USER, host.User)
	}
	if host.Port > MAX_PORT {
		return fmt.Errorf(BAD_PORT, host.Port)
	}
	if !filepath.IsAbs(host.Identity) {
		return errors.New(NO_IDENTITY)
	}
	if strings.HasPrefix(host.Identity, NIX_STORE) {
		return fmt.Errorf(KEY_IN_STORE, host.Identity)
	}
	if !filepath.IsAbs(host.KnownHosts) {
		return errors.New(BAD_KNOWN_HOSTS)
	}
	if len(host.Commands) == 0 {
		return errors.New(NO_COMMANDS)
	}
	for _, command := range slices.Sorted(maps.Keys(host.Commands)) {
		err := host.Commands[command].Validate(command, !host.Gate)
		if err != nil {
			return err
		}
	}
	return nil
}

func plainWord(word string) bool {
	return remote.SafeWord(word) && !strings.HasPrefix(word, OPTION_PREFIX)
}
