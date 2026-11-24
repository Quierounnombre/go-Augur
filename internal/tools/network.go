package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"slices"

	"augur/internal/netcheck"
	"augur/internal/runner"
)

// handleHTTPGet runs the real curl with fixed flags. The host is checked
// against the allowlist, resolved once, checked to be public, and pinned
// with --resolve, so curl cannot look it up again and land somewhere else.
func handleHTTPGet(ctx context.Context, env *Env, args json.RawMessage) (string, error) {
	err := requireTrusted(env)
	if err != nil {
		return "", err
	}
	var input struct {
		URL string `json:"url"`
	}
	err = decode(args, &input)
	if err != nil {
		return "", err
	}
	host, err := netcheck.CheckURL(input.URL)
	if err != nil {
		return "", err
	}
	if !netcheck.Allowed(host, env.httpAllow()) {
		return "", fmt.Errorf("%s is not an allowed domain; use request_access with kind=http", host)
	}
	addrs, err := env.lookup(ctx, host)
	if err != nil {
		return "", err
	}
	addr, err := netcheck.PickPublic(host, addrs)
	if err != nil {
		return "", err
	}
	return env.run(ctx, runner.CURL, curlArgs(netcheck.ResolveFlag(host, addr), input.URL), nil)
}

// curlArgs: -q must stay first so ~/.curlrc is never read. --noproxy keeps
// curl from handing the name to a proxy, which would resolve it again and
// undo the pinning.
func curlArgs(resolve string, target string) []string {
	return []string{
		"-q", "-sS",
		"--noproxy", "*",
		"--proto", "=https",
		"--max-redirs", "0",
		"--max-time", CURL_MAX_TIME,
		"--max-filesize", CURL_MAX_FILESIZE,
		"--resolve", resolve,
		"-D", "-",
		END_OF_FLAGS, target,
	}
}

// handlePing probes a host the user listed. Private addresses are fine here:
// the list holds the user's own machines. The resolved address is pinned.
func handlePing(ctx context.Context, env *Env, args json.RawMessage) (string, error) {
	err := requireTrusted(env)
	if err != nil {
		return "", err
	}
	var input struct {
		Host string `json:"host"`
	}
	err = decode(args, &input)
	if err != nil {
		return "", err
	}
	host := netcheck.Normalize(input.Host)
	if host == "" {
		return "", errors.New("host is empty")
	}
	if !netcheck.Allowed(host, env.pingAllow()) {
		return "", fmt.Errorf("%s is not an allowed host; use request_access with kind=ping", host)
	}
	addrs, err := env.lookup(ctx, host)
	if err != nil {
		return "", err
	}
	addr, err := netcheck.FirstAddr(host, addrs)
	if err != nil {
		return "", err
	}
	return env.run(ctx, runner.PING, []string{FLAG_CONFIG, PING_COUNT, "-W", PING_WAIT, END_OF_FLAGS, addr.String()}, nil)
}

func (env *Env) lookup(ctx context.Context, host string) ([]net.IPAddr, error) {
	resolver := env.Resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	addrs, err := resolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", host, err)
	}
	return addrs, nil
}

func (env *Env) httpAllow() []string {
	return slices.Concat(env.Config.HTTP.Allow, env.allowHTTP)
}

func (env *Env) pingAllow() []string {
	return slices.Concat(env.Config.Ping.Allow, env.allowPing)
}
