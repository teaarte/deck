package manifest

import (
	"maps"
	"slices"
	"strings"
)

// Press is a button deck drew for the client: the fields of an Action resolved for one item, with no expression left.
// Tone and Role come from its verb (verbs.go).
type Press struct {
	Label   string         `json:"label,omitempty"`
	Verb    string         `json:"verb,omitempty"`
	Icon    string         `json:"icon,omitempty"`
	Tone    string         `json:"tone,omitempty"`
	Role    string         `json:"role,omitempty"`
	Primary bool           `json:"primary,omitempty"`
	Command string         `json:"command,omitempty"`
	Params  map[string]any `json:"params,omitzero"`
	// Input is the param the owner types before the call; Until the time after which the button is gone.
	Input   string `json:"input,omitempty"`
	Until   string `json:"until,omitempty"`
	Project string `json:"project,omitempty"`
	Screen  string `json:"screen,omitempty"`
	Record  int64  `json:"record,omitempty"`
	// URL is the outside site the client opens in a new tab, with no call to deck.
	URL string `json:"url,omitempty"`
	// Stays is a command of a custom block's button that needs no right; FromBlock and FromItems as in Action.
	Stays     bool     `json:"stays,omitempty"`
	FromBlock []string `json:"from_block,omitempty"`
	FromItems []string `json:"from_items,omitempty"`
	Confirm   bool     `json:"confirm,omitempty"`
	Hold      bool     `json:"hold,omitempty"`
	// Parts is the read that lists what a confirmed call acts on, under the label of its button.
	Parts   string   `json:"parts,omitempty"`
	Options []string `json:"options,omitzero"`
	// Labels, Groups, Notes and Logos say each option, in the order of Options.
	Labels   []string `json:"labels,omitempty"`
	Groups   []string `json:"groups,omitempty"`
	Notes    []string `json:"notes,omitempty"`
	Logos    []string `json:"logos,omitempty"`
	Pick     string   `json:"pick,omitempty"`
	Chat     bool     `json:"chat,omitempty"`
	Download bool     `json:"download,omitempty"`
	// Draft is the text a new topic of the chat waits with in its input, not sent.
	Draft string `json:"draft,omitempty"`
	// Browser is the step of the browser around the call.
	Browser string `json:"browser,omitempty"`
	// Greyed is why an entity cannot do what the button does; the button stands greyed and calls nothing.
	Greyed string `json:"greyed,omitempty"`
}

// Open is the button of verb open that moves to a screen, with the record it shows when not zero.
func Open(screen string, record int64) *Press {
	return &Press{Verb: "open", Screen: screen, Record: record}
}

// Call is a button that calls command with params, under the label of verb.
func Call(verb, command string, params map[string]any) *Press {
	return &Press{Verb: verb, Command: command, Params: params}
}

// Answer is a call whose param input the owner types or gives before it goes.
func Answer(verb, command, input string, params map[string]any) *Press {
	return &Press{Verb: verb, Command: command, Params: params, Input: input}
}

// With is the button with params, for a move to a screen that takes them.
func (p *Press) With(params map[string]any) *Press {
	p.Params = params
	return p
}

// Unpressed says a press never stands for a call that needs right: money, the owner's data or other modules.
// spec: GATE-016
func Unpressed(right string) bool {
	return right == Money || right == Data || right == Modules
}

// Unpressed says a press never stands for a call of the module's own tool name: an HTTP tool with a key or a right
// of Unpressed, or a tool of its MCP server with such a right or a server given a key.
func (m *Manifest) Unpressed(name string) bool {
	if m == nil {
		return false
	}
	for _, t := range m.Tools.HTTP {
		if t.Name == name {
			right, _ := ToolRight(t, m.Login(t))
			return Unpressed(right) || len(toolSecrets(t)) > 0 || m.Login(t) != nil && len(toolSecrets(*m.Login(t))) > 0
		}
	}
	server, tool, ok := strings.Cut(name, ".")
	s, declared := m.Tools.MCP.Servers[server]
	return ok && declared && (Unpressed(ServerRight(s, tool)) || len(secretRefs(s)) > 0)
}

// Literal says every value of the call is one the manifest writes, with no expression over the row or a setting.
func (w Allowed) Literal() bool {
	return !slices.ContainsFunc(slices.Collect(maps.Values(w.Params)), func(v string) bool { return strings.HasPrefix(v, "=") })
}
