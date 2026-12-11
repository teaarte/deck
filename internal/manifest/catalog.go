package manifest

import (
	"deck2/internal/egress"
	"fmt"
	"slices"
	"strings"
)

// The rights of deck's catalog by name: all a module may ask the owner for beyond its own records, documents and files.
const (
	Network = "network"
	Login   = "login"
	Data    = "data"
	Files   = "files"
	Money   = "money"
	Send    = "send"
	Modules = "modules"
)

// Whom a network right opens to: the programs of a module, deck's tools for it among them, or the shells of its agents.
const (
	Programs = "programs"
	Agents   = "agent"
)

// GPU is the subject of files that is the graphics card.
const GPU = "gpu"

// Right is a row of the catalog: its name and title, what it lets a module do with %s for its subjects, whether it is
// a way out rather than something of value, and on which subjects an answer of always to it takes a fresh passkey.
type Right struct {
	Name  string
	Title string
	Says  string
	Exit  bool
	Key   Key
}

// Key is on which subjects of a right an answer of always takes the owner's fresh passkey.
type Key string

const (
	// KeyNever is no subject: the right stays near the module.
	KeyNever Key = ""
	// KeyAlways is all subjects.
	KeyAlways Key = "always"
	// KeyWide is the whole internet, the shell of an agent, the data of others and a module's own HTTP tool that posts:
	// not its other own services, nor the records deck keeps of models and runs.
	KeyWide Key = "wide"
)

// keySays is on which subjects of a right of each key an answer of always takes the owner's fresh passkey.
var keySays = map[Key]string{
	KeyNever:  "none",
	KeyAlways: "all",
	KeyWide:   "*, the shells of agents, the data of others and the module's own HTTP tools that post, not its other own services, :models or :runs",
}

// Catalog is the closed list of rights; an eighth is the owner's decision and a row here, not a field of a manifest.
var Catalog = []Right{
	{Network, "Network", "its programs reach %s and may send its data there", true, KeyWide},
	{Login, "Subscription login", "its agents work on your subscription login: %s", false, KeyAlways},
	{Data, "Your data", "it reads your data: %s", false, KeyWide},
	{Files, "Files and folders", "it uses on your machine: %s", false, KeyNever},
	{Money, "Money", "it spends money through %s", true, KeyAlways},
	{Send, "Sending in your name", "it acts in your name: %s", true, KeyAlways},
	{Modules, "Other modules", "it calls other modules and changes their data, manifests, documents, runs and triggers: %s", true, KeyAlways},
}

// agentSays is what a network right of the shells of agents lets a module do; localSays what one on the local network
// of deck's machine lets its programs do; postSays what data on a tool of another method its author names a read does.
const (
	agentSays = "its agents reach %s on their own, so its data and folders may go there"
	localSays = "its programs reach %s on your local network and may send its data there"
	postSays  = "it reads your data: %s; it sends the request body there, only to read by its author's word"
)

// Names are the names of the rights of the catalog, in its order.
func Names() []string {
	out := make([]string, len(Catalog))
	for i, r := range Catalog {
		out[i] = r.Name
	}
	return out
}

// rightEnum gives the right of a declared right its names and its passkeys from the catalog, their one home.
func rightEnum(defs map[string]any) {
	p := defs["right"].(map[string]any)["properties"].(map[string]any)["right"].(map[string]any)
	keys := make([]string, len(Catalog))
	for i, r := range Catalog {
		keys[i] = fmt.Sprintf("%s on %s", r.Name, keySays[r.Key])
	}
	p["enum"] = Names()
	p["description"] = fmt.Sprintf("%s Enabling the module grants what takes no passkey; an answer of always takes the owner's fresh passkey: %s.",
		p["description"], strings.Join(keys, "; "))
}

// RightName is the name of a right of the catalog in an input or a result, its enum the catalog's.
type RightName string

func (RightName) Enum() []string { return Names() }

// RightOf is the row of the catalog of a right; false for a name outside it.
func RightOf(name string) (Right, bool) {
	i := slices.IndexFunc(Catalog, func(r Right) bool { return r.Name == name })
	if i < 0 {
		return Right{}, false
	}
	return Catalog[i], true
}

// Declared is a right a module may ask for: the right, its subjects, why in the module's words, whom of a network, and
// of money the most a run spends by the owner's always, in US dollars (zero for no cap).
type Declared struct {
	Right  string   `json:"right"`
	What   []string `json:"what"`
	Why    string   `json:"why"`
	Who    string   `json:"who,omitempty"`
	RunUSD float64  `json:"run_usd,omitempty"`
}

// Whom is whom a declared right opens to: programs or agents for a network, nobody else's for the rest.
func (d Declared) Whom() string { return whom(d.Right, d.Who) }

// WhomOf is whom a right opens to as grants keep it: programs or agents for a network, empty for the rest.
func WhomOf(right, who string) string { return whom(right, who) }

func whom(right, who string) string {
	if right != Network {
		return ""
	}
	if who == "" {
		return Programs
	}
	return who
}

// AnySite is how a network on * reads to the owner. spec: GATE-042
const AnySite = "any site"

// Site is how site s of a network right reads to the owner: * is any site.
func Site(tr func(string) string, s string) string {
	if s == "*" {
		return tr(AnySite)
	}
	return s
}

// Says is what a right lets a module do on its subjects, in deck's words of the catalog translated by tr; local are
// the subjects deck found lead into the local network, beside its addresses and networks.
func Says(tr func(string) string, right, who string, subjects []string, local ...string) string {
	r, ok := RightOf(right)
	text := r.Says
	switch {
	case whom(right, who) == Agents:
		text = agentSays
	case !ok:
		return right + ": " + strings.Join(subjects, ", ")
	case right == Network && len(subjects) > 0 && !slices.ContainsFunc(subjects, func(s string) bool { return !egress.Local(s) && !slices.Contains(local, s) }):
		text = localSays
	}
	if right == Network {
		subjects = slices.Clone(subjects)
		for i, s := range subjects {
			subjects[i] = Site(tr, s)
		}
	}
	return fmt.Sprintf(tr(text), strings.Join(subjects, ", "))
}
