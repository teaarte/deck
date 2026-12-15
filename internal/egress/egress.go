// Package egress is the one way of deck to the web: a name resolves once, a request dials the addresses it resolved
// to, and a name reaches public ones (destination).
package egress

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"deck2/internal/fault"
	"deck2/internal/home"
	"deck2/internal/txguard"
)

type pinnedKey struct{}

// Policy is where a request may go: any public place by Any, the places the owner granted, and the hosts of URLs a
// manifest names.
type Policy struct {
	Any     bool
	Granted []Place
	Named   []string
}

// Place is a subject of a network grant: a host with its subdomains, host:port, an IP or a network; Local are the
// addresses of the local network the owner saw a granted name lead to, each one address alone.
type Place struct {
	Host  string
	Local []netip.Addr
}

// Hosts is the policy of a list of hosts, such as a box's or deck's own: "*" is Any, each other host a place granted.
func Hosts(hosts ...string) Policy {
	var p Policy
	for _, h := range hosts {
		if strings.TrimSpace(h) == "*" {
			p.Any = true
			continue
		}
		p.Granted = append(p.Granted, Place{Host: h})
	}
	return p
}

// Reachable reports whether a page at host:port is in the policy by destination; a listed name that does not resolve
// passes: nothing loads.
func Reachable(p Policy, hostport string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := destination(ctx, p, hostport, resolve)
	return err == nil || errors.Is(err, errUnresolved) && listed(p, hostport)
}

var errUnresolved = errors.New("does not resolve")

