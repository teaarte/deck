package upgrade

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"deck2/schemas"
	"encoding/json"
	"slices"
	"strings"
)

// Rights17 is the mark of a workspace whose modules format 17 moved to deck's catalog of rights: what it granted
// always, whose data may go to the network and whose agents no longer reach it, the text of a note to the owner.
const Rights17 = "rights:format17"

// RightsTokens is the mark of a workspace whose automation tokens migration 86 moved to rights of the catalog: the
// modules each reaches now, the text of a note to the owner.
const RightsTokens = "rights:tokens"

// Carried is the why format 17 gives a right it carries over, which a read of rights gives as the module's description.
const Carried = "the module needs it for its work"

// Traced says a why is what format 17 wrote, not the words of the module.
func Traced(why string) bool { return why == Carried }

// decl17 is a right a manifest of format 16 makes its module declare.
type decl17 struct{ right, who, subject string }

// cliProviders are the providers of a command that run, or may run, on a subscription login.
var cliProviders = []string{"", "claude-code", "codex", "free"}

// agentHosts are what the shell of an agent with any domain reached in format 16 beside them.
var agentHosts = []string{"pypi.org", "files.pythonhosted.org", "registry.npmjs.org", "proxy.golang.org", "sum.golang.org",
	"github.com", "codeload.github.com", "objects.githubusercontent.com", "huggingface.co", "hf.co"}

type format16Manifest struct {
	Version         json.Number `json:"version"`
	AllowedExternal []string    `json:"allowed_external"`
	Domains         struct {
		Read []string `json:"read"`
		Act  []string `json:"act"`
	} `json:"domains"`
	Reads []struct {
		Project     string   `json:"project"`
		Collections []string `json:"collections"`
		Documents   []string `json:"documents"`
		Models      bool     `json:"models"`
		Runs        bool     `json:"runs"`
	} `json:"reads"`
	Models   []string `json:"models"`
	GPU      bool     `json:"gpu"`
	Commands []struct {
		Name     string `json:"name"`
		Class    string `json:"class"`
		Provider string `json:"provider"`
		Executor struct {
			Type   string `json:"type"`
			Model  string `json:"model"`
			Kind   string `json:"kind"`
			Folder any    `json:"folder"`
		} `json:"executor"`
	} `json:"commands"`
	Tools struct {
		HTTP []map[string]json.RawMessage `json:"http"`
		MCP  struct {
			Servers map[string]struct {
				Classes map[string]string `json:"classes"`
			} `json:"servers"`
		} `json:"mcp"`
	} `json:"tools"`
}

