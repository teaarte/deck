package manifest

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/publicsuffix"

	"deck2/internal/egress"
	"deck2/internal/registry"
	"deck2/schemas"
)

// The answers of the owner a grant keeps: always, until revoked or the print changes; no, which the module
// remembers and does not ask again.
const (
	Always = "always"
	No     = "no"
)

// Free is the print of a call of a model whose hops are all free or local: deck's own always on money holds to it,
// so a call that may reach a paid model asks. spec: MDL-041
const Free = "free"

// Grant is an answer of the owner to a right of a module on one subject, to the print of the subject; Local are the local
// addresses the owner saw a name lead to, Marked an always that also holds on a turn that read text from outside.
type Grant struct {
	Right   string
	Who     string
	Subject string
	Answer  string
	Print   string
	Local   []netip.Addr
	Marked  bool
}

// Grants are the answers of the owner to the rights of one module.
type Grants []Grant

// gives says the grant answers always to need on subject, the print it holds to being the need's.
func (g Grant) gives(n registry.Need, subject string) bool {
	return g.Answer == Always && g.Right == n.Right && g.Who == whom(n.Right, n.Who) && g.Subject == subject &&
		(g.Print == "" || g.Print == n.Print)
}

// Declares says the module declared the right of need on a subject that covers its subject.
func (m *Manifest) Declares(n registry.Need) bool {
	for _, d := range m.Rights {
		if d.Right == n.Right && d.Whom() == whom(n.Right, n.Who) && slices.ContainsFunc(d.What, func(s string) bool { return Covers(n.Right, s, n.Subject) }) {
			return true
		}
	}
	return false
}

// LoginNeed is the need of an agent on login of the CLI cli: the login's own when declared and the owner answered it,
// else the CLI's, which covers each login of it, else the login's; false when the module declares neither.
func (m *Manifest) LoginNeed(g Grants, cli, login string) (registry.Need, bool) {
	if own := (registry.Need{Right: Login, Subject: login}); login != "" && m.Declares(own) && (g.Denies(own) || m.Holds(g, own)) {
		return own, true
	}
	for _, s := range []string{cli, login} {
		if n := (registry.Need{Right: Login, Subject: s}); s != "" && m.Declares(n) {
			return n, true
		}
	}
	return registry.Need{Right: Login, Subject: login}, false
}

// Names says the module declared the subject of need by name, not as any: an injection does not choose where it goes.
func (m *Manifest) Names(n registry.Need) bool {
	for _, d := range m.Rights {
		if d.Right == n.Right && d.Whom() == whom(n.Right, n.Who) && slices.ContainsFunc(d.What, func(s string) bool { return s != "*" && Covers(n.Right, s, n.Subject) }) {
			return true
		}
	}
	return false
}

// Holds says the module holds need: a declared subject that covers it the owner answered always, to its print.
func (m *Manifest) Holds(g Grants, n registry.Need) bool {
	return m.holds(g, n, func(string) bool { return false })
}

// HoldsMarked says the module holds need by a grant the owner said also holds on a turn that read text from outside.
func (m *Manifest) HoldsMarked(g Grants, n registry.Need) bool {
	return m.Holds(slices.DeleteFunc(slices.Clone(g), func(x Grant) bool { return !x.Marked }), n)
}

// Reads says the module holds need of data of another module: Holds by a subject that is no service of its own, whose
// name may be another module's.
func (m *Manifest) Reads(g Grants, n registry.Need) bool { return m.holds(g, n, m.service) }

func (m *Manifest) holds(g Grants, n registry.Need, skip func(string) bool) bool {
	for _, d := range m.Rights {
		if d.Right != n.Right || d.Whom() != whom(n.Right, n.Who) {
			continue
		}
		for _, s := range d.What {
			if !skip(s) && Covers(n.Right, s, n.Subject) && slices.ContainsFunc(g, func(x Grant) bool { return x.gives(n, s) }) {
				return true
			}
		}
	}
	return false
}

// Denies says the owner answered no to need on its subject: the module does not use it and does not ask.
func (g Grants) Denies(n registry.Need) bool {
	return slices.ContainsFunc(g, func(x Grant) bool {
		return x.Answer == No && x.Right == n.Right && x.Who == whom(n.Right, n.Who) && x.Subject == n.Subject
	})
}

