package proxy

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"

	"github.com/D-Modem/webone-go/internal/config"
)

// sharedNet is 100.64.0.0/10 (shared address space, CGNAT).
var sharedNet = netip.MustParsePrefix("100.64.0.0/10")

// thisNet is 0.0.0.0/8 ("this network").
var thisNet = netip.MustParsePrefix("0.0.0.0/8")

// isLocalDest tells if a is a loopback, private, link-local, shared
// (CGNAT), unspecified or multicast address.
func isLocalDest(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() ||
		a.IsInterfaceLocalMulticast() || a.IsMulticast() || a.IsUnspecified() ||
		sharedNet.Contains(a) || thisNet.Contains(a)
}

// destGuard decides which addresses the proxy can connect to for its
// clients. The check is done on the resolved address when the connection
// starts, so a name that resolves to a local address is refused too.
type destGuard struct {
	allowLocal bool
	allowed    []netip.Prefix
}

// newDestGuard makes the guard from [Server] AllowLocalDestinations and
// [LocalDestinationWhiteList].
func newDestGuard(cfg *config.Config) *destGuard {
	return &destGuard{allowLocal: cfg.AllowLocalDestinations, allowed: cfg.LocalDestinationWhiteList}
}

// check gives an error when the proxy must not connect to a.
func (g *destGuard) check(a netip.Addr) error {
	a = a.Unmap()
	if g == nil || g.allowLocal || !isLocalDest(a) {
		return nil
	}
	for _, p := range g.allowed {
		if p.Contains(a) {
			return nil
		}
	}
	return fmt.Errorf("connection to local address %s is not permitted (see AllowLocalDestinations and [LocalDestinationWhiteList])", a)
}

// control is the net.Dialer Control function that applies check to each
// address that the dialer tries.
func (g *destGuard) control(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("cannot read address %q: %v", address, err)
	}
	return g.check(ap.Addr())
}

// trustedProxyAddrs gives the "host:port" of each upper proxy that the
// configuration or the environment names. The proxy can always connect
// to them, also when they have local addresses.
func trustedProxyAddrs(proxy func(*http.Request) (*url.URL, error)) map[string]bool {
	m := map[string]bool{}
	if proxy == nil {
		return m
	}
	for _, target := range []string{"http://example.com/", "https://example.com/"} {
		req, err := http.NewRequest("GET", target, nil)
		if err != nil {
			continue
		}
		pu, err := proxy(req)
		if err != nil || pu == nil || pu.Host == "" {
			continue
		}
		m[proxyHostPort(pu)] = true
	}
	return m
}

// proxyHostPort gives "host:port" of a proxy URL, with the default port
// of its scheme when the URL has none.
func proxyHostPort(u *url.URL) string {
	if u.Port() != "" {
		return u.Host
	}
	port := "80"
	switch u.Scheme {
	case "https":
		port = "443"
	case "socks5", "socks5h":
		port = "1080"
	}
	return net.JoinHostPort(u.Hostname(), port)
}

// dialContext connects to addr for a client. A connection to a configured
// upper proxy uses the trusted dialer; all other connections use the
// guarded dialer.
func (u *upstream) dialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	if u.proxyAddrs[addr] {
		return u.trusted.DialContext(ctx, network, addr)
	}
	return u.dialer.DialContext(ctx, network, addr)
}
