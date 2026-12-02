package config

import (
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

// DefaultMaxBodySize is the default of [Server] MaxBodySize: 32 MiB.
const DefaultMaxBodySize = 32 << 20

// DefaultConnectPorts are the CONNECT ports that the proxy accepts when
// [SecureProxy] ConnectPorts is not set.
var DefaultConnectPorts = []int{443}

// ListenAddr gives the address that the proxy listens on. When IP is not
// set, the proxy listens on 127.0.0.1 only. Set IP=0.0.0.0 (or IP=::) to
// listen on all interfaces.
func (c *Config) ListenAddr() string {
	host := "127.0.0.1"
	if c.IP != nil {
		host = c.IP.String()
	}
	return net.JoinHostPort(host, strconv.Itoa(c.Port))
}

// ConnectPortAllowed tells if a CONNECT request to port is permitted.
// Port 443 is always permitted.
func (c *Config) ConnectPortAllowed(port int) bool {
	if port == 443 || c.ConnectAnyPort {
		return true
	}
	ports := c.ConnectPorts
	if ports == nil {
		ports = DefaultConnectPorts
	}
	for _, p := range ports {
		if p == port {
			return true
		}
	}
	return false
}

// ParsePrefix reads an IP list entry: an address ("192.168.0.5"), a
// CIDR range ("192.168.0.0/24") or, as in older configuration files, the
// start of an IPv4 address that ends with a dot ("192.168.0.").
func ParsePrefix(s string) (netip.Prefix, error) {
	s = strings.TrimSpace(s)
	if strings.Contains(s, "/") {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			return netip.Prefix{}, err
		}
		return netip.PrefixFrom(p.Addr().Unmap(), unmapBits(p)).Masked(), nil
	}
	if strings.HasSuffix(s, ".") && !strings.Contains(s, ":") {
		parts := strings.Split(strings.TrimSuffix(s, "."), ".")
		if len(parts) >= 1 && len(parts) <= 3 {
			full := make([]string, 4)
			copy(full, parts)
			for i := len(parts); i < 4; i++ {
				full[i] = "0"
			}
			if a, err := netip.ParseAddr(strings.Join(full, ".")); err == nil {
				return netip.PrefixFrom(a, 8*len(parts)), nil
			}
		}
		return netip.Prefix{}, fmt.Errorf("%q is not an IP address or range", s)
	}
	a, err := netip.ParseAddr(strings.Trim(s, "[]"))
	if err != nil {
		return netip.Prefix{}, err
	}
	a = a.Unmap()
	return netip.PrefixFrom(a, a.BitLen()), nil
}

// unmapBits gives the prefix length for p after an IPv4-mapped IPv6
// address is changed to IPv4.
func unmapBits(p netip.Prefix) int {
	if p.Addr().Is4In6() {
		if b := p.Bits() - 96; b >= 0 {
			return b
		}
		return 0
	}
	return p.Bits()
}

// PrefixesContain tells if ip is in one of the ranges in list.
func PrefixesContain(list []netip.Prefix, ip net.IP) bool {
	a, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	a = a.Unmap()
	for _, p := range list {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// ParseSize reads a size in bytes, with an optional K, M or G suffix
// (1024-based). "0" means no limit.
func ParseSize(s string) (int64, error) {
	s = strings.ToUpper(strings.TrimSpace(s))
	s = strings.TrimSuffix(s, "B")
	mul := int64(1)
	switch {
	case strings.HasSuffix(s, "K"):
		mul, s = 1<<10, strings.TrimSuffix(s, "K")
	case strings.HasSuffix(s, "M"):
		mul, s = 1<<20, strings.TrimSuffix(s, "M")
	case strings.HasSuffix(s, "G"):
		mul, s = 1<<30, strings.TrimSuffix(s, "G")
	}
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || n < 0 || n > (1<<62)/mul {
		return 0, fmt.Errorf("%q is not a size", s)
	}
	return n * mul, nil
}

// HostRule is one entry of [UrlBlackList] or [UrlWhiteList]: a host name
// with an optional port and an optional path prefix.
type HostRule struct {
	Host string // lower case, without a leading dot
	Port string // "" for any port
	Path string // "" for any path; else the path starts with it
}

// ParseHostRule reads a URL list entry such as "example.com",
// ".example.com", "http://example.com/dir/" or "example.com:8080".
func ParseHostRule(s string) (HostRule, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	hostPort, path := s, ""
	if i := strings.IndexByte(s, '/'); i >= 0 {
		hostPort, path = s[:i], s[i:]
		if path == "/" {
			path = ""
		}
	}
	hostPort = strings.TrimPrefix(strings.TrimPrefix(hostPort, "*"), ".")
	host, port := hostPort, ""
	if h, p, err := net.SplitHostPort(hostPort); err == nil {
		host, port = h, p
	}
	host = strings.Trim(host, "[]")
	if host == "" {
		return HostRule{}, false
	}
	return HostRule{Host: host, Port: port, Path: path}, true
}

// Match tells if the rule covers host, port and path. The host matches
// when it is the same name, or a sub-domain of it ("www.example.com" for
// "example.com"). It does not match "example.com.example.net".
func (r HostRule) Match(host, port, path string) bool {
	host = strings.TrimSuffix(strings.ToLower(strings.Trim(host, "[]")), ".")
	if host != r.Host && !strings.HasSuffix(host, "."+r.Host) {
		return false
	}
	if r.Port != "" && r.Port != port {
		return false
	}
	return r.Path == "" || strings.HasPrefix(path, r.Path)
}

// HostListed tells if u is covered by one of the rules.
func HostListed(u *url.URL, rules []HostRule) bool {
	if u == nil {
		return false
	}
	port := u.Port()
	if port == "" {
		switch strings.ToLower(u.Scheme) {
		case "http":
			port = "80"
		case "https":
			port = "443"
		case "ftp":
			port = "21"
		}
	}
	path := u.EscapedPath()
	if u.RawQuery != "" {
		path += "?" + u.RawQuery
	}
	for _, r := range rules {
		if r.Match(u.Hostname(), port, path) {
			return true
		}
	}
	return false
}

// HostPortListed tells if a "host:port" CONNECT target is covered by one
// of the rules. Rules with a path do not match a CONNECT target.
func HostPortListed(target string, rules []HostRule) bool {
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		host, port = target, ""
	}
	for _, r := range rules {
		if r.Path == "" && r.Match(host, port, "") {
			return true
		}
	}
	return false
}