// Answered is the answer to need on its subject, of the owner or deck's on free models, and whether there is one.
func (g Grants) Answered(n registry.Need) (Grant, bool) {
	i := slices.IndexFunc(g, func(x Grant) bool {
		return x.Right == n.Right && x.Who == whom(n.Right, n.Who) && x.Subject == n.Subject
	})
	if i < 0 {
		return Grant{}, false
	}
	return g[i], true
}

// Gives says the owner answered always to need on its subject itself, declared or not: a command of deck or a site
// of the browser that no manifest names.
func (g Grants) Gives(n registry.Need) bool {
	return slices.ContainsFunc(g, func(x Grant) bool { return x.gives(n, n.Subject) })
}

// Held are the declared subjects of a right whom it opens to the owner answered always, each once.
func (m *Manifest) Held(g Grants, right, who string) []string {
	var out []string
	for _, d := range m.Rights {
		if d.Right != right || d.Whom() != whom(right, who) {
			continue
		}
		for _, s := range d.What {
			if !slices.Contains(out, s) && slices.ContainsFunc(g, func(x Grant) bool { return x.gives(registry.Need{Right: right, Who: who, Subject: s}, s) }) {
				out = append(out, s)
			}
		}
	}
	return out
}

// Policy is where the network the owner granted lets the programs or agents of who go: the policy egress takes, a
// name granted as of the local network with the addresses its grant keeps.
func (m *Manifest) Policy(g Grants, who string) egress.Policy {
	p := egress.Hosts(m.Held(g, Network, who)...)
	for i, place := range p.Granted {
		if j := slices.IndexFunc(g, func(x Grant) bool {
			return len(x.Local) > 0 && x.gives(registry.Need{Right: Network, Who: who, Subject: place.Host}, place.Host)
		}); j >= 0 {
			p.Granted[i].Local = g[j].Local
		}
	}
	return p
}

// Covers says a declared subject of a right covers what a call acts on: itself; * of a network any name, a domain its
// subdomains; * of data all, a module its data, *:models and *:runs; * of files folders; * of modules all, a module its commands.
func Covers(right, has, want string) bool {
	if has == want {
		return true
	}
	switch right {
	case Network:
		_, literal := address(want)
		return has == "*" && !literal || !literal && strings.HasSuffix(want, "."+has)
	case Data:
		p, rest, _ := strings.Cut(want, ":")
		return has == "*" || rest == "" && (strings.HasPrefix(want, has+".") || strings.HasPrefix(want, has+"/")) || has == "*:"+rest && p != ""
	case Files:
		return has == "*" && want != GPU
	case Modules:
		return has == "*" || strings.HasPrefix(want, has+".")
	}
	return false
}

// ToolRight is the right an HTTP tool signed by login, if any, needs: network on its host for GET or HEAD, else send on
// the tool, or its author's; a key makes it data, never only the network; its login's right when that ranks higher.
func ToolRight(t HTTPTool, login *HTTPTool) (right, subject string) {
	keyed := len(toolSecrets(t)) > 0
	right = Send
	if t.Method == "GET" || t.Method == "HEAD" {
		right = Network
	}
	right = cmp.Or(t.Right, right)
	if right == Network && keyed {
		right = Data
	}
	if login != nil {
		if l, _ := ToolRight(*login, nil); rankOf(l) > rankOf(right) {
			right = l
		}
	}
	if right != Network {
		return right, t.Name
	}
	return Network, ToolHost(t)
}

