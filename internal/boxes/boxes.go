// Package boxes is the one place the rights of a module become the box of its program.
package boxes

import (
	"slices"

	"deck2/internal/egress"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/sandbox"
)

// For is the box of a program of kind of a module that declares m and holds g: door, folders, graphics card. The shell
// of an agent on a subscription login, or of a module that reads the data of others, reaches nothing by itself.
func For(kind string, m *manifest.Manifest, g manifest.Grants, login bool, folders []string) sandbox.Box {
	b := sandbox.Box{Kind: kind, Read: slices.Clone(folders)}
	if kind == sandbox.KindBrowser {
		b.Hosts, b.Read = []string{"*"}, nil
		return b
	}
	if m == nil {
		return b
	}
	b.GPU = m.Holds(g, registry.Need{Right: manifest.Files, Subject: manifest.GPU})
	switch kind {
	case sandbox.KindScript, sandbox.KindMCP:
		b.Hosts, b.Local = network(m, g, manifest.Programs)
	case sandbox.KindAgent:
		if !login && len(m.Others()) == 0 {
			b.Hosts, b.Local = network(m, g, manifest.Agents)
		}
	}
	return b
}

// network are the hosts the owner granted who and, among them, the local names with the addresses each keeps.
func network(m *manifest.Manifest, g manifest.Grants, who string) ([]string, []egress.Place) {
	var local []egress.Place
	for _, p := range m.Policy(g, who).Granted {
		if len(p.Local) > 0 {
			local = append(local, p)
		}
	}
	return m.Held(g, manifest.Network, who), local
}
