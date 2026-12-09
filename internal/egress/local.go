package egress

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Resolve is what the name of a network subject, host or host:port, resolves to now, on the subject's port; nothing
// for "*", an IP, a network or a name that does not resolve.
func Resolve(ctx context.Context, subject string) []netip.AddrPort {
	host, port, err := net.SplitHostPort(subject)
	if err != nil {
		host, port = subject, "443"
	}
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if _, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil || host == "" || host == "*" || strings.Contains(host, "/") {
		return nil
	}
	if v, ok := local.Load(host); ok {
		return []netip.AddrPort{v.(netip.AddrPort)}
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ips, err := resolve(ctx, host)
	if err != nil {
		return nil
	}
	out := make([]netip.AddrPort, 0, len(ips))
	for _, ip := range ips {
		out = append(out, netip.AddrPortFrom(ip.Unmap(), uint16(n)))
	}
	return out
}

// ErrMoved is the refusal of a grant of a name whose addresses changed since the owner saw them: their side, public or
// local, or a local address the owner did not see.
var ErrMoved = errors.New("the name leads elsewhere than it did when the owner saw it")

// LocalOf are the local addresses a grant of a name keeps, by those shown the owner and those at the answer: those shown
// when both are local and none is new, none when both are public, else ErrMoved (none, both kinds, a moved side or address).
func LocalOf(shown, now []netip.AddrPort) ([]netip.Addr, error) {
	was, err := sideOf(shown)
	if err != nil {
		return nil, err
	}
	is, err := sideOf(now)
	if err != nil {
		return nil, err
	}
	if was != is {
		return nil, fmt.Errorf("%w: %s then, %s now", ErrMoved, sideWord[was], sideWord[is])
	}
	if !is {
		return nil, nil
	}
	saw := addrsOf(shown)
	for _, a := range addrsOf(now) {
		if !holds(saw, a) {
			return nil, fmt.Errorf("%w: %s, not %s seen", ErrMoved, a, joined(saw))
		}
	}
	return saw, nil
}

// Kept reports whether a grant needs no new answer for the addresses a name resolves to now: no address of the local
// network it does not keep; a public one, one of deck's machine (no grant opens it) or none needs none.
func Kept(local []netip.Addr, now []netip.AddrPort) bool {
	return !slices.ContainsFunc(now, func(a netip.AddrPort) bool {
		return !standing(a.String()) && classOf(a.Addr(), strconv.Itoa(int(a.Port()))) == lan && !holds(local, a.Addr())
	})
}

// holds reports whether ip is one of kept, an IPv4 one by the IPv6 forms that carry it too.
func holds(kept []netip.Addr, ip netip.Addr) bool {
	return slices.ContainsFunc(kept, func(k netip.Addr) bool { return plain(k) == plain(ip) })
}

// plain is ip unmapped, or the IPv4 address its NAT64 or 6to4 form carries.
func plain(ip netip.Addr) netip.Addr {
	ip = ip.Unmap()
	if v4, ok := embedded(ip); ok {
		return v4
	}
	return ip
}

// addrsOf are the addresses of addrs in their plain form, each once.
func addrsOf(addrs []netip.AddrPort) []netip.Addr {
	var out []netip.Addr
	for _, a := range addrs {
		if ip := plain(a.Addr()); !slices.Contains(out, ip) {
			out = append(out, ip)
		}
	}
	return out
}

func joined(addrs []netip.Addr) string {
	ss := make([]string, len(addrs))
	for i, a := range addrs {
		ss[i] = a.String()
	}
	return strings.Join(ss, ", ")
}

var sideWord = map[bool]string{true: "the local network", false: "the internet"}

// sideOf says a set of addresses leads into the local network, all of them, or to the internet, all of them.
func sideOf(addrs []netip.AddrPort) (bool, error) {
	if len(addrs) == 0 {
		return false, fmt.Errorf("%w: it resolves to no address", ErrMoved)
	}
	pub := 0
	for _, a := range addrs {
		if Public(a.Addr()) || standing(a.String()) {
			pub++
		}
	}
	if pub != 0 && pub != len(addrs) {
		return false, fmt.Errorf("%w: it resolves to addresses of both the internet and the local network", ErrMoved)
	}
	return pub == 0, nil
}