// ToolHost is the host an HTTP tool calls, empty for a URL from a secret or one that does not parse.
func ToolHost(t HTTPTool) string {
	u, err := url.Parse(t.URL)
	if err != nil || strings.HasPrefix(t.URL, SecretPrefix) {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// ServerRight is the right a tool of an MCP server needs: the one its manifest names, else send.
func ServerRight(s MCPServer, tool string) string { return cmp.Or(s.Right[tool], Send) }

// rankOf orders the rights of an HTTP call: the network, the data, then send or a right its author names.
func rankOf(right string) int {
	switch right {
	case Network:
		return 0
	case Data:
		return 1
	}
	return 2
}

// ToolPrint is what an HTTP tool signed by login, if any, sends as it is now, the login's request too: the print an
// answer of always to it holds to.
func ToolPrint(t HTTPTool, login *HTTPTool) string {
	sent := map[string]any{"method": t.Method, "url": t.URL, "hosts": t.Hosts, "headers": t.Headers, "body": t.Body, "auth": t.Auth}
	if login != nil {
		sent["login"] = json.RawMessage(ToolPrint(*login, nil))
	}
	b, _ := json.Marshal(sent)
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v any
	if d.Decode(&v) != nil {
		return string(b)
	}
	out, _ := json.Marshal(v)
	return string(out)
}

// CommandNeed is the right a call of a command of the module needs: send on it when it declares that, else none.
func (m *Manifest) CommandNeed(name string) (registry.Need, bool) {
	n := registry.Need{Right: Send, Subject: name}
	c := m.Command(name)
	if c == nil || !m.Declares(n) {
		return registry.Need{}, false
	}
	n.Print = c.Executor.Type + "/" + c.Executor.Tool
	return n, true
}

// PrintOf is the print of what a right of the module acts on as its manifest has it, which an answer of always holds
// to: of its HTTP tool or command of that name, empty for any other subject.
func (m *Manifest) PrintOf(n registry.Need) string {
	if n.Right == Network {
		return ""
	}
	for _, t := range m.Tools.HTTP {
		if right, subject := ToolRight(t, m.Login(t)); t.Name == n.Subject && right == n.Right && subject == n.Subject {
			return ToolPrint(t, m.Login(t))
		}
	}
	if c, ok := m.CommandNeed(n.Subject); ok && n.Right == Send {
		return c.Print
	}
	return ""
}

// MayWrite reports whether the agents and scripts of the project may write the document of this name, or the
// documents of a folder named with "/" at its end.
func (m *Manifest) MayWrite(name string) bool {
	return slices.ContainsFunc(m.Writes, func(w string) bool {
		return w == name || strings.HasSuffix(w, "/") && strings.HasPrefix(name, w)
	})
}

// Uses are the connections, models and @roles the module declares it spends money through.
func (m *Manifest) Uses() []string {
	var out []string
	for _, d := range m.Rights {
		if d.Right == Money {
			for _, s := range d.What {
				if !slices.Contains(out, s) {
					out = append(out, s)
				}
			}
		}
	}
	return out
}

// Called are the uses of Uses but those of its commands of type model: what its scripts and agents call models through.
func (m *Manifest) Called() []string {
	return slices.DeleteFunc(m.Uses(), func(u string) bool {
		return slices.ContainsFunc(m.Commands, func(c Command) bool {
			return c.Executor.Type == "model" && cmp.Or(c.Executor.Model, "@"+c.Executor.Kind) == u
		})
	})
}

// DataOf is what the module declares it reads of the data of other modules: whole projects, collections as
// project.collection, documents as project/name, models and runs as project:models and project:runs.
func (m *Manifest) DataOf() []string {
	var out []string
	for _, d := range m.Rights {
		if d.Right == Data {
			out = append(out, d.What...)
		}
	}
	return out
}

// service says a subject of data names a tool of the module or a tool of its MCP server, a service it reads with
// a key, rather than another module.
func (m *Manifest) service(subject string) bool {
	if slices.ContainsFunc(m.Tools.HTTP, func(t HTTPTool) bool { return t.Name == subject }) {
		return true
	}
	server, _, ok := strings.Cut(subject, ".")
	_, declared := m.Tools.MCP.Servers[server]
	return ok && declared
}

// Keyed says the owner's always to need takes a fresh passkey, so enabling the module does not give it: by the key of
// its row of the catalog, wide on *, an agent's shell, data that is no own service, nor runs or models, or that Posts.
func (m *Manifest) Keyed(n registry.Need) bool {
	r, ok := RightOf(n.Right)
	switch {
	case !ok || r.Key == KeyAlways:
		return true
	case r.Key == KeyNever:
		return false
	case n.Right == Network:
		return whom(n.Right, n.Who) == Agents || n.Subject == "*"
	}
	if m.Posts(n) {
		return true
	}
	_, rest, _ := strings.Cut(n.Subject, ":")
	return !(m != nil && m.service(n.Subject)) && rest != "models" && rest != "runs"
}

// Posts says need is data on an HTTP tool of the module of a method other than GET or HEAD whose author names it a
// read: it sends a request body with the owner's key.
func (m *Manifest) Posts(n registry.Need) bool {
	return m != nil && n.Right == Data && slices.ContainsFunc(m.Tools.HTTP, func(t HTTPTool) bool {
		right, subject := ToolRight(t, m.Login(t))
		return t.Name == n.Subject && subject == n.Subject && right == Data && t.Method != "GET" && t.Method != "HEAD"
	})
}

// SendsBody says the module's HTTP tool of that name is of a method other than GET or HEAD: it carries a request body
// its caller writes, whatever right its author names.
func (m *Manifest) SendsBody(tool string) bool {
	return m != nil && slices.ContainsFunc(m.Tools.HTTP, func(t HTTPTool) bool {
		return t.Name == tool && t.Method != "GET" && t.Method != "HEAD"
	})
}

// SaysOn is what a right lets the module do on one subject, in deck's words translated by tr: a tool that posts says
// it sends.
func (m *Manifest) SaysOn(tr func(string) string, right, who, subject string) string {
	if m.Posts(registry.Need{Right: right, Who: who, Subject: subject}) {
		return fmt.Sprintf(tr(postSays), subject)
	}
	return Says(tr, right, who, []string{subject})
}

// RunUSD is the most a run spends on need of money by the owner's always: the least cap of the declarations that cover
// it, zero when none of them has one.
func (m *Manifest) RunUSD(n registry.Need) float64 {
	var cap float64
	for _, d := range m.Rights {
		if d.Right == Money && d.RunUSD > 0 && (cap == 0 || d.RunUSD < cap) && slices.ContainsFunc(d.What, func(s string) bool { return Covers(Money, s, n.Subject) }) {
			cap = d.RunUSD
		}
	}
	return cap
}

// Widens says next declares a right on a subject m does not, a higher cap of money per run or none where m has one, or
// a url m has not: a way out of deck a press takes with no call to it.
func (m *Manifest) Widens(next *Manifest) bool {
	had := m.urls()
	for u := range next.urls() {
		if !had[u] {
			return true
		}
	}
	for _, d := range next.Rights {
		for _, s := range d.What {
			n := registry.Need{Right: d.Right, Who: d.Who, Subject: s}
			if !m.Declares(n) {
				return true
			}
			if was := m.RunUSD(n); d.Right == Money && was > 0 && (d.RunUSD == 0 || d.RunUSD > was) {
				return true
			}
		}
	}
	return false
}

// urls are the urls of the buttons of m's screens and widget, fixed or expressions, as m writes them.
func (m *Manifest) urls() map[string]bool {
	out := map[string]bool{}
	var walk func(blocks []Block)
	walk = func(blocks []Block) {
		for _, b := range blocks {
			for _, a := range append(slices.Clone(b.Actions), b.Head...) {
				if a.URL != "" {
					out[a.URL] = true
				}
			}
			walk(b.Blocks)
			for _, t := range b.Tabs {
				walk(t.Blocks)
			}
		}
	}
	for _, s := range m.Screens {
		walk(s.All())
	}
	if m.Widget != nil {
		walk(m.Widget.Blocks)
	}
	return out
}

// Others are the data subjects of the module that are not its own services: other modules, memory, everything.
func (m *Manifest) Others() []string {
	return slices.DeleteFunc(m.DataOf(), m.service)
}

// Services are the data subjects of the module that are its own services, by the name of its tool or server.
func (m *Manifest) Services() []string {
	return slices.DeleteFunc(m.DataOf(), func(s string) bool { return !m.service(s) })
}

// checkRights warns of subjects deck cannot read, an agent's network beside a login or beside the data of others, a
// tool or a model command whose right is not declared, and an undo that names nothing.
func (m *Manifest) checkRights() {
	warn := func(format string, a ...any) { m.warnings = append(m.warnings, fmt.Sprintf(format, a...)) }
	var agentNet bool
	for i, d := range m.Rights {
		if d.Who != "" && d.Right != Network {
			warn("rights[%d]: who is only of network", i)
		}
		if d.RunUSD != 0 && (d.Right != Money || d.RunUSD < 0) {
			warn("rights[%d]: run_usd is of money alone, a sum in US dollars above zero", i)
		}
		agentNet = agentNet || d.Whom() == Agents
		for _, s := range d.What {
			if why := m.badSubject(d.Right, s); why != "" {
				warn("rights[%d]: %q: %s", i, s, why)
			}
		}
	}
	if agentNet && slices.ContainsFunc(m.Rights, func(d Declared) bool { return d.Right == Login }) {
		warn("rights: an agent on a subscription login never gets the network in its shell; take out the network of who agent, or the login")
	}
	if agentNet && len(m.Others()) > 0 {
		warn("rights: the agents of a module that reads the data of others never get the network in their shells; take out the network of who agent, or that data")
	}
	for _, t := range m.Tools.HTTP {
		right, subject := ToolRight(t, m.Login(t))
		if subject != "" && !m.SignsIn(t.Name) && !m.Declares(registry.Need{Right: right, Subject: subject}) {
			warn("http tool %q: it needs the right %s on %s; declare it in rights with why", t.Name, right, subject)
		}
		if t.Undo != "" && !m.knownAction(t.Undo) {
			warn("http tool %q undo: %q is neither a command nor a tool of this module", t.Name, t.Undo)
		}
	}
	for _, c := range m.Commands {
		if c.Executor.Type == "model" {
			if use := cmp.Or(c.Executor.Model, "@"+c.Executor.Kind); !m.Declares(registry.Need{Right: Money, Subject: use}) {
				warn("command %q: its model goes through %s; declare it under money in rights with why", c.Name, use)
			}
		}
		if f := c.Executor.Folder; !f.IsZero() && !m.Declares(registry.Need{Right: Files, Subject: cmp.Or(f.Name, "*")}) {
			warn("command %q: its agent works in the folder %s; declare it under files in rights with why", c.Name, cmp.Or(f.Name, "*"))
		}
		if c.Undo != "" && (c.Undo == c.Name || !m.knownAction(c.Undo)) {
			warn("command %q undo: %q is neither another command nor a tool of this module", c.Name, c.Undo)
		}
	}
	for name, s := range m.Tools.MCP.Servers {
		for tool, r := range s.Right {
			if r != Network && !m.Declares(registry.Need{Right: r, Subject: name + "." + tool}) {
				warn("mcp server %q: tool %s needs the right %s; declare %s.%s under it in rights with why", name, tool, r, name, tool)
			}
		}
	}
}

// badSubject is why deck cannot read a subject of a right, empty when it can.
func (m *Manifest) badSubject(right, s string) string {
	switch right {
	case Network:
		host, literal := address(s)
		switch {
		case s == "*" || literal:
		case strings.ContainsAny(s, "/?#@ ") || host == "":
			return "a host is example.com or host:port, not a URL"
		default:
			if suffix, icann := publicsuffix.PublicSuffix(host); suffix == host && (icann || strings.Contains(host, ".")) {
				return "a public suffix would open every site under it; name the site"
			}
		}
	case Login:
		if !schemas.ProjectName.MatchString(s) {
			return "a login is claude-code, codex or the name of another login of them in Settings → Models"
		}
	case Files:
		if s != GPU && s != "*" && !schemas.Name.MatchString(s) {
			return "files are gpu or the name of a folder of the project"
		}
	}
	return ""
}

// address is the host of a domain without its port, and whether the domain is an IP address or a network.
func address(d string) (host string, literal bool) {
	host = d
	if h, _, err := net.SplitHostPort(d); err == nil {
		host = strings.Trim(h, "[]")
	}
	_, prefixErr := netip.ParsePrefix(d)
	_, ipErr := netip.ParseAddr(strings.Trim(host, "[]"))
	return host, prefixErr == nil || ipErr == nil
}
