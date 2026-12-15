package egress

import (
	"cmp"
	"context"
	"errors"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"
)

// online counts the tests of real programs running, which may reach the internet.
var online atomic.Int64

// Online lets a test binary reach addresses on the internet until the test of c ends: a test of real programs.
func Online(c interface{ Cleanup(func()) }) {
	online.Add(1)
	c.Cleanup(func() { online.Add(-1) })
}

// offline reports whether a test binary may not dial hostport at ips: one of them is on the internet, not a test's
// stand-in, and no test of real programs runs; deck itself dials them.
func offline(hostport string, ips []netip.Addr) bool {
	if !testing.Testing() || online.Load() > 0 {
		return false
	}
	_, port, _ := net.SplitHostPort(hostport)
	for _, ip := range ips {
		if Public(ip) && !standing(net.JoinHostPort(plain(ip).String(), port)) {
			return true
		}
	}
	return false
}

var errOffline = errors.New("a test reaches no address on the internet; stand a service up on loopback (egress.AsPublic) or mark a test of real programs (harness.Needs)")

// dial dials host:port at the addresses its name resolves to once, all within 10 s; in a test binary it refuses what
// offline says it may not dial.
func dial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	var ips []netip.Addr
	if ip, perr := netip.ParseAddr(host); perr == nil {
		ips = []netip.Addr{ip}
	} else {
		ips, err = resolve(ctx, host)
	}
	if err != nil || len(ips) == 0 {
		return nil, &net.OpError{Op: "dial", Net: network, Err: cmp.Or(err, error(&net.DNSError{Err: "no address", Name: host, IsNotFound: true}))}
	}
	if offline(addr, ips) {
		return nil, &net.OpError{Op: "dial", Net: network, Err: errOffline}
	}
	end := time.Now().Add(10 * time.Second)
	for i, ip := range ips {
		var c net.Conn
		if c, err = (&net.Dialer{Deadline: partial(end, len(ips)-i)}).DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port)); err == nil {
			return c, nil
		}
	}
	return nil, err
}

// partial is the deadline of one of left addresses to dial before end: an even share of what remains, at least 2 s,
// as Go's own dialer splits it.
func partial(end time.Time, left int) time.Time {
	remains := time.Until(end)
	share := remains / time.Duration(left)
	if share < 2*time.Second {
		share = min(2*time.Second, remains)
	}
	return time.Now().Add(share)
}
