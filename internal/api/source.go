package api

import (
	"net/http"
	"net/netip"
	"slices"
	"strings"
)

// sourceAddr returns the address a request really came from. Each proxy appends
// the address it saw to X-Forwarded-For, so the header is read from the right and
// only for as long as the address that wrote the entry is a trusted proxy.
// Anything further left could be made up by the caller.
func (a *API) sourceAddr(r *http.Request) netip.Addr {
	// The server always sets RemoteAddr to an address with a port. If it ever didn't,
	// the zero Addr would match no trusted proxy, so the header would be ignored.
	source, _ := parseAddr(r.RemoteAddr)
	forwarded := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for _, entry := range slices.Backward(forwarded) {
		if !a.isTrustedProxy(source) {
			break
		}
		addr, ok := parseAddr(strings.TrimSpace(entry))
		if !ok {
			break
		}
		source = addr
	}
	return source
}

func (a *API) isTrustedProxy(addr netip.Addr) bool {
	return slices.ContainsFunc(a.trustedProxies, func(proxy netip.Prefix) bool {
		return proxy.Contains(addr)
	})
}

// parseAddr reads an IP address with or without a port. An IPv4 address written
// in IPv6 notation comes back as IPv4, so that it matches either way.
func parseAddr(text string) (netip.Addr, bool) {
	addr, err := netip.ParseAddr(strings.Trim(text, "[]"))
	if err != nil {
		withPort, err := netip.ParseAddrPort(text)
		if err != nil {
			return netip.Addr{}, false
		}
		addr = withPort.Addr()
	}
	return addr.Unmap().WithZone(""), true
}
