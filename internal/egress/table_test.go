package egress

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"
)

func TestPublic(t *testing.T) {
	for _, row := range []struct {
		addr   string
		public bool
		what   string
	}{
		{"8.8.8.8", true, "a public resolver"},
		{"93.184.215.14", true, "a public site"},
		{"192.31.196.1", true, "AS112, globally reachable"},
		{"2606:4700:4700::1111", true, "a public IPv6"},
		{"::ffff:8.8.8.8", true, "a public IPv4 mapped"},
		{"64:ff9b::808:808", true, "NAT64 of a public IPv4"},
		{"2002:808:808::1", true, "6to4 of a public IPv4"},
		{"0.250.250.254", false, "host.docker.internal of OrbStack"},
		{"198.19.249.3", false, "a machine of OrbStack, benchmarking range"},
		{"192.168.65.254", false, "host.docker.internal of Docker Desktop"},
		{"172.17.0.1", false, "host-gateway of Docker on Linux"},
		{"0.0.0.0", false, "this host"},
		{"0.1.2.3", false, "this network"},
		{"127.0.0.1", false, "loopback"},
		{"10.1.2.3", false, "private"},
		{"100.100.100.100", false, "shared address space, CGNAT and VPNs"},
		{"169.254.169.254", false, "link-local, cloud metadata"},
		{"192.0.0.1", false, "IETF protocol assignments"},
		{"192.0.2.1", false, "TEST-NET-1"},
		{"192.88.99.1", false, "6to4 relay anycast, deprecated"},
		{"198.18.0.1", false, "benchmarking"},
		{"198.51.100.1", false, "TEST-NET-2"},
		{"203.0.113.1", false, "TEST-NET-3"},
		{"224.0.0.1", false, "multicast"},
		{"240.0.0.1", false, "reserved"},
		{"255.255.255.255", false, "limited broadcast"},
		{"::", false, "unspecified"},
		{"::1", false, "loopback"},
		{"::ffff:127.0.0.1", false, "loopback mapped"},
		{"::ffff:0.250.250.254", false, "host.docker.internal of OrbStack mapped"},
		{"::fa:fafe", false, "host.docker.internal of OrbStack IPv4-compatible"},
		{"64:ff9b::fa:fafe", false, "NAT64 of host.docker.internal of OrbStack"},
		{"64:ff9b::7f00:1", false, "NAT64 of loopback"},
		{"64:ff9b:1::808:808", false, "local-use NAT64"},
		{"2002:fa:fafe::1", false, "6to4 of host.docker.internal of OrbStack"},
		{"2002:7f00:1::1", false, "6to4 of loopback"},
		{"100::1", false, "discard-only"},
		{"2001::1", false, "Teredo"},
		{"2001:2::1", false, "benchmarking"},
		{"2001:db8::1", false, "documentation"},
		{"3fff::1", false, "documentation"},
		{"5f00::1", false, "SRv6 SIDs"},
		{"fd12:3456::1", false, "unique local"},
		{"fe80::1", false, "link-local"},
		{"fe80::1%eth0", false, "link-local with a zone"},
		{"fec0::1", false, "site-local, deprecated"},
		{"ff02::1", false, "multicast"},
		{"4000::1", false, "outside global unicast"},
	} {
		if got := Public(netip.MustParseAddr(row.addr)); got != row.public {
			t.Errorf("Public(%s) = %v, want %v: %s", row.addr, got, row.public, row.what)
		}
	}
	if Public(netip.Addr{}) {
		t.Error("Public of no address is false")
	}
}

