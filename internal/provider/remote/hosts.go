package remote

import (
	"fmt"
	"net"
	"net/http"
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
		host, port, err := net.SplitHostPort(strings.TrimSpace(h))
		n, perr := strconv.Atoi(port)
		if egress.Local(h) && (err != nil || perr != nil || !egress.IsLoopback(host) || !allowed.Port(n)) {
			out = append(out, h)
		}
	}
	return out
}

// hostsRefused answers a call whose hosts the node's owner did not allow and reports whether it did.
func (s *Server) hostsRefused(w http.ResponseWriter, hosts []string) bool {
	no := allowedHosts(hosts, s.Allowed())
	if len(no) == 0 {
		return false
	}
	s.mu.Lock()
	kept := slices.Clone(no)
	for _, h := range s.hosts {
		if !slices.Contains(kept, h) {
			kept = append(kept, h)
		}
	}
	s.hosts = kept[:min(len(kept), 10)]
	s.mu.Unlock()
	w.Header().Set(folderHeader, no[0])
	http.Error(w, fmt.Sprintf("deck node: the owner of this node did not allow %s: deck sends it public hosts and its own loopback at the ports of its list",
		strings.Join(no, ", ")), http.StatusForbidden)
	return true
}

// Refused are the hosts the node refused since it started that its owner still does not allow, the last first.
func (s *Server) Refused() []string {
	s.mu.Lock()
	hosts := slices.Clone(s.hosts)
	s.mu.Unlock()
	return allowedHosts(hosts, s.Allowed())
}
