package remote

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"deck2/internal/egress"
	"deck2/internal/node"
)

// allowedHosts gives the hosts of a script or turn the node's owner did not allow: an address or network not public,
// but the node's loopback at a port its list holds; a name and * pass, as the node's door gives a name public addresses.
func allowedHosts(hosts []string, allowed node.Allowed) []string {
	var out []string
	for _, h := range hosts {
		if egress.Local(h) && !loopbackAt(h, allowed.Ports) {
			out = append(out, h)
		}
	}
	return out
}

// loopbackAt reports whether a host is an address of the loopback with a port of ports.
func loopbackAt(host string, ports []int) bool {
	h, p, err := net.SplitHostPort(strings.TrimSpace(host))
	if err != nil {
		return false
	}
	ip, err := netip.ParseAddr(h)
	if err != nil || !ip.Unmap().IsLoopback() {
		return false
	}
	n, err := strconv.Atoi(p)
	return err == nil && slices.Contains(ports, n)
}

// hostsRefused answers a call whose hosts the node's owner did not allow and reports whether it did.
func (s *Server) hostsRefused(w http.ResponseWriter, hosts []string) bool {
	no := allowedHosts(hosts, s.Allowed())
	if len(no) == 0 {
		return false
	}
	w.Header().Set(folderHeader, no[0])
	http.Error(w, fmt.Sprintf("deck node: the owner of this node did not allow %s: deck sends it public hosts and its own loopback at the ports of its list",
		strings.Join(no, ", ")), http.StatusForbidden)
	return true
}
