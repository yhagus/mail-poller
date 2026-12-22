// Package ratelimit slows down password guessing by counting failed attempts per
// source address.
package ratelimit

import (
	"net/netip"
	"sync"
	"time"
)

// maxSources bounds the memory of one Limiter.
const maxSources = 10_000

// ipv6NetworkBits is the network size counted as one source. A single IPv6 host
// usually controls a whole /64.
const ipv6NetworkBits = 64

// Limiter blocks a source address after too many failures. It is safe for
// concurrent use.
//
// Call Blocked before checking credentials and Failed after a wrong one. Correct
// credentials are never counted, so parallel valid callers can share an address.
type Limiter struct {
	maxFailures int
	window      time.Duration
	now         func() time.Time

	mu      sync.Mutex
	sources map[netip.Prefix]failures
}

// failures counts one source's failures in the window that ends at endsAt.
type failures struct {
	count  int
	endsAt time.Time
}

// New returns a Limiter that blocks an address once it has maxFailures failures,
// until window has passed since the first of them.
func New(maxFailures int, window time.Duration, now func() time.Time) *Limiter {
	return &Limiter{
		maxFailures: maxFailures,
		window:      window,
		now:         now,
		sources:     make(map[netip.Prefix]failures),
	}
}

// Blocked returns how long addr stays blocked, or 0 when it may try.
func (l *Limiter) Blocked(addr netip.Addr) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	seen := l.sources[source(addr)]
	if seen.count < l.maxFailures {
		return 0
	}
	return max(0, seen.endsAt.Sub(l.now()))
}

// Failed counts one failure against addr.
func (l *Limiter) Failed(addr netip.Addr) {
	l.mu.Lock()
	defer l.mu.Unlock()
	key, now := source(addr), l.now()
	seen, known := l.sources[key]
	if !known && len(l.sources) >= maxSources {
		l.forgetOldest()
	}
	if !now.Before(seen.endsAt) {
		seen = failures{endsAt: now.Add(l.window)}
	}
	seen.count++
	l.sources[key] = seen
}

// forgetOldest drops the source whose window ends first, which is an expired one
// if there is any. The caller holds the lock.
func (l *Limiter) forgetOldest() {
	var oldest netip.Prefix
	var endsAt time.Time
	for key, seen := range l.sources {
		if endsAt.IsZero() || seen.endsAt.Before(endsAt) {
			oldest, endsAt = key, seen.endsAt
		}
	}
	delete(l.sources, oldest)
}

// source returns the network that addr is counted under.
func source(addr netip.Addr) netip.Prefix {
	bits := addr.BitLen()
	if addr.Is6() {
		bits = ipv6NetworkBits
	}
	return netip.PrefixFrom(addr, bits).Masked()
}
