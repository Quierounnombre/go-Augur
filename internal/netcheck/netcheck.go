// Package netcheck holds the rules every network tool applies before a
// single packet leaves: https only, exact allowlist, public addresses only.
package netcheck

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strings"
)

// CheckURL accepts only plain https URLs on the default port and returns
// the host to check against the allowlist.
func CheckURL(raw string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("bad URL: %w", err)
	}
	if parsed.Scheme != HTTPS_SCHEME {
		return "", errors.New("only https URLs are allowed")
	}
	if parsed.User != nil {
		return "", errors.New("URLs with credentials are not allowed")
	}
	if parsed.Port() != "" && parsed.Port() != HTTPS_PORT {
		return "", errors.New("only the default https port is allowed")
	}
	host := Normalize(parsed.Hostname())
	if host == "" {
		return "", errors.New("URL has no host")
	}
	return host, nil
}

// Normalize lowercases a host and drops a trailing dot.
func Normalize(host string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), TRAILING_DOT)
}

// Allowed reports whether host is listed exactly; subdomains are not implied.
func Allowed(host string, list []string) bool {
	wanted := Normalize(host)
	return slices.ContainsFunc(list, func(entry string) bool {
		return Normalize(entry) == wanted
	})
}

// IsPublic reports whether an address may be contacted by http_get.
func IsPublic(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsValid() || addr.IsLoopback() || addr.IsPrivate() || addr.IsUnspecified() {
		return false
	}
	if addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() || addr.IsInterfaceLocalMulticast() {
		return false
	}
	for _, prefix := range blockedPrefixes() {
		network, err := netip.ParsePrefix(prefix)
		if err != nil || network.Contains(addr) {
			return false
		}
	}
	return true
}

// PickPublic returns the first public address, refusing when there is
// none, so a name resolving to the LAN is never reached.
func PickPublic(host string, addrs []net.IPAddr) (netip.Addr, error) {
	for _, candidate := range addrs {
		addr, ok := netip.AddrFromSlice(candidate.IP)
		if ok && IsPublic(addr) {
			return addr.Unmap(), nil
		}
	}
	return netip.Addr{}, fmt.Errorf("%s does not resolve to a public address", host)
}

// FirstAddr returns the first resolved address, for hosts the user listed
// explicitly (ping), where private addresses are expected.
func FirstAddr(host string, addrs []net.IPAddr) (netip.Addr, error) {
	for _, candidate := range addrs {
		addr, ok := netip.AddrFromSlice(candidate.IP)
		if ok {
			return addr.Unmap(), nil
		}
	}
	return netip.Addr{}, fmt.Errorf("%s did not resolve", host)
}

// ResolveFlag pins curl to a checked address: host:443:addr.
func ResolveFlag(host string, addr netip.Addr) string {
	ip := addr.String()
	if addr.Is6() {
		ip = "[" + ip + "]"
	}
	return host + PORT_SEP + HTTPS_PORT + PORT_SEP + ip
}