// resolve is how deck resolves a name: as its machine does.
func resolve(ctx context.Context, host string) ([]netip.Addr, error) {
	txguard.Check(ctx, "a lookup of egress")
	if v, ok := local.Load(strings.ToLower(strings.TrimSuffix(host, "."))); ok {
		var ips []netip.Addr
		for _, ap := range v.([]netip.AddrPort) {
			ips = append(ips, ap.Addr())
		}
		return ips, nil
	}
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

// destination resolves host:port once by lookup and gives the addresses to dial, when the policy lets it go there: a
// name to public addresses, those the policy names, or the local ones its local grant keeps; never to those shut holds.
func destination(ctx context.Context, p Policy, hostport string, lookup func(context.Context, string) ([]netip.Addr, error)) ([]string, error) {
	host, port, err := net.SplitHostPort(hostport)
	if err != nil {
		return nil, err
	}
	if !listed(p, hostport) && !p.Any {
		return nil, fmt.Errorf("%s is not a host this module holds the network of; it declares it under network in rights, and the owner grants it", hostport)
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if !Public(ip) && !listed(p, hostport) && !standing(hostport) {
			return nil, fmt.Errorf("%s is not a public address; local services are reached by naming their IP, network or IP:port", host)
		}
		return []string{hostport}, nil
	}
	ips, err := lookup(ctx, host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("%s %w", host, errUnresolved)
	}
	out := make([]string, 0, len(ips))
	for _, ip := range ips {
		addr := net.JoinHostPort(ip.Unmap().String(), port)
		c := classOf(ip, port)
		switch {
		case c == public:
		case !listed(p, addr) && !holds(localName(p, hostport), ip):
			return nil, fmt.Errorf("%s resolves to %s, not a public address but %s; local services are reached by naming their IP, network or IP:port, or by a name the owner granted as one of the local network at the addresses the owner saw", host, ip.Unmap(), c)
		case shut(ctx, ip, port, lookup):
			return nil, fmt.Errorf("%s resolves to %s; no name reaches deck's own machine, the gateway of its host, link-local addresses or the metadata of a cloud", host, ip.Unmap())
		}
		out = append(out, addr)
	}
	return out, nil
}

// localName are the local addresses the policy keeps for host:port as a name of the local network: those of the very
// host or host:port of a granted place, not of its subdomain, "*" or a host a manifest names.
func localName(p Policy, hostport string) []netip.Addr {
	host, port, err := net.SplitHostPort(hostport)
	if err != nil {
		return nil
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, g := range p.Granted {
		d := strings.ToLower(strings.TrimSpace(g.Host))
		if h, gp, err := net.SplitHostPort(d); err == nil {
			if gp != port {
				continue
			}
			d = h
		}
		if len(g.Local) > 0 && strings.TrimSuffix(d, ".") == host {
			return g.Local
		}
	}
	return nil
}

// shut reports whether a name's address is one no grant opens: deck's own machine and its addresses, this network,
// link-local, the metadata of a cloud, the gateway of deck's host; a test's AsLocal service is open.
func shut(ctx context.Context, ip netip.Addr, port string, lookup func(context.Context, string) ([]netip.Addr, error)) bool {
	ip = plain(ip)
	if standsLocal(net.JoinHostPort(ip.String(), port)) {
		return false
	}
	if ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		slices.ContainsFunc(closed, func(p netip.Prefix) bool { return p.Contains(ip) }) {
		return true
	}
	near := slices.Concat(ownAddrs(), routes())
	for _, name := range []string{"host.docker.internal", "gateway.docker.internal"} {
		ips, _ := lookup(ctx, name)
		near = append(near, ips...)
	}
	return slices.ContainsFunc(near, func(a netip.Addr) bool { return a.Unmap() == ip })
}

// closed are the ranges shut holds beyond loopback and link-local: this network and the metadata of clouds.
var closed = prefixes("0.0.0.0/8", "fd00:ec2::254/128", "100.100.100.200/32")

// ownAddrs are the addresses of the interfaces of deck's machine, where deck itself listens.
var ownAddrs = func() []netip.Addr {
	addrs, _ := net.InterfaceAddrs()
	var out []netip.Addr
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok {
			if ip, ok := netip.AddrFromSlice(n.IP); ok {
				out = append(out, ip.Unmap())
			}
		}
	}
	return out
}

// routes are the gateways of the default IPv4 routes of deck's machine, the Docker bridge in a container; none
// where the system keeps no /proc/net/route.
var routes = func() []netip.Addr {
	b, err := home.ReadIn("/proc/net", "route", 1<<20)
	if err != nil {
		return nil
	}
	var out []netip.Addr
	for _, line := range strings.Split(string(b), "\n")[1:] {
		f := strings.Fields(line)
		if len(f) < 3 || f[1] != "00000000" {
			continue
		}
		if g, err := strconv.ParseUint(f[2], 16, 32); err == nil && g != 0 {
			out = append(out, netip.AddrFrom4([4]byte{byte(g), byte(g >> 8), byte(g >> 16), byte(g >> 24)}))
		}
	}
	return out
}

// bare is host:port as a network right names it: the host alone on the ports of the web.
func bare(hostport string) string {
	host, port, err := net.SplitHostPort(hostport)
	if err != nil || port == "80" || port == "443" {
		return cmp.Or(host, hostport)
	}
	return hostport
}

// Covers reports whether a subject of a network right covers a host it reached, as bare says it: "*", the host with
// subdomains, host:port, an IP or a network.
func Covers(subject, reached string) bool {
	hostport := reached
	if _, _, err := net.SplitHostPort(reached); err != nil {
		hostport = net.JoinHostPort(strings.Trim(reached, "[]"), "443")
	}
	return strings.TrimSpace(subject) == "*" || listed(Hosts(subject), hostport)
}

// listed reports whether host:port is named by a place granted or a host named in the policy, not by Any.
func listed(p Policy, hostport string) bool {
	host, port, err := net.SplitHostPort(hostport)
	if err != nil {
		return false
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	ip, ipErr := netip.ParseAddr(host)
	places := slices.Clone(p.Named)
	for _, g := range p.Granted {
		places = append(places, g.Host)
	}
	for _, d := range places {
		d = strings.ToLower(strings.TrimSpace(d))
		if d == "*" {
			continue
		}
		if pfx, err := netip.ParsePrefix(d); err == nil {
			if ipErr == nil && pfx.Contains(ip) {
				return true
			}
			continue
		}
		if h, p, err := net.SplitHostPort(d); err == nil {
			if strings.Trim(h, "[]") == host && p == port {
				return true
			}
			continue
		}
		d = strings.Trim(d, "[]")
		_, dIP := netip.ParseAddr(d)
		if host == d || ipErr != nil && dIP != nil && strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

// Public reports whether an address is on the internet: in no special-purpose range, and for IPv6 in the global
// unicast space 2000::/3; an IPv6 address that carries an IPv4 one is public when that one is.
func Public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if v4, ok := embedded(ip); ok {
		return Public(v4)
	}
	if !ip.IsValid() || ip.Is6() && !global6.Contains(ip) {
		return false
	}
	return !slices.ContainsFunc(special, func(p netip.Prefix) bool { return p.Contains(ip) })
}

var (
	nat64   = netip.MustParsePrefix("64:ff9b::/96")
	sixTo4  = netip.MustParsePrefix("2002::/16")
	global6 = netip.MustParsePrefix("2000::/3")
)

// special are the ranges of no public address, from the IANA IPv4 and IPv6 Special-Purpose Address Registries
// (iana.org/assignments/iana-ipv4-special-registry, iana-ipv6-special-registry, 2025) and multicast.
var special = prefixes(
	"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12", "192.0.0.0/24",
	"192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24",
	"224.0.0.0/4", "240.0.0.0/4",
	"::/8", "64:ff9b:1::/48", "100::/64", "2001::/23", "2001:db8::/32", "3fff::/20", "5f00::/16", "fc00::/7",
	"fe80::/10", "fec0::/10", "ff00::/8",
)

func prefixes(ps ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(ps))
	for i, p := range ps {
		out[i] = netip.MustParsePrefix(p)
	}
	return out
}

// embedded is the IPv4 address a NAT64 or 6to4 address reaches.
func embedded(ip netip.Addr) (netip.Addr, bool) {
	b := ip.As16()
	switch {
	case !ip.Is6():
		return netip.Addr{}, false
	case nat64.Contains(ip):
		return netip.AddrFrom4([4]byte(b[12:16])), true
	case sixTo4.Contains(ip):
		return netip.AddrFrom4([4]byte(b[2:6])), true
	}
	return netip.Addr{}, false
}

// Local reports whether a place of domains reaches beyond the internet: an address or network that is not public,
// such as 10.0.0.0/8, or one that holds such addresses, such as 0.0.0.0/0.
func Local(domain string) bool {
	d := strings.Trim(strings.ToLower(strings.TrimSpace(domain)), "[]")
	if h, _, err := net.SplitHostPort(strings.TrimSpace(domain)); err == nil {
		d = strings.Trim(h, "[]")
	}
	if ip, err := netip.ParseAddr(d); err == nil {
		return !Public(ip)
	}
	pfx, err := netip.ParsePrefix(d)
	if err != nil {
		return d == "localhost" || strings.HasSuffix(d, ".localhost")
	}
	pfx = pfx.Masked()
	return !Public(pfx.Addr()) || slices.ContainsFunc(special, pfx.Overlaps) || pfx.Overlaps(nat64) || pfx.Overlaps(sixTo4)
}

// With is the policy with the host of a URL a manifest names, such as of an HTTP tool or an MCP server, among its
// Named: a name, or an address that is public; any other address the places granted name themselves.
func With(p Policy, page string) Policy {
	u, err := url.Parse(page)
	if err != nil || u.Hostname() == "" {
		return p
	}
	ip, err := netip.ParseAddr(u.Hostname())
	switch {
	case err != nil || Public(ip):
		p.Named = append([]string{u.Hostname()}, p.Named...)
	case standing(net.JoinHostPort(ip.String(), port(u))):
		p.Named = append([]string{net.JoinHostPort(ip.String(), port(u))}, p.Named...)
	}
	return p
}

// port is the port of a URL, by its scheme when it names none.
func port(u *url.URL) string {
	return cmp.Or(u.Port(), map[string]string{"http": "80", "https": "443"}[u.Scheme])
}

// Anywhere is the policy of all public places.
var Anywhere = Policy{Any: true}

var stand, local sync.Map

// AsPublic has deck take the address host:port for a public one where a URL names it or a program dials it, until
// the test of c ends: a test's service on loopback stands for one on the internet.
func AsPublic(c interface{ Cleanup(func()) }, hostport string) {
	stand.Store(hostport, true)
	c.Cleanup(func() { stand.Delete(hostport) })
}

// AsLocal has deck resolve name to a test's loopback service at hostport, or to several in turn, and take those for
// addresses of the local network, not loopback, until the test of c ends: a service on the owner's network.
func AsLocal(c interface{ Cleanup(func()) }, name string, hostports ...string) {
	var aps []netip.AddrPort
	for _, hp := range hostports {
		aps = append(aps, netip.MustParseAddrPort(hp))
	}
	key := strings.ToLower(strings.TrimSuffix(name, "."))
	local.Store(key, aps)
	c.Cleanup(func() { local.Delete(key) })
}

// class is where an address leads: the internet, the local network or deck's own machine.
type class string

const (
	public   class = "public"
	lan      class = "an address of the local network"
	loopback class = "an address of deck's own machine"
)

// classOf is the class of ip on port; a test's AsLocal service is of the local network while its test runs.
func classOf(ip netip.Addr, port string) class {
	ip = plain(ip)
	switch {
	case Public(ip):
		return public
	case standsLocal(net.JoinHostPort(ip.String(), port)):
		return lan
	case ip.IsLoopback() || ip.IsUnspecified():
		return loopback
	}
	return lan
}

// standsLocal reports whether host:port is a test's service AsLocal takes for one of the local network.
func standsLocal(hostport string) bool {
	found := false
	local.Range(func(_, v any) bool {
		found = slices.ContainsFunc(v.([]netip.AddrPort), func(ap netip.AddrPort) bool { return ap.String() == hostport })
		return !found
	})
	return found
}

func standing(hostport string) bool {
	_, ok := stand.Load(hostport)
	return ok
}

// Proxy carries a proxy request of a confined program to a host in the policy, dialled at the addresses it resolved
// to once, went hearing the host; tunnels close when ctx ends. The error is why it refused: 502 for a name unresolved.
func Proxy(ctx context.Context, w http.ResponseWriter, r *http.Request, p Policy, went func(host string)) error {
	target := r.Host
	if r.Method != http.MethodConnect {
		target = net.JoinHostPort(r.URL.Hostname(), port(r.URL))
	}
	pinned, err := destination(r.Context(), p, target, resolve)
	if errors.Is(err, errUnresolved) {
		err = fmt.Errorf("%w; the network or DNS of the machine may be down", err)
		http.Error(w, "deck: "+err.Error(), http.StatusBadGateway)
		return err
	}
	if err != nil {
		http.Error(w, "deck: "+err.Error(), http.StatusForbidden)
		return err
	}
	r = r.WithContext(context.WithValue(r.Context(), pinnedKey{}, pinned))
	if went != nil {
		went(bare(target))
	}
	if r.Method == http.MethodConnect {
		tunnel(ctx, w, r, target)
		return nil
	}
	forward.ServeHTTP(w, r)
	return nil
}

// Pin is req bound to the addresses its host resolved to once, when destination lets it go there; Outbound dials them
// and no other, a redirect of the same host too. A name that does not resolve is 502, a refused place 403.
func Pin(req *http.Request, p Policy) (*http.Request, error) {
	pinned, err := destination(req.Context(), p, net.JoinHostPort(req.URL.Hostname(), port(req.URL)), resolve)
	if errors.Is(err, errUnresolved) {
		return nil, fault.New(fault.Network, err.Error()+"; the network or DNS of the machine may be down")
	}
	if err != nil {
		return nil, fault.New(fault.RightsDenied, err.Error())
	}
	return req.WithContext(context.WithValue(req.Context(), pinnedKey{}, pinned)), nil
}

// Fetch gets a page in the policy the way Egress carries one, at the addresses its name resolved to once; the
// place a redirect names is checked the same way.
func Fetch(ctx context.Context, p Policy, page string) (*http.Response, error) {
	return fetch(ctx, pageClient, "text/html,text/plain,application/json;q=0.9,*/*;q=0.5", p, page)
}

// Download gets a big file the way Fetch gets a page, with a ceiling of its own.
func Download(ctx context.Context, p Policy, page string) (*http.Response, error) {
	return fetch(ctx, fileClient, "*/*", p, page)
}

func fetch(ctx context.Context, client *http.Client, accept string, p Policy, page string) (*http.Response, error) {
	txguard.Check(ctx, "a request of egress")
	for range 6 {
		u, err := url.Parse(page)
		if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" {
			return nil, fmt.Errorf("%q is not an http or https address", page)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, err
		}
		if req, err = Pin(req, p); err != nil {
			return nil, err
		}
		req.Header.Set("Accept", accept)
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		next, err := resp.Location()
		if resp.StatusCode < 300 || resp.StatusCode > 399 || err != nil {
			return resp, nil
		}
		_ = resp.Body.Close()
		page = next.String()
	}
	return nil, errors.New("too many redirects")
}

// forward carries a plain HTTP proxy request as it is, without hop-by-hop headers either way.
var forward = &httputil.ReverseProxy{Transport: Outbound, Rewrite: func(*httputil.ProxyRequest) {},
	ErrorHandler: ProxyError("deck: ")}

// ProxyError is the error handler of deck's reverse proxies: nothing when the client left, else a 502 under prefix.
func ProxyError(prefix string) func(http.ResponseWriter, *http.Request, error) {
	return func(w http.ResponseWriter, _ *http.Request, err error) {
		if errors.Is(err, context.Canceled) {
			return
		}
		http.Error(w, prefix+err.Error(), http.StatusBadGateway)
	}
}

func tunnel(ctx context.Context, w http.ResponseWriter, r *http.Request, target string) {
	up, err := dialPinned(r.Context(), "tcp", target)
	if err != nil {
		http.Error(w, "deck: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer up.Close()
	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "deck: cannot tunnel", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
	c, buf, err := hj.Hijack()
	if err != nil {
		return
	}
	defer c.Close()
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(up, buf); done <- struct{}{} }()
	go func() { _, _ = io.Copy(c, up); done <- struct{}{} }()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

// Unsent reports whether a failed request did not reach the other side: a failed dial or name lookup proves that; a
// timeout or a cut answer may have been billed.
func Unsent(err error) bool {
	var op *net.OpError
	var dns *net.DNSError
	return errors.As(err, &op) && op.Op == "dial" || errors.As(err, &dns) || errors.Is(err, Held)
}

// Held is a request deck held back and did not send, such as one that waited too long for its turn.
var Held = errors.New("the request waited too long for its turn and was not sent")
