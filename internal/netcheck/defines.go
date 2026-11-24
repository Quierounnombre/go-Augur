package netcheck

const (
	HTTPS_SCHEME = "https"
	HTTPS_PORT   = "443"
	TRAILING_DOT = "."
	PORT_SEP     = ":"
)

// blockedPrefixes are never reachable by http_get, even when DNS points an
// allowed name at them.
func blockedPrefixes() []string {
	return []string{
		"0.0.0.0/8",
		"100.64.0.0/10",
		"192.0.0.0/24",
		"198.18.0.0/15",
		"240.0.0.0/4",
		"64:ff9b::/96",
	}
}
