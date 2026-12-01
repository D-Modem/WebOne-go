package config

import (
	"net"
	"net/url"
	"os"
	"testing"
)

func TestListenAddrDefaultsToLoopback(t *testing.T) {
	c := load(t, "[Server]\nPort=8080\n")
	if got := c.ListenAddr(); got != "127.0.0.1:8080" {
		t.Errorf("default listen address: %s", got)
	}
	c = load(t, "[Server]\nPort=8080\nIP=0.0.0.0\n")
	if got := c.ListenAddr(); got != "0.0.0.0:8080" {
		t.Errorf("IP=0.0.0.0: %s", got)
	}
}

func TestIPListsUseRanges(t *testing.T) {
	c := load(t, "[IpWhiteList]\n10.0.0.1\n192.168.5.0/24\n172.16.\nnot-an-ip\n[IpBanList]\n192.168.5.7\n")
	cases := map[string]bool{
		"10.0.0.1":    true,
		"110.0.0.1":   false,
		"10.0.0.10":   false,
		"192.168.5.9": true,
		"192.168.50.": false,
		"172.16.9.9":  true,
		"172.17.0.1":  false,
	}
	for ip, want := range cases {
		if got := PrefixesContain(c.IpWhiteList, net.ParseIP(ip)); got != want {
			t.Errorf("white list %s: %v", ip, got)
		}
	}
	if !PrefixesContain(c.IpBanList, net.ParseIP("::ffff:192.168.5.7")) {
		t.Error("IPv4-mapped address not found in the ban list")
	}
	if PrefixesContain(c.IpBanList, net.ParseIP("192.168.5.70")) {
		t.Error("ban list matched a longer address")
	}
}

func TestURLListsMatchHosts(t *testing.T) {
	c := load(t, "[UrlWhiteList]\nexample.com\nhttp://files.example.net/pub/\n")
	cases := map[string]bool{
		"http://example.com/":                    true,
		"http://www.example.com/a":               true,
		"http://example.com.example.org/":        false,
		"http://notexample.com/":                 false,
		"http://other.org/?u=example.com":        false,
		"http://files.example.net/pub/a.zip":     true,
		"http://files.example.net/private/a.zip": false,
	}
	for raw, want := range cases {
		u, _ := url.Parse(raw)
		if got := HostListed(u, c.UrlWhiteList); got != want {
			t.Errorf("%s: %v", raw, got)
		}
	}
	if !HostPortListed("mail.example.com:993", c.UrlWhiteList) || HostPortListed("example.org:443", c.UrlWhiteList) {
		t.Error("CONNECT target matching")
	}
}

func TestConnectPorts(t *testing.T) {
	c := load(t, "")
	if !c.ConnectPortAllowed(443) || c.ConnectPortAllowed(25) {
		t.Error("default CONNECT ports")
	}
	c = load(t, "[SecureProxy]\nConnectPorts=993, 6697\n")
	if !c.ConnectPortAllowed(443) || !c.ConnectPortAllowed(993) || c.ConnectPortAllowed(22) {
		t.Error("ConnectPorts list")
	}
	c = load(t, "[SecureProxy]\nConnectPorts=*\n")
	if !c.ConnectPortAllowed(22) {
		t.Error("ConnectPorts=*")
	}
}

func TestMaxBodySize(t *testing.T) {
	if c := load(t, ""); c.MaxBodySize != DefaultMaxBodySize {
		t.Errorf("default: %d", c.MaxBodySize)
	}
	if c := load(t, "[Server]\nMaxBodySize=8M\n"); c.MaxBodySize != 8<<20 {
		t.Errorf("8M: %d", c.MaxBodySize)
	}
	if c := load(t, "[Server]\nMaxBodySize=0\n"); c.MaxBodySize != 0 {
		t.Errorf("0: %d", c.MaxBodySize)
	}
}

func TestExpandRuntimeSkipsEnvironment(t *testing.T) {
	os.Setenv("WEBONE_TEST_SECRET", "hidden")
	defer os.Unsetenv("WEBONE_TEST_SECRET")
	v := NewVars()
	v.Set("Name", "value")
	if got := ExpandRuntime("%Name% %WEBONE_TEST_SECRET% $WEBONE_TEST_SECRET", nil, v); got != "value %WEBONE_TEST_SECRET% $WEBONE_TEST_SECRET" {
		t.Errorf("runtime expansion: %q", got)
	}
	if got := Expand("%WEBONE_TEST_SECRET%", nil, nil); got != "hidden" {
		t.Errorf("configuration expansion: %q", got)
	}
}