func Test_listed(t *testing.T) {
	for _, row := range []struct {
		domains  []string
		hostport string
		listed   bool
		what     string
	}{
		{[]string{"example.com"}, "example.com:443", true, "the name itself"},
		{[]string{"example.com"}, "api.example.com:443", true, "a name under it"},
		{[]string{"example.com"}, "notexample.com:443", false, "a name that only ends the same"},
		{[]string{"api.example.com"}, "example.com:443", false, "the parent of a listed name"},
		{[]string{"example.com"}, "EXAMPLE.com.:443", true, "case and the final dot"},
		{[]string{" Example.COM "}, "example.com:80", true, "a listed name with spaces and capitals"},
		{[]string{"example.com"}, "example.com", false, "no port"},
		{[]string{"*"}, "example.com:443", false, "the wildcard names nothing"},
		{nil, "example.com:443", false, "an empty list"},
		{[]string{"example.com:8443"}, "example.com:8443", true, "a name with its port"},
		{[]string{"example.com:8443"}, "example.com:443", false, "a name on another port"},
		{[]string{"10.0.0.0/8"}, "10.1.2.3:80", true, "an address in a listed network"},
		{[]string{"10.0.0.0/8"}, "11.0.0.1:80", false, "an address outside the network"},
		{[]string{"10.0.0.0/8"}, "ten.example:80", false, "a name is not in a network"},
		{[]string{"192.168.1.5"}, "192.168.1.5:22", true, "an address on any port"},
		{[]string{"192.168.1.5"}, "x.192.168.1.5:22", false, "a name is never under an address"},
		{[]string{"192.168.1.5"}, "192.168.1.50:22", false, "an address that starts the same"},
		{[]string{"127.0.0.1:8080"}, "127.0.0.1:8080", true, "an address with its port"},
		{[]string{"127.0.0.1:8080"}, "127.0.0.1:8081", false, "an address on another port"},
		{[]string{"[::1]:8080"}, "[::1]:8080", true, "an IPv6 address with its port"},
		{[]string{"::1"}, "[::1]:80", true, "a bare IPv6 address"},
		{[]string{"[::1]"}, "[::1]:80", true, "an IPv6 address in brackets"},
		{[]string{"fd00::/8"}, "[fd12::1]:443", true, "an IPv6 address in a listed network"},
		{[]string{"*", "example.org"}, "example.org:443", true, "a name beside the wildcard"},
	} {
		if got := listed(Hosts(row.domains...), row.hostport); got != row.listed {
			t.Errorf("listed(%q, %s) = %v, want %v: %s", row.domains, row.hostport, got, row.listed, row.what)
		}
	}
	for _, row := range []struct {
		policy   Policy
		hostport string
		listed   bool
		what     string
	}{
		{Policy{Named: []string{"api.example.com"}}, "api.example.com:443", true, "a host a manifest names"},
		{Policy{Named: []string{"example.com"}}, "api.example.com:443", true, "a name under a named host"},
		{Policy{Named: []string{"api.example.com"}}, "example.com:443", false, "the parent of a named host"},
		{Policy{Named: []string{"127.0.0.1:8080"}}, "127.0.0.1:8080", true, "a stand-in's address a manifest names"},
		{Policy{Granted: []Place{{Host: "example.com", Local: []netip.Addr{netip.MustParseAddr("10.0.0.5")}}}}, "example.com:443", true, "a place granted as local"},
		{Policy{Any: true}, "example.com:443", false, "Any names nothing"},
		{Policy{Granted: []Place{{Host: "*"}}}, "example.com:443", false, "a granted * names nothing"},
		{With(Policy{}, "https://api.example.com/x"), "api.example.com:443", true, "With names the host of a URL"},
		{With(Policy{}, "http://10.0.0.5/x"), "10.0.0.5:80", false, "With names no private address"},
	} {
		if got := listed(row.policy, row.hostport); got != row.listed {
			t.Errorf("listed(%+v, %s) = %v, want %v: %s", row.policy, row.hostport, got, row.listed, row.what)
		}
	}
}

