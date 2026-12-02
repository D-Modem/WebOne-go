package proxy

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestDestGuardRefusesLocalAddresses(t *testing.T) {
	g := &destGuard{allowed: []netip.Prefix{netip.MustParsePrefix("192.168.77.0/24")}}
	refused := []string{"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254",
		"100.64.0.1", "0.0.0.0", "::1", "fe80::1", "fd00::1", "::ffff:127.0.0.1"}
	for _, s := range refused {
		if g.check(netip.MustParseAddr(s)) == nil {
			t.Errorf("%s was permitted", s)
		}
	}
	for _, s := range []string{"93.184.215.14", "2606:4700::1111", "192.168.77.20"} {
		if err := g.check(netip.MustParseAddr(s)); err != nil {
			t.Errorf("%s: %v", s, err)
		}
	}
	if (&destGuard{allowLocal: true}).check(netip.MustParseAddr("127.0.0.1")) != nil {
		t.Error("AllowLocalDestinations=yes did not permit 127.0.0.1")
	}
}

func TestProxyRefusesLocalDestinationByDefault(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "local service")
	}))
	defer site.Close()
	addr, _ := startProxy(t, "[Server]\nAllowLocalDestinations=no\n")
	reply := rawGet(t, addr, "GET "+site.URL+"/ HTTP/1.0\r\n\r\n")
	if strings.Contains(reply, "local service") || !strings.Contains(reply, "not permitted") {
		t.Fatalf("local destination was reached: %q", reply)
	}
	// a local range in [LocalDestinationWhiteList] is permitted
	addr, _ = startProxy(t, "[Server]\nAllowLocalDestinations=no\n[LocalDestinationWhiteList]\n127.0.0.0/8\n")
	reply = rawGet(t, addr, "GET "+site.URL+"/ HTTP/1.0\r\n\r\n")
	if !strings.Contains(reply, "local service") {
		t.Fatalf("white-listed destination: %q", reply)
	}
}

func TestConnectOnlyToPermittedPorts(t *testing.T) {
	addr, _ := startProxy(t, "")
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	fmt.Fprintf(c, "CONNECT example.com:25 HTTP/1.1\r\n\r\n")
	line, _ := bufio.NewReader(c).ReadString('\n')
	if !strings.Contains(line, "502") {
		t.Fatalf("CONNECT to port 25: %q", line)
	}
}

func TestIpWhiteListRange(t *testing.T) {
	addr, _ := startProxy(t, "[IpWhiteList]\n10.0.0.0/8\n")
	reply := rawGet(t, addr, "GET http://example.com/ HTTP/1.0\r\n\r\n")
	if !strings.Contains(reply, "403") && !strings.Contains(reply, "not in the list") {
		t.Fatalf("client outside the white list: %q", reply)
	}
}

func TestHeaderValuesLoseLineEnds(t *testing.T) {
	h := NewHeader()
	h.Add("Location", "/a\r\nSet-Cookie: x=1")
	h.Set("Content-Disposition", "attachment; filename=\"a\nb\"")
	out := h.String()
	if strings.Count(out, "\r\n") != 2 || strings.Contains(out, "\nSet-Cookie") {
		t.Fatalf("header lines: %q", out)
	}
}

func TestRequestHeadLineLimit(t *testing.T) {
	long := "GET /" + strings.Repeat("a", maxHeadLine) + " HTTP/1.0\r\n\r\n"
	if _, err := readRequestHead(bufio.NewReader(strings.NewReader(long))); err != errHeadTooLarge {
		t.Fatalf("long line: %v", err)
	}
	ok := "GET / HTTP/1.0\r\nHost: a\r\n\r\n"
	if lines, err := readRequestHead(bufio.NewReader(strings.NewReader(ok))); err != nil || len(lines) != 2 {
		t.Fatalf("short head: %v %q", err, lines)
	}
}

func TestReadLimited(t *testing.T) {
	r := strings.NewReader("0123456789")
	data, more, err := readLimited(r, 4)
	if err != nil || !more || len(data) != 5 {
		t.Fatalf("limit 4: %q %v %v", data, more, err)
	}
	rest := make([]byte, 10)
	n, _ := r.Read(rest)
	if string(data)+string(rest[:n]) != "0123456789" {
		t.Fatalf("data lost: %q + %q", data, rest[:n])
	}
	data, more, _ = readLimited(strings.NewReader("abc"), 4)
	if more || string(data) != "abc" {
		t.Fatalf("short body: %q %v", data, more)
	}
}

func TestLargeTextBodyIsStreamed(t *testing.T) {
	body := "<html>" + strings.Repeat("modern ", 4000) + "</html>"
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, body)
	}))
	defer site.Close()
	addr, _ := startProxy(t, "[Server]\nMaxBodySize=1K\n[Edit:127.0.0.1]\nAddFind=modern\nAddReplace=old\n")
	reply := rawGet(t, addr, "GET "+site.URL+"/ HTTP/1.0\r\n\r\n")
	_, got, _ := strings.Cut(reply, "\r\n\r\n")
	if got != body {
		t.Fatalf("body over MaxBodySize changed or cut: %d bytes", len(got))
	}
}
