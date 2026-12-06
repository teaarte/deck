package egress

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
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

// ErrMoved is the refusal of a grant of a name whose addresses changed side, public or local, since the owner saw them.
var ErrMoved = errors.New("the name leads elsewhere than it did when the owner saw it")

// LocalOf is whether a grant of a name is of the local network, by the addresses it showed the owner and those it
// resolves to at the owner's answer: true when both lead into the local network, false when both are public, and
// ErrMoved when either is none, holds both kinds, or the side changed.
func LocalOf(shown, now []netip.AddrPort) (bool, error) {
	was, err := sideOf(shown)
	if err != nil {
		return false, err
	}
	is, err := sideOf(now)
	if err != nil {
		return false, err
	}
	if was != is {
		return false, fmt.Errorf("%w: %s then, %s now", ErrMoved, sideWord[was], sideWord[is])
	}
	return is, nil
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