func Test_destination(t *testing.T) {
	names := map[string][]string{
		"public.example":       {"93.184.215.14"},
		"two.example":          {"93.184.215.14", "2606:2800:220:1::1"},
		"inner.example":        {"10.0.0.5"},
		"mixed.example":        {"93.184.215.14", "127.0.0.1"},
		"rebind.example":       {"169.254.169.254"},
		"mapped.example":       {"::ffff:10.0.0.5"},
		"nat64.example":        {"64:ff9b::808:808"},
		"docker.internal":      {"0.250.250.254"},
		"named.example":        {"10.0.0.1"},
		"api.granted.ex":       {"10.0.0.1"},
		"wild.example":         {"10.0.0.1"},
		"nas.ex":               {"10.0.0.5"},
		"sub.nas.ex":           {"10.0.0.5"},
		"tail.ex":              {"100.64.0.7"},
		"lo.ex":                {"127.0.0.1"},
		"mlo.ex":               {"::ffff:127.0.0.1"},
		"zero.ex":              {"0.0.0.0"},
		"unspec.ex":            {"::"},
		"meta.ex":              {"169.254.169.254"},
		"ll.ex":                {"fe80::1"},
		"ec2.ex":               {"fd00:ec2::254"},
		"n64.ex":               {"64:ff9b::7f00:1"},
		"bridge.ex":            {"172.17.0.1"},
		"hdi.ex":               {"192.168.65.254"},
		"self.ex":              {"10.0.0.9"},
		"pair.ex":              {"10.0.0.5", "10.0.0.6"},
		"m64.ex":               {"64:ff9b::a00:5"},
		"host.docker.internal": {"192.168.65.254"},
	}
	own, gw := ownAddrs, routes
	ownAddrs = func() []netip.Addr { return []netip.Addr{netip.MustParseAddr("10.0.0.9")} }
	routes = func() []netip.Addr { return []netip.Addr{netip.MustParseAddr("172.17.0.1")} }
	t.Cleanup(func() { ownAddrs, routes = own, gw })
	lookup := func(_ context.Context, host string) ([]netip.Addr, error) {
		var out []netip.Addr
		for _, a := range names[host] {
			out = append(out, netip.MustParseAddr(a))
		}
		if out == nil {
			return nil, errors.New("no such host")
		}
		return out, nil
	}
	AsPublic(t, "127.0.0.1:65001")
	// kept is a grant of host as a local name that keeps addrs; local keeps those the name resolves to.
	kept := func(host string, addrs ...string) Policy {
		var l []netip.Addr
		for _, a := range addrs {
			l = append(l, netip.MustParseAddr(a))
		}
		return Policy{Granted: []Place{{Host: host, Local: l}}}
	}
	local := func(host string) Policy {
		h, _, err := net.SplitHostPort(host)
		if err != nil {
			h = host
		}
		return kept(host, names[strings.ToLower(h)]...)
	}
	for _, row := range []struct {
		domains  []string
		hostport string
		dial     []string
		what     string
	}{
		{[]string{"public.example"}, "public.example:443", []string{"93.184.215.14:443"}, "a listed name to its public address"},
		{[]string{"example"}, "public.example:443", []string{"93.184.215.14:443"}, "a name under a listed one"},
		{[]string{"*"}, "public.example:443", []string{"93.184.215.14:443"}, "any public name by the wildcard"},
		{[]string{"*"}, "two.example:443", []string{"93.184.215.14:443", "[2606:2800:220:1::1]:443"}, "every address of a name"},
		{[]string{"other.example"}, "public.example:443", nil, "a name not listed"},
		{nil, "public.example:443", nil, "no domains"},
		{[]string{"*"}, "inner.example:443", nil, "a name to a private address by the wildcard"},
		{[]string{"inner.example"}, "inner.example:443", nil, "a listed name to a private address"},
		{[]string{"inner.example", "10.0.0.5"}, "inner.example:443", []string{"10.0.0.5:443"}, "a listed name to a private address listed too"},
		{[]string{"lo.ex", "127.0.0.1"}, "lo.ex:80", nil, "a listed name to loopback listed too"},
		{[]string{"inner.example", "10.0.0.0/8"}, "inner.example:443", []string{"10.0.0.5:443"}, "a private address in a listed network"},
		{[]string{"inner.example", "10.0.0.5:80"}, "inner.example:443", nil, "a private address listed on another port"},
		{[]string{"*"}, "mixed.example:443", nil, "a name with one private address among public ones"},
		{[]string{"*"}, "rebind.example:80", nil, "a name to cloud metadata"},
		{[]string{"*"}, "mapped.example:80", nil, "a name to a mapped private IPv4"},
		{[]string{"*"}, "nat64.example:80", []string{"[64:ff9b::808:808]:80"}, "a name to NAT64 of a public IPv4"},
		{[]string{"*"}, "docker.internal:80", nil, "a name to the host of OrbStack"},
		{[]string{"*"}, "none.example:443", nil, "a name that does not resolve"},
		{[]string{"*"}, "93.184.215.14:443", []string{"93.184.215.14:443"}, "a public IP by the wildcard"},
		{[]string{"*"}, "10.0.0.5:443", nil, "a private IP by the wildcard"},
		{[]string{"10.0.0.5"}, "10.0.0.5:443", []string{"10.0.0.5:443"}, "a private IP listed"},
		{[]string{"10.0.0.0/8"}, "10.0.0.5:443", []string{"10.0.0.5:443"}, "a private IP in a listed network"},
		{[]string{"*"}, "127.0.0.1:65001", []string{"127.0.0.1:65001"}, "a test's service that stands for a public one"},
		{[]string{"*"}, "127.0.0.1:65002", nil, "loopback on another port"},
		{[]string{"*"}, "[::1]:443", nil, "IPv6 loopback by the wildcard"},
		{[]string{"*"}, "169.254.169.254:80", nil, "cloud metadata by the wildcard"},
		{[]string{"*"}, "public.example", nil, "no port"},
	} {
		got, err := destination(context.Background(), Hosts(row.domains...), row.hostport, lookup)
		if !slices.Equal(got, row.dial) || (row.dial == nil) != (err != nil) {
			t.Errorf("destination(%q, %s) = %q, %v; want %q: %s", row.domains, row.hostport, got, err, row.dial, row.what)
		}
	}
	for _, row := range []struct {
		policy   Policy
		hostport string
		dial     []string
		what     string
	}{
		{Policy{Named: []string{"public.example"}}, "public.example:443", []string{"93.184.215.14:443"}, "a host a manifest names to its public address"},
		{Policy{Named: []string{"named.example"}}, "named.example:443", nil, "a host a manifest names that resolves to a private address"},
		{Hosts("granted.ex"), "api.granted.ex:443", nil, "a granted name's subdomain that resolves to a private address"},
		{Anywhere, "wild.example:443", nil, "any name by the wildcard that resolves to a private address"},
		{Policy{Named: []string{"public.example"}}, "10.0.0.5:443", nil, "a private IP no manifest names"},
		{With(Policy{}, "http://10.0.0.5/"), "10.0.0.5:80", nil, "a private IP of a URL a manifest names"},
		{With(Policy{}, "http://127.0.0.1:65001/"), "127.0.0.1:65001", []string{"127.0.0.1:65001"}, "a stand-in's URL a manifest names"},
		{local("nas.ex"), "nas.ex:8080", []string{"10.0.0.5:8080"}, "a name granted local to its LAN address"},
		{local("nas.ex:8080"), "nas.ex:8080", []string{"10.0.0.5:8080"}, "a host:port granted local to its LAN address"},
		{local("nas.ex:8080"), "nas.ex:9090", nil, "a host:port granted local on another port"},
		{local("tail.ex"), "tail.ex:80", []string{"100.64.0.7:80"}, "a name granted local to the owner's VPN address"},
		{local("NAS.ex"), "nas.ex:80", []string{"10.0.0.5:80"}, "a name granted local in capitals"},
		{local("nas.ex"), "sub.nas.ex:80", nil, "a subdomain of a name granted local"},
		{kept("*", "10.0.0.5"), "nas.ex:80", nil, "a granted * is no local name"},
		{Policy{Named: []string{"nas.ex"}, Granted: []Place{{Host: "other.ex", Local: []netip.Addr{netip.MustParseAddr("10.0.0.5")}}}}, "nas.ex:80", nil, "a host a manifest names is no local name"},
		{kept("nas.ex", "10.0.0.6"), "nas.ex:80", nil, "a name granted local that moved to another LAN address"},
		{kept("nas.ex"), "nas.ex:80", nil, "a name granted local that keeps no address"},
		{kept("pair.ex", "10.0.0.5"), "pair.ex:80", nil, "a name granted local with one address it does not keep"},
		{kept("pair.ex", "10.0.0.5", "10.0.0.6"), "pair.ex:80", []string{"10.0.0.5:80", "10.0.0.6:80"}, "a name granted local to every address it keeps"},
		{kept("nas.ex", "10.0.0.0"), "nas.ex:80", nil, "a kept address is one address, not its network"},
		{kept("mapped.example", "10.0.0.5"), "mapped.example:80", []string{"10.0.0.5:80"}, "a mapped form of the address kept"},
		{kept("m64.ex", "10.0.0.5"), "m64.ex:80", []string{"[64:ff9b::a00:5]:80"}, "the NAT64 form of the address kept"},
		{kept("nas.ex", "64:ff9b::a00:5"), "nas.ex:80", []string{"10.0.0.5:80"}, "an address kept in its NAT64 form"},
		{Hosts("nas.ex"), "nas.ex:80", nil, "a name granted not local that resolves to a LAN address"},
		{local("lo.ex"), "lo.ex:80", nil, "a name granted local to loopback"},
		{local("mlo.ex"), "mlo.ex:80", nil, "a name granted local to mapped loopback"},
		{local("zero.ex"), "zero.ex:80", nil, "a name granted local to this host"},
		{local("unspec.ex"), "unspec.ex:80", nil, "a name granted local to the unspecified IPv6"},
		{local("meta.ex"), "meta.ex:80", nil, "a name granted local to cloud metadata"},
		{local("ll.ex"), "ll.ex:80", nil, "a name granted local to IPv6 link-local"},
		{local("ec2.ex"), "ec2.ex:80", nil, "a name granted local to the IPv6 metadata of EC2"},
		{local("n64.ex"), "n64.ex:80", nil, "a name granted local to NAT64 of loopback"},
		{local("bridge.ex"), "bridge.ex:80", nil, "a name granted local to the gateway of deck's host, the Docker bridge"},
		{local("hdi.ex"), "hdi.ex:80", nil, "a name granted local to host.docker.internal"},
		{local("self.ex"), "self.ex:7700", nil, "a name granted local to deck's own listen address"},
		{Policy{Granted: []Place{{Host: "lo.ex", Local: []netip.Addr{netip.MustParseAddr("127.0.0.1")}}, {Host: "127.0.0.1"}}}, "lo.ex:80", nil, "loopback granted by IP beside a local name"},
	} {
		got, err := destination(context.Background(), row.policy, row.hostport, lookup)
		if !slices.Equal(got, row.dial) || (row.dial == nil) != (err != nil) {
			t.Errorf("destination(%+v, %s) = %q, %v; want %q: %s", row.policy, row.hostport, got, err, row.dial, row.what)
		}
	}
}

