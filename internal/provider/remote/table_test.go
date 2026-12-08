package remote

import (
	"slices"
	"testing"

	"deck2/internal/node"
)

func Test_allowedHosts(t *testing.T) {
	list := node.Allowed{Ports: []int{8080}}
	for _, row := range []struct {
		host    string
		allowed bool
		what    string
	}{
		{"127.0.0.1", false, "the loopback with no port"},
		{"::1", false, "the IPv6 loopback"},
		{"::ffff:127.0.0.1", false, "the loopback mapped to IPv6"},
		{"0.0.0.0", false, "this host"},
		{"192.168.0.0/16", false, "a private network"},
		{"fd00::/8", false, "unique local addresses"},
		{"0.0.0.0/0", false, "a network holding the loopback"},
		{"64:ff9b::7f00:1", false, "NAT64 of the loopback"},
		{"2002:7f00:1::", false, "6to4 of the loopback"},
		{"localhost", false, "the name of the loopback"},
		{"10.0.0.1:8080", false, "a private address at a listed port"},
		{"127.0.0.1:9090", false, "the loopback at a port off the list"},
		{"127.0.0.1:8080", true, "the loopback at a listed port"},
		{"[::1]:8080", true, "the IPv6 loopback at a listed port"},
		{"localhost:8080", true, "the name of the loopback at a listed port, as the node's door dials it"},
		{"localhost:9090", false, "the name of the loopback at a port off the list"},
		{"[64:ff9b::7f00:1]:8080", false, "NAT64 of the loopback at a listed port"},
		{"api.example.com", true, "a public name"},
		{"*", true, "any host"},
		{"8.8.8.8", true, "a public address"},
		{"8.8.8.8:53", true, "a public address with a port"},
	} {
		got := allowedHosts([]string{"api.example.com", row.host}, list)
		if want := []string{row.host}; row.allowed && len(got) != 0 || !row.allowed && !slices.Equal(got, want) {
			t.Errorf("%s (%s): refused %v", row.host, row.what, got)
		}
	}
	if got := allowedHosts([]string{"127.0.0.1:8080"}, node.Allowed{}); !slices.Equal(got, []string{"127.0.0.1:8080"}) {
		t.Errorf("the loopback at a port of a node with no ports: refused %v", got)
	}
}