// rights16 are the rights a manifest of format 16 declares in format 17; ok is false for a text of another format.
func rights16(text string) (out []decl17, ok bool) {
	var m format16Manifest
	d := json.NewDecoder(strings.NewReader(text))
	d.UseNumber()
	if d.Decode(&m) != nil || m.Version.String() != "16" {
		return nil, false
	}
	add := func(right, who, subject string) {
		if d := (decl17{right, who, subject}); !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	for _, h := range append(slices.Clone(m.Domains.Read), m.Domains.Act...) {
		add("network", "programs", strings.TrimPrefix(strings.ToLower(strings.TrimSpace(h)), "*."))
	}
	logins, agents := []string{}, false
	for _, c := range m.Commands {
		if c.Executor.Type != "agent" {
			continue
		}
		agents = true
		base, _, _ := strings.Cut(c.Provider, "@")
		switch {
		case base == "claude-code" || base == "codex":
			logins = append(logins, base)
		case slices.Contains(cliProviders, base):
			logins = append(logins, "claude-code", "codex")
		}
	}
	slices.Sort(logins)
	for _, l := range slices.Compact(logins) {
		add("login", "", l)
	}
	if agents && len(logins) == 0 && len(m.Domains.Read) > 0 {
		for _, h := range append(slices.Clone(m.Domains.Read), agentHosts...) {
			add("network", "agent", strings.TrimPrefix(strings.ToLower(strings.TrimSpace(h)), "*."))
		}
	}
	for _, r := range m.Reads {
		if r.Models {
			add("data", "", r.Project+":models")
		}
		if r.Runs {
			add("data", "", r.Project+":runs")
		}
		if r.Project == "*" || (r.Models || r.Runs) && len(r.Collections)+len(r.Documents) == 0 {
			continue
		}
		for _, c := range r.Collections {
			add("data", "", r.Project+"."+c)
		}
		for _, doc := range r.Documents {
			add("data", "", r.Project+"/"+doc)
		}
		if len(r.Collections)+len(r.Documents) == 0 {
			add("data", "", r.Project)
		}
	}
	if m.GPU {
		add("files", "", "gpu")
	}
	uses := slices.Clone(m.Models)
	for _, c := range m.Commands {
		switch c.Executor.Type {
		case "model":
			uses = append(uses, cmp.Or(c.Executor.Model, "@"+c.Executor.Kind))
		case "agent":
			switch f := c.Executor.Folder.(type) {
			case string:
				add("files", "", f)
			case bool:
				if f {
					add("files", "", "*")
				}
			}
		}
	}
	for _, u := range uses {
		add("money", "", u)
	}
	for _, c := range m.Commands {
		if c.Class == "external" || c.Class == "reversible" {
			add("send", "", c.Name)
		}
	}
	for _, t := range m.Tools.HTTP {
		var name, method string
		_ = json.Unmarshal(t["name"], &name)
		_ = json.Unmarshal(t["method"], &method)
		right, subject := tool16(t, name, method)
		add(right, cmpWho(right), subject)
	}
	for server, s := range m.Tools.MCP.Servers {
		for tool, class := range s.Classes {
			if class == "external" || class == "reversible" {
				add("send", "", server+"."+tool)
			}
		}
	}
	for _, n := range m.AllowedExternal {
		if strings.HasPrefix(n, deck) {
			add("send", "", n)
		}
	}
	for _, h := range m.Domains.Act {
		add("send", "", strings.TrimPrefix(strings.ToLower(strings.TrimSpace(h)), "*."))
	}
	return out, true
}

func cmpWho(right string) string {
	if right == "network" {
		return "programs"
	}
	return ""
}

// tool16 is the right an HTTP tool of format 16 needs in format 17 and its subject: network on its host for GET or
// HEAD without a secret, data on the tool with one, send for another method.
func tool16(t map[string]json.RawMessage, name, method string) (right, subject string) {
	ref := []byte(schemas.SecretPrefix)
	keyed := bytes.Contains(t["url"], ref) || bytes.Contains(t["headers"], ref) || bytes.Contains(t["body"], ref) || len(t["auth"]) > 0
	if method != "GET" && method != "HEAD" {
		return "send", name
	}
	if keyed {
		return "data", name
	}
	var u string
	_ = json.Unmarshal(t["url"], &u)
	host := u
	if _, rest, ok := strings.Cut(u, "://"); ok {
		host = rest
	}
	host, _, _ = strings.Cut(host, "/")
	host, _, _ = strings.Cut(host, "?")
	if h, _, ok := strings.Cut(host, "@"); ok {
		host = h
	}
	if i := strings.LastIndex(host, ":"); i > 0 && !strings.Contains(host, "]") {
		host = host[:i]
	}
	return "network", strings.ToLower(host)
}

// manifest17 is a manifest of format 16 in format 17: its rights declared from the fields that go, without them; any
// other text as it is.
func manifest17(text string) string {
	decls, ok := rights16(text)
	top, mok := members([]byte(text))
	if !ok || !mok {
		return text
	}
	var rights []json.RawMessage
	for _, d := range groupRights(decls) {
		rights = append(rights, d)
	}
	var out []member
	placed := false
	for _, m := range top {
		switch m.key {
		case "version":
			m.val = json.RawMessage("17")
		case "allowed_external", "domains", "reads", "models", "gpu":
			if !placed && len(rights) > 0 {
				out = append(out, member{"rights", array(rights)})
			}
			placed = true
			continue
		case "commands":
			m.val = without(m.val, "class")
		case "tools":
			m.val = tools17(m.val)
		}
		out = append(out, m)
	}
	if !placed && len(rights) > 0 {
		out = append(out, member{"rights", array(rights)})
	}
	var buf bytes.Buffer
	if json.Indent(&buf, object(out), "", "  ") != nil {
		return text
	}
	return buf.String()
}

// groupRights are declarations as format 17 writes them: one entry for a right and whom, its subjects in order, why
// the words of Carried.
func groupRights(ds []decl17) []json.RawMessage {
	type key struct{ right, who string }
	var order []key
	what := map[key][]string{}
	for _, d := range ds {
		if d.subject == "" {
			continue
		}
		k := key{d.right, d.who}
		if _, ok := what[k]; !ok {
			order = append(order, k)
		}
		what[k] = append(what[k], d.subject)
	}
	var out []json.RawMessage
	for _, k := range order {
		ms := []member{{"right", quote(k.right)}, {"what", mustJSON(what[k])}, {"why", quote(Carried)}}
		if k.who == "agent" {
			ms = append(ms, member{"who", quote("agent")})
		}
		out = append(out, object(ms))
	}
	return out
}

func quote(s string) json.RawMessage { return mustJSON(s) }

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// without is a list of objects without the member key in each.
func without(list json.RawMessage, key string) json.RawMessage {
	var items []json.RawMessage
	if json.Unmarshal(list, &items) != nil {
		return list
	}
	for i, it := range items {
		if ms, ok := members(it); ok {
			items[i] = object(slices.DeleteFunc(ms, func(m member) bool { return m.key == key }))
		}
	}
	return array(items)
}

// tools17 are the tools of format 16 without classes: an MCP tool of class internal reads, network in format 17.
func tools17(raw json.RawMessage) json.RawMessage {
	ms, ok := members(raw)
	if !ok {
		return raw
	}
	for i, m := range ms {
		switch m.key {
		case "http":
			ms[i].val = without(m.val, "class")
		case "mcp":
			mcp, ok := members(m.val)
			if !ok {
				continue
			}
			for j, sm := range mcp {
				if sm.key != "servers" {
					continue
				}
				servers, ok := members(sm.val)
				if !ok {
					continue
				}
				for k, s := range servers {
					fields, ok := members(s.val)
					if !ok {
						continue
					}
					for l, f := range fields {
						if f.key != "classes" {
							continue
						}
						var classes map[string]string
						_ = json.Unmarshal(f.val, &classes)
						right := map[string]string{}
						for tool, c := range classes {
							if c == "internal" {
								right[tool] = "network"
							}
						}
						if len(right) == 0 {
							fields = slices.Delete(fields, l, l+1)
						} else {
							fields[l] = member{"right", mustJSON(right)}
						}
						break
					}
					servers[k].val = object(fields)
				}
				mcp[j].val = object(servers)
			}
			ms[i].val = object(mcp)
		}
	}
	return object(ms)
}

// manifestRevisions are the projects of the stored revisions of manifests, by revision.
func manifestRevisions(ctx context.Context, tx *sql.Tx) (map[int64]int64, error) {
	byDoc := map[int64]int64{}
	rows, err := tx.QueryContext(ctx, `SELECT r.id, d.project_id FROM document_revision r JOIN "document" d ON d.id = r.document_id
		WHERE d.kind = 'manifest' AND d.project_id IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, p int64
		if err := rows.Scan(&id, &p); err != nil {
			_ = rows.Close()
			return nil, err
		}
		byDoc[id] = p
	}
	return byDoc, rows.Close()
}

// raiseAsks raises the manifest an ask keeps in the input of its call.
func raiseAsks(ctx context.Context, tx *sql.Tx, raise func(string) string) error {
	return renameColumn(ctx, tx, "ask", "payload", func(_ int64, v string) string {
		var p struct {
			Call struct {
				Input struct {
					Manifest string `json:"manifest"`
				} `json:"input"`
			} `json:"call"`
		}
		if json.Unmarshal([]byte(v), &p) != nil || p.Call.Input.Manifest == "" {
			return v
		}
		raised := raise(p.Call.Input.Manifest)
		if raised == p.Call.Input.Manifest {
			return v
		}
		was, _ := json.Marshal(p.Call.Input.Manifest)
		now, _ := json.Marshal(raised)
		return strings.Replace(v, string(was), string(now), 1)
	})
}

// Manifest raises a manifest of format 16, 17 or 18 an import brings from outside to the current one, its side's
// filters on top and its calls by the names of deck's commands now; any other text as it is. It grants nothing.
func Manifest(text string) string {
	return commandsRenamed(filtersOnTop(carried(manifest19(manifest18(manifest17(text))))))
}