func TestLocalOf(t *testing.T) {
	aps := func(ss ...string) []netip.AddrPort {
		out := make([]netip.AddrPort, 0, len(ss))
		for _, s := range ss {
			out = append(out, netip.MustParseAddrPort(s))
		}
		return out
	}
	pub, pub2, lan, tail := "93.184.215.14:443", "[2606:4700:4700::1111]:443", "192.168.1.20:8080", "100.64.0.7:8080"
	for _, row := range []struct {
		what       string
		shown, now []netip.AddrPort
		local      string
		refused    bool
	}{
		{"public at the card and at the press", aps(pub), aps(pub2), "", false},
		{"local at both", aps(lan), aps(lan), "192.168.1.20", false},
		{"local at both, fewer at the press", aps(lan, tail), aps(tail), "192.168.1.20 100.64.0.7", false},
		{"a local address of NAT64 at both", aps("[64:ff9b::a00:5]:8080"), aps("10.0.0.5:8080"), "10.0.0.5", false},
		{"a local address the card did not show", aps(lan), aps(lan, tail), "", true},
		{"another local address at the press", aps(lan), aps(tail), "", true},
		{"public at the card, local at the press", aps(pub), aps(lan), "", true},
		{"local at the card, public at the press", aps(lan), aps(pub), "", true},
		{"a mix at the card", aps(pub, lan), aps(lan), "", true},
		{"a mix at the press", aps(pub), aps(pub, lan), "", true},
		{"no address at the card", nil, aps(lan), "", true},
		{"no address at the press", aps(pub), nil, "", true},
	} {
		local, err := LocalOf(row.shown, row.now)
		got := make([]string, len(local))
		for i, a := range local {
			got[i] = a.String()
		}
		if strings.Join(got, " ") != row.local || (err != nil) != row.refused || err != nil && !errors.Is(err, ErrMoved) {
			t.Errorf("%s: local %v, err %v", row.what, local, err)
		}
	}
}

