package acp

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"deck2/internal/provider"
)

// Launch is what a run gives the profile of an agent to start it from.
type Launch struct {
	Binary string
	// ModelURL is deck's proxy to the model API; the agent sends Key, the proxy puts the real key in.
	ModelURL, Model, Key string
}

// Agent is the profile of an ACP agent: the command that starts it on a model of deck, alone in its home.
type Agent struct {
	// Command starts the agent; its first word is the program, a name deck looks up or a path.
	Command []string
	// Env are KEY=value lines of its environment; {model_url}, {model} and {key} take deck's proxy, the model and
	// the stand-in key of the turn, which only deck's proxy takes.
	Env []string
	// Skills is the folder in the home where the agent finds skills, so none is written in the folder it works in.
	Skills string
	// Tools are the tools of its own a request of the agent carries beside deck's.
	Tools int
}

// Shipped are the ACP agents deck ships; the owner adds others as rows of the same shape (deck.agent_set).
// spec/docs/spikes/acp.md has what each one does.
var Shipped = map[string]Agent{"goose": {Command: []string{"goose", "acp"}, Env: gooseEnv, Skills: ".agents/skills", Tools: 6}}

// gooseExtensions are the built-in extensions of a session of deck, six tools: files and shell, and skills; the rest
// (memory, sub-agents, schedules, apps) outlive or leave the turn.
var gooseExtensions = []string{"developer", "skills"}

// MemoryOff keeps Goose's own memory off: only its extensions of files, shell and skills are on.
var MemoryOff = []string{"EXTENSIONS=" + strings.Join(gooseExtensions, ",")}

var gooseTools = func() string {
	on := make([]string, len(gooseExtensions))
	for i, n := range gooseExtensions {
		on[i] = fmt.Sprintf(`%q: {"enabled": true, "type": "platform", "name": %q, "description": "", "bundled": true}`, n, n)
	}
	return "{" + strings.Join(on, ", ") + "}"
}()

var gooseEnv = []string{"GOOSE_PROVIDER=openai", "GOOSE_MODEL={model}", "OPENAI_BASE_URL={model_url}", "OPENAI_API_KEY={key}",
	"GOOSE_MODE=auto", "GOOSE_DISABLE_KEYRING=1", "GOOSE_TELEMETRY_OFF=1", "EXTENSIONS=" + gooseTools}

// Start is the argv and environment of the agent: its command on the program of l and its template filled.
func (g Agent) Start(l Launch) (argv, env []string) {
	fill := strings.NewReplacer("{model_url}", l.ModelURL, "{model}", l.Model, "{key}", l.Key)
	argv = append([]string{l.Binary}, g.Command[1:]...)
	for _, kv := range g.Env {
		env = append(env, fill.Replace(kv))
	}
	return argv, env
}

// Program is the program the agent starts with.
func (g Agent) Program() string { return g.Command[0] }

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// reserved are the variables the box sets itself.
var reserved = []string{"HOME", "PATH", "TMPDIR", "HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "ALL_PROXY"}

// Check refuses a profile deck cannot start: no program, a line of its environment that is no KEY=value or sets a
// variable of the box.
func (g Agent) Check() error {
	if len(g.Command) == 0 || strings.TrimSpace(g.Command[0]) == "" {
		return fmt.Errorf("an agent needs the command that starts it, its program first")
	}
	if p := g.Command[0]; strings.Contains(p, "/") && !filepath.IsAbs(p) {
		return fmt.Errorf("the program of an agent is a name deck looks up or an absolute path, not %q", p)
	}
	for _, kv := range g.Env {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || !envName.MatchString(k) {
			return fmt.Errorf("a line of the environment is KEY=value, not %q", kv)
		}
		if slices.Contains(reserved, strings.ToUpper(k)) {
			return fmt.Errorf("%s is set by deck's box, not by an agent's environment", k)
		}
	}
	if g.Skills != "" && (filepath.IsAbs(g.Skills) || !filepath.IsLocal(g.Skills)) {
		return fmt.Errorf("skills is a folder inside the agent's home, such as .agents/skills, not %q", g.Skills)
	}
	return nil
}

// caps are what an ACP agent has beyond every provider: a model on the owner's hardware.
func caps(noCloud bool) provider.Caps {
	if noCloud {
		return provider.Caps{provider.NoCloud}
	}
	return nil
}
