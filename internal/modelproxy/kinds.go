package modelproxy

import (
	"encoding/json"
	"slices"

	"deck2/internal/registry"
)

// Kinds are what a model of deck's settings makes; search is a search service such as SearXNG.
const (
	KindText   = "text"
	KindImage  = "image"
	KindTTS    = "tts"
	KindSTT    = "stt"
	KindMusic  = "music"
	KindVideo  = "video"
	KindSearch = "search"
)

// Kinds are the kinds in the order a list shows them.
var Kinds = []string{KindText, KindImage, KindTTS, KindSTT, KindMusic, KindVideo, KindSearch}

// Kind is a kind in an input or a result, one of Kinds.
type Kind string

func (Kind) Enum() []string { return Kinds }

// RoleAgent is the work of agent turns; RoleWidget the agent that draws the views of the cards of modules.
const (
	RoleAgent  = "agent"
	RoleWidget = "widget"
)

// Roles are the works models are assigned to: agent turns, each kind, and widgets.
var Roles = slices.Concat([]string{RoleAgent}, Kinds, []string{RoleWidget})

// Role is a role in an input or a result, one of Roles.
type Role string

func (Role) Enum() []string { return Roles }

// Units are what a price per million of a model counts: tokens in and out, characters deck sent, or seconds of a
// recording the API reported.
const (
	UnitToken  = "token"
	UnitChar   = "char"
	UnitSecond = "second"
)

// APICLI is the API of a connection deck keeps itself for an agent CLI on the owner's subscription: no address, no
// key, its models run agent turns in the CLI of its name.
const APICLI = "cli"

// CLIEffort is the effort of the options of a model of a CLI, the one field they take.
func CLIEffort(options string) (string, error) {
	var o map[string]any
	if err := json.Unmarshal([]byte(options), &o); err != nil {
		return "", registry.Invalid("options are a JSON object: %v", err)
	}
	effort, ok := o["effort"].(string)
	if len(o) > 1 || len(o) == 1 && !ok {
		return "", registry.Invalid(`the options of a model of a CLI are its effort alone, such as {"effort": "low"}`)
	}
	return effort, nil
}