func TestKept(t *testing.T) {
	lan := []netip.Addr{netip.MustParseAddr("192.168.1.20")}
	AsPublic(t, "127.0.0.1:65003")
	for _, row := range []struct {
		what  string
		local []netip.Addr
		now   []string
		kept  bool
	}{
		{"public addresses", nil, []string{"93.184.215.14:443"}, true},
		{"a name that resolves to none", lan, nil, true},
		{"the local address kept", lan, []string{"192.168.1.20:8080"}, true},
		{"the local address kept and a public one", lan, []string{"192.168.1.20:8080", "93.184.215.14:443"}, true},
		{"the address kept in its mapped form", lan, []string{"[::ffff:192.168.1.20]:8080"}, true},
		{"another local address", lan, []string{"192.168.1.21:8080"}, false},
		{"a local address of a grant that keeps none", nil, []string{"192.168.1.20:8080"}, false},
		{"the address kept and another", lan, []string{"192.168.1.20:8080", "10.0.0.5:8080"}, false},
		{"loopback, which no grant opens", lan, []string{"127.0.0.1:8080"}, true},
		{"a test's stand-in for a public service", nil, []string{"127.0.0.1:65003"}, true},
	} {
		var now []netip.AddrPort
		for _, s := range row.now {
			now = append(now, netip.MustParseAddrPort(s))
		}
		if got := Kept(row.local, now); got != row.kept {
			t.Errorf("Kept(%v, %v) = %v: %s", row.local, row.now, got, row.what)
		}
	}
}

