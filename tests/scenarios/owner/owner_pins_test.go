package owner

import (
	"encoding/json"
	"slices"
	"testing"

	"deck2/internal/gateway"
	"deck2/internal/registry"
	"deck2/internal/words"
	"deck2/tests/harness"
)

type pinEntry struct {
	Project string
	Pin     *struct {
		Label, Command string
		Params         map[string]any
	}
}

type pinMenu struct {
	Dock     []string `json:"dock"`
	Projects []pinEntry
}

// TestTheDockKeepsItsPins: the pins of the dock are one list of the workspace, read alike by every device; each
// module's entry carries the press that pins or unpins it, and a module gone or a process cannot change them.
func TestTheDockKeepsItsPins(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	for _, name := range []string{"alpha", "beta", "gamma"} {
		e.Project(name, harness.PlainManifest)
	}
	menu := func(c harness.Client) pinMenu {
		t.Helper()
		var m pinMenu
		c.Must("deck.menu_get", nil, &m)
		return m
	}
	press := func(m pinMenu, project string) (string, any) {
		t.Helper()
		i := slices.IndexFunc(m.Projects, func(p pinEntry) bool { return p.Project == project })
		if i < 0 || m.Projects[i].Pin == nil || m.Projects[i].Pin.Command != "deck.dock_pin" || m.Projects[i].Pin.Params["project"] != project {
			t.Fatalf("the entry of %s holds the press of the dock: %+v", project, m.Projects)
		}
		return m.Projects[i].Pin.Label, m.Projects[i].Pin.Params["pinned"]
	}

	laptop, phone := e.Device("laptop"), e.Device("phone")
	if m := menu(laptop); m.Dock == nil || len(m.Dock) != 0 {
		t.Fatalf("a new deck has no pins: %+v", m.Dock)
	}
	if label, pinned := press(menu(laptop), "alpha"); label != "Pin to dock" || pinned != true {
		t.Fatalf("an unpinned module's entry pins it: %q %v", label, pinned)
	}

	laptop.Must("deck.dock_pin", map[string]any{"project": "gamma", "pinned": true}, nil)
	laptop.Must("deck.dock_pin", map[string]any{"project": "alpha", "pinned": true}, nil)
	m := menu(phone)
	if !slices.Equal(m.Dock, []string{"gamma", "alpha"}) {
		t.Fatalf("another device reads the pins in the order pinned: %v", m.Dock)
	}
	if label, pinned := press(m, "gamma"); label != "Unpin from dock" || pinned != false {
		t.Fatalf("a pinned module's entry unpins it: %q %v", label, pinned)
	}
	if label, pinned := press(m, "beta"); label != "Pin to dock" || pinned != true {
		t.Fatalf("an unpinned module's entry still pins it: %q %v", label, pinned)
	}
	var ru pinMenu
	e.In("ru").Must("deck.menu_get", nil, &ru)
	if label, _ := press(ru, "gamma"); label != words.In("ru")["Unpin from dock"] || label == "Unpin from dock" {
		t.Fatalf("the press speaks the owner's language: %q", label)
	}

	phone.Must("deck.dock_pin", map[string]any{"project": "gamma", "pinned": false}, nil)
	if m := menu(laptop); !slices.Equal(m.Dock, []string{"alpha"}) {
		t.Fatalf("unpinning one leaves the other: %v", m.Dock)
	}
	e.Refused("deck.dock_pin", map[string]any{"project": "nowhere", "pinned": true}, 404, "nowhere")

	e.Must("deck.dock_pin", map[string]any{"project": "beta", "pinned": true}, nil)
	e.Must("deck.project_delete", map[string]any{"project": "alpha"}, nil)
	if m := menu(laptop); !slices.Equal(m.Dock, []string{"beta"}) {
		t.Fatalf("a deleted module drops out of the dock: %v", m.Dock)
	}

	out, err := e.App.Gateway.Call(t.Context(), gateway.Call{Who: registry.Actor{Kind: registry.Agent, Workspace: 1, ProjectID: e.ProjectID("beta")},
		Command: "deck.dock_pin", Input: json.RawMessage(`{"project": "gamma", "pinned": true}`)})
	if err == nil {
		t.Fatalf("a module's process does not pin to the dock: %+v", out)
	}
	if m := menu(laptop); !slices.Equal(m.Dock, []string{"beta"}) {
		t.Fatalf("the refused pin changed nothing: %v", m.Dock)
	}
}
