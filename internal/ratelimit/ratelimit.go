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
// Only failures count, so parallel callers with correct credentials can share an
// address.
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

// Try runs check, which reports whether the credentials are correct, and counts a
// failure against addr when they aren't. A blocked addr doesn't get to run check:
// wait is then how long it stays blocked, and 0 otherwise.
//
// Checks run one at a time, so simultaneous guesses can't pass the limit together.
// A check must therefore be quick, and must not use the Limiter.
func (l *Limiter) Try(addr netip.Addr, check func() bool) (correct bool, wait time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	key, now := source(addr), l.now()
	seen, known := l.sources[key]
	if !now.Before(seen.endsAt) {
		seen = failures{endsAt: now.Add(l.window)}
	}
	if seen.count >= l.maxFailures {
		return false, seen.endsAt.Sub(now)
	}
	if check() {
		return true, 0
	}

	if !known && len(l.sources) >= maxSources {
		l.forgetOldest()
	}
	seen.count++
	l.sources[key] = seen
	return false, 0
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