func Test_offline(t *testing.T) {
	AsPublic(t, "127.0.0.1:65004")
	ip := func(s ...string) []netip.Addr {
		var out []netip.Addr
		for _, a := range s {
			out = append(out, netip.MustParseAddr(a))
		}
		return out
	}
	rows := []struct {
		what     string
		hostport string
		ips      []netip.Addr
		online   bool
		offline  bool
	}{
		{"a public address", "93.184.215.14:443", ip("93.184.215.14"), false, true},
		{"a name of a public address and a local one", "example.com:443", ip("10.0.0.5", "93.184.215.14"), false, true},
		{"a public address in its mapped form", "[::ffff:93.184.215.14]:443", ip("::ffff:93.184.215.14"), false, true},
		{"a test's stand-in for a public service", "127.0.0.1:65004", ip("127.0.0.1"), false, false},
		{"loopback", "127.0.0.1:8080", ip("127.0.0.1"), false, false},
		{"an address of the local network", "192.168.1.20:8080", ip("192.168.1.20"), false, false},
		{"a name that resolves to none", "nowhere.invalid:443", nil, false, false},
		{"a public address in a test of real programs", "93.184.215.14:443", ip("93.184.215.14"), true, false},
	}
	for _, row := range rows {
		t.Run(row.what, func(t *testing.T) {
			if row.online {
				Online(t)
			}
			if got := offline(row.hostport, row.ips); got != row.offline {
				t.Errorf("offline(%s, %v) = %v: %s", row.hostport, row.ips, got, row.what)
			}
		})
	}
}
