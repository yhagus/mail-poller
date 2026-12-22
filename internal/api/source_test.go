package api

import (
	"net"
	"net/netip"
	"strings"
	"testing"
)

// FuzzParseAddr covers X-Forwarded-For entries, which any caller can write.
func FuzzParseAddr(f *testing.F) {
	for _, seed := range []string{
		"203.0.113.1", "203.0.113.1:4711", "[203.0.113.1]", "2001:db8::1", "[2001:db8::1]", "[2001:db8::1]:4711",
		"::ffff:203.0.113.1", "[::ffff:203.0.113.1]:80", "fe80::1%eth0", "[fe80::1%eth0]:80",
		"", "unknown", "_hidden", "203.0.113.1:port", "203.0.113.256", "[]", "[::1", ":80",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		addr, ok := parseAddr(text)
		if !ok {
			if addr.IsValid() {
				t.Fatalf("parseAddr(%q) = %v, false, want the zero Addr", text, addr)
			}
			return
		}
		// One address must have one form, or a caller could be counted as several.
		if !addr.IsValid() || addr.Is4In6() || addr.Zone() != "" {
			t.Fatalf("parseAddr(%q) = %v, want a plain IPv4 or IPv6 address", text, addr)
		}
		for _, same := range []string{addr.String(), netip.AddrPortFrom(addr, 80).String()} {
			if got, ok := parseAddr(same); !ok || got != addr {
				t.Errorf("parseAddr(%q) = %v, %t, want %v, true", same, got, ok, addr)
			}
		}
	})
}

// FuzzIsLocalHost covers the Host header. A host wrongly taken for local would
// lose the Secure mark on its session cookie.
func FuzzIsLocalHost(f *testing.F) {
	for _, seed := range []string{
		"localhost", "LOCALHOST:8080", "127.0.0.1", "127.0.0.1:8080", "127.9.9.9", "::1", "[::1]", "[::1]:8080",
		"[::ffff:127.0.0.1]:80", "", ":80", "localhost.example.com", "127.0.0.1.example.com", "example.com:80",
		"192.0.2.10:8080", "[2001:db8::1]:80", "0.0.0.0", "localhost:", "localhost@example.com",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, hostport string) {
		if !isLocalHost(hostport) {
			return
		}
		name, _, _ := strings.Cut(hostport, ":")
		if strings.EqualFold(name, "localhost") {
			return
		}
		// Anything else has to be a loopback address to the net package as well.
		host, _, err := net.SplitHostPort(hostport)
		if err != nil {
			host = strings.Trim(hostport, "[]")
		}
		host, _, _ = strings.Cut(host, "%")
		if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
			t.Errorf("isLocalHost(%q) = true, want false", hostport)
		}
	})
}
