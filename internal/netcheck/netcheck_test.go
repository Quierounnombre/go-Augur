package netcheck

import (
	"net"
	"net/netip"
	"strings"
	"testing"
)

func TestCheckURL(t *testing.T) {
	good := map[string]string{
		"https://pkg.go.dev/net/http":    "pkg.go.dev",
		"https://PKG.go.dev./x":          "pkg.go.dev",
		"https://github.com:443/a?b=c#d": "github.com",
		"https://[2001:db8::1]/":         "2001:db8::1",
	}
	for raw, want := range good {
		host, err := CheckURL(raw)
		if err != nil || host != want {
			t.Errorf("CheckURL(%q) = %q, %v; want %q", raw, host, err, want)
		}
	}
	bad := []string{
		"http://pkg.go.dev",
		"file:///etc/passwd",
		"https://user:pass@github.com/",
		"https://github.com:8443/",
		"https:///nohost",
		"ftp://github.com/",
		"pkg.go.dev",
		"https://%zz",
	}
	for _, raw := range bad {
		if host, err := CheckURL(raw); err == nil {
			t.Errorf("CheckURL(%q) accepted, host %q", raw, host)
		}
	}
}

func TestAllowedIsExact(t *testing.T) {
	list := []string{"pkg.go.dev", "GitHub.com."}
	cases := map[string]bool{
		"pkg.go.dev":        true,
		"github.com":        true,
		"api.github.com":    false,
		"pkg.go.dev.evil.x": false,
		"go.dev":            false,
	}
	for host, want := range cases {
		if got := Allowed(host, list); got != want {
			t.Errorf("Allowed(%q) = %v", host, got)
		}
	}
}

func TestIsPublic(t *testing.T) {
	cases := map[string]bool{
		"140.82.121.4":    true,
		"2606:4700::1111": true,
		"127.0.0.1":       false,
		"10.1.2.3":        false,
		"172.16.0.1":      false,
		"192.168.1.1":     false,
		"169.254.169.254": false,
		"100.64.0.1":      false,
		"0.0.0.0":         false,
		"::1":             false,
		"fe80::1":         false,
		"fd00::1":         false,
		"::ffff:10.0.0.1": false,
		"224.0.0.1":       false,
	}
	for raw, want := range cases {
		if got := IsPublic(netip.MustParseAddr(raw)); got != want {
			t.Errorf("IsPublic(%s) = %v", raw, got)
		}
	}
}

func TestPickPublicSkipsPrivate(t *testing.T) {
	addrs := []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}, {IP: net.ParseIP("140.82.121.4")}}
	addr, err := PickPublic("github.com", addrs)
	if err != nil || addr.String() != "140.82.121.4" {
		t.Fatalf("%v %v", addr, err)
	}
	_, err = PickPublic("evil.example", []net.IPAddr{{IP: net.ParseIP("192.168.1.1")}})
	if err == nil || !strings.Contains(err.Error(), "public") {
		t.Fatalf("private-only name accepted: %v", err)
	}
	private, err := FirstAddr("janus.local", []net.IPAddr{{IP: net.ParseIP("192.168.1.10")}})
	if err != nil || private.String() != "192.168.1.10" {
		t.Fatalf("%v %v", private, err)
	}
}

func TestResolveFlag(t *testing.T) {
	if got := ResolveFlag("a.dev", netip.MustParseAddr("1.2.3.4")); got != "a.dev:443:1.2.3.4" {
		t.Error(got)
	}
	if got := ResolveFlag("a.dev", netip.MustParseAddr("2001:db8::1")); got != "a.dev:443:[2001:db8::1]" {
		t.Error(got)
	}
}
