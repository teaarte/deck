package gateway

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"deck2/internal/docs"
	"deck2/internal/fault"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
	"deck2/master"
)

// turn is the process of an agent's turn or the master's a call is made for, now or later as a button of its note, which
// deck marks by what it read; false for a program, a trigger, a token, the owner and the turn's own models.
func (g *Gateway) turn(ctx context.Context, act registry.Actor) (db.Process, bool, error) {
	if ctx.Value(modelsKey{}) != nil || act.ProcessID == 0 || act.Run != "" || act.Kind != registry.Agent && act.Kind != registry.Master {
		return db.Process{}, false, nil
	}
	p, err := g.st.Q.GetProcess(ctx, act.ProcessID)
	if err != nil {
		return db.Process{}, false, none(err)
	}
	return p, true, nil
}

// none is err of a read of the mark, nil for no row: any other error refuses the call that reads it.
func none(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

// modelsKey marks a call of a model through deck's proxy, which is no way out of the turn that thinks with it.
type modelsKey struct{}

// conduit is a way out the module of c holds always, which a call of c hands its input to: any of a script or a tool
// of the module, the network of its agents' shells of an agent, whose other ways out deck marks by that input.
func (g *Gateway) conduit(ctx context.Context, c *registry.Command) (registry.Need, bool, error) {
	if c.ProjectID == 0 {
		return registry.Need{}, false, nil
	}
	p, err := g.st.Q.GetProject(ctx, c.ProjectID)
	if err != nil {
		return registry.Need{}, false, err
	}
	m, granted, err := docs.Rights(ctx, g.st.Q, c.ProjectID)
	if err != nil {
		return registry.Need{}, false, err
	}
	cmd := m.Command(strings.TrimPrefix(c.Name, p.Name+"."))
	if cmd == nil || !slices.Contains([]string{"script", "agent", "tool"}, cmd.Executor.Type) {
		return registry.Need{}, false, nil
	}
	for _, d := range m.Rights {
		agents := d.Right == manifest.Network && d.Whom() == manifest.Agents
		if r, _ := manifest.RightOf(d.Right); !r.Exit || cmd.Executor.Type == "agent" && !agents || cmd.Executor.Type != "agent" && agents {
			continue
		}
		if held := m.Held(granted, d.Right, d.Who); len(held) > 0 {
			return registry.Need{Right: d.Right, Who: d.Whom(), Subject: held[0]}, true, nil
		}
	}
	return registry.Need{}, false, nil
}

// marked says the turn that makes a call now read untrusted text and holds something of value.
func (g *Gateway) marked(ctx context.Context, act registry.Actor) (bool, error) {
	p, live, err := g.turn(ctx, act)
	return live && Marked(p), err
}

// taints says a call of act marks the data it writes: of a process that read untrusted text, or of a token from
// outside deck.
func (g *Gateway) taints(ctx context.Context, act registry.Actor) (bool, error) {
	if act.Token != 0 {
		return act.Outside, nil
	}
	if act.ProcessID == 0 {
		return false, nil
	}
	p, err := g.st.Q.GetProcess(ctx, act.ProcessID)
	if err != nil {
		return false, none(err)
	}
	return p.ReadUntrusted != "", nil
}

// Marked says a turn read untrusted text and holds something of value, so decide lets its ways out go by the owner's
// once.
func Marked(p db.Process) bool { return p.ReadUntrusted != "" && p.HoldsValued == 1 }

// brought is what the call of c gives the process of act that marks it, in words and as data, empty for nothing: an
// answer from outside always, the data of a module, process or topic when theirs holds untrusted text.
func (g *Gateway) brought(ctx context.Context, act registry.Actor, c *registry.Command, project int64, input json.RawMessage) (string, untrusted.From, error) {
	if act.ProcessID == 0 || act.Kind == registry.Owner || c.Gate.Brings == "" || c.Gate.Brings == registry.FromDeck {
		return "", untrusted.From{}, nil
	}
	switch c.Gate.Brings {
	case registry.FromOutside:
		return c.Name + " " + untrusted.Cut(Canonical(input), 200), outside(c.Name, input), nil
	case registry.FromData:
		return g.dataFrom(ctx, act, c, project, input)
	}
	return "", untrusted.From{}, nil
}

// outside is the first source of an answer from outside of a call of command with input: a page by its host, a
// search, else a tool by its name.
func outside(command string, input json.RawMessage) untrusted.From {
	switch command {
	case registry.Deck("web_fetch"):
		var in struct {
			URL string `json:"url"`
		}
		_ = json.Unmarshal(input, &in)
		host := ""
		if u, err := url.Parse(in.URL); err == nil {
			host = u.Hostname()
		}
		return untrusted.Of(untrusted.WebFetch, host)
	case registry.Deck("web_search"):
		return untrusted.Of(untrusted.WebSearch, "")
	}
	return untrusted.Of(untrusted.Tool, command)
}

// fromOf is the From stored as s, nil for a mark written before deck kept it.
func fromOf(s string) *untrusted.From {
	if f := untrusted.FromOf(s); f.Source.Kind != "" {
		return &f
	}
	return nil
}

// taint is the mark a call of c puts on the data of the modules it writes, with them: by a process that read untrusted
// text or a token the owner does not vouch for; none for a call the owner's answer or its command's right let through.
func (g *Gateway) taint(ctx context.Context, act registry.Actor, c *registry.Command, project int64, input json.RawMessage, v Verdict, answered bool) (string, untrusted.From, []int64, error) {
	if c.Readable || act.Kind == registry.Owner || v.Name == "cleared" && (answered || v.Facts.Needs) {
		return "", untrusted.From{}, nil, nil
	}
	from, data := "", untrusted.From{}
	switch {
	case act.Token != 0:
		if !act.Outside {
			return "", data, nil, nil
		}
		t, err := g.st.Q.GetToken(ctx, act.Token)
		if err != nil {
			return "", data, nil, none(err)
		}
		from, data = fmt.Sprintf("automation token %s", t.Name), untrusted.Of(untrusted.Token, t.Name)
	case act.ProcessID != 0:
		p, err := g.st.Q.GetProcess(ctx, act.ProcessID)
		if err != nil || p.ReadUntrusted == "" {
			return "", data, nil, none(err)
		}
		from, data = fmt.Sprintf("process %d, which read %s", p.ID, p.ReadUntrusted), untrusted.FromOf(p.ReadFrom)
	default:
		return "", data, nil, nil
	}
	text := untrusted.Cut(fmt.Sprintf("the call %s of %s", c.Name, from), 300)
	if documented(c) {
		// The revision it writes carries the mark, not its module (docs.Marking).
		return text, data, nil, nil
	}
	targets, modules, err := g.written(ctx, act.Workspace, c, project, input)
	if err != nil {
		return "", data, nil, err
	}
	if modules && c.ProjectID == 0 && act.Confined() {
		// A confined caller's call of deck's own command naming a module it is not within is refused by the command.
		targets = slices.DeleteFunc(targets, func(id int64) bool { return !act.Within(id) })
	}
	return text, data, targets, nil
}

// documented says a call of c writes a revision of a document, which carries the mark of its writer itself.
// spec: GATE-018, DGATE-011
func documented(c *registry.Command) bool {
	return slices.Contains([]string{registry.Deck("document_save"), registry.Deck("document_revert"), registry.Deck("manifest_save")}, c.Name)
}

// revision is the mark the documents a call saves carry: that of its taint, and for an edit of parts of a document the
// mark its current revision has.
func revision(c *registry.Command, input json.RawMessage, taint string, from untrusted.From) docs.Mark {
	var in struct {
		Old []string `json:"old"`
	}
	edits := c.Name == registry.Deck("document_save") || c.Name == registry.Deck("manifest_save")
	parts := edits && json.Unmarshal(input, &in) == nil && len(in.Old) > 0
	if taint == "" {
		return docs.Mark{Keep: parts}
	}
	return docs.Mark{Text: taint, From: from.String(), Keep: parts}
}

// written are the modules whose data a call of c writes, and whether they are modules rather than the workspace: those
// its input names or of the processes it names, else its module, else the workspace, whose mark project master holds.
func (g *Gateway) written(ctx context.Context, workspace int64, c *registry.Command, project int64, input json.RawMessage) ([]int64, bool, error) {
	n, err := g.named(ctx, workspace, c, input)
	if err == nil {
		err = g.ofProcesses(ctx, &n)
	}
	if err != nil {
		return nil, false, err
	}
	if len(n.projects) > 0 {
		return n.projects, true, nil
	}
	if project != 0 {
		return []int64{project}, true, nil
	}
	m, err := g.st.Q.GetProjectByName(ctx, db.GetProjectByNameParams{WorkspaceID: workspace, Name: master.Name})
	if err != nil || m.Builtin == 0 {
		return nil, false, none(err)
	}
	return []int64{m.ID}, false, nil
}

// ofProcesses adds the projects of the processes n names to its projects; a process not there adds none.
func (g *Gateway) ofProcesses(ctx context.Context, n *names) error {
	for _, id := range n.processes {
		p, err := g.st.Q.GetProcess(ctx, id)
		if err != nil {
			if err = none(err); err != nil {
				return err
			}
			continue
		}
		n.projects = append(n.projects, p.ProjectID)
	}
	return nil
}

// dataFrom is where the untrusted text of the data a call reads came from, in words and as data, empty for none: of
// what its input names, else of its module, else, read across modules, of any module of the workspace.
func (g *Gateway) dataFrom(ctx context.Context, act registry.Actor, c *registry.Command, project int64, input json.RawMessage) (string, untrusted.From, error) {
	if c.Name == registry.Deck("document_get") {
		return g.documentFrom(ctx, act, input)
	}
	n, err := g.named(ctx, act.Workspace, c, input)
	if err != nil {
		return "", untrusted.From{}, err
	}
	if c.Name == registry.Deck("memory_search") && len(n.projects) == 0 && act.Kind == registry.Agent && project != 0 {
		// An agent's search finds its module's documents, the workspace's and the skills of others. spec: GATE-018
		d, err := g.st.Q.MarkedFindable(ctx, db.MarkedFindableParams{WorkspaceID: act.Workspace, Own: project})
		if err == nil {
			module := cmp.Or(d.Project, master.Name)
			return fmt.Sprintf("the document %s of %s, written by %s", d.Name, module, d.Untrusted), untrusted.FromOf(d.ReadFrom).Through(untrusted.Data, module), nil
		}
		if err = none(err); err != nil {
			return "", untrusted.From{}, err
		}
	}
	for _, id := range n.processes {
		p, err := g.st.Q.GetProcess(ctx, id)
		if err != nil {
			if err = none(err); err != nil {
				return "", untrusted.From{}, err
			}
			continue
		}
		if p.ReadUntrusted != "" {
			return fmt.Sprintf("process %d, which read %s", p.ID, p.ReadUntrusted), untrusted.FromOf(p.ReadFrom), nil
		}
	}
	if n.topic != 0 {
		t, err := g.st.Q.TopicRead(ctx, n.topic)
		if err == nil {
			return fmt.Sprintf("topic %d: process %d, which read %s", n.topic, t.ID, t.ReadUntrusted), untrusted.FromOf(t.ReadFrom), nil
		}
		if err = none(err); err != nil {
			return "", untrusted.From{}, err
		}
	}
	if len(n.projects) == 0 && project != 0 && (c.ProjectID != 0 || act.Kind == registry.Agent) {
		n.projects = []int64{project}
	}
	for _, id := range n.projects {
		p, err := g.st.Q.GetProject(ctx, id)
		if err != nil {
			if err = none(err); err != nil {
				return "", untrusted.From{}, err
			}
			continue
		}
		if p.Untrusted != "" {
			return fmt.Sprintf("the data of %s, written by %s", p.Name, p.Untrusted), untrusted.FromOf(p.ReadFrom).Through(untrusted.Data, p.Name), nil
		}
		d, err := g.st.Q.MarkedDocumentOf(ctx, db.MarkedDocumentOfParams{WorkspaceID: p.WorkspaceID, ProjectID: store.ID(p.ID), WorkspaceToo: p.Builtin})
		if err == nil {
			return fmt.Sprintf("the document %s of %s, written by %s", d.Name, p.Name, d.Untrusted), untrusted.FromOf(d.ReadFrom).Through(untrusted.Data, p.Name), nil
		}
		if err = none(err); err != nil {
			return "", untrusted.From{}, err
		}
	}
	if len(n.projects) > 0 || len(n.processes) > 0 || n.topic != 0 {
		return "", untrusted.From{}, nil
	}
	p, err := g.st.Q.FirstUntrustedProject(ctx, act.Workspace)
	if err == nil {
		return fmt.Sprintf("the data of %s, written by %s", p.Name, p.Untrusted), untrusted.FromOf(p.ReadFrom).Through(untrusted.Data, p.Name), nil
	}
	if err = none(err); err != nil {
		return "", untrusted.From{}, err
	}
	d, err := g.st.Q.FirstMarkedDocument(ctx, act.Workspace)
	if err != nil {
		return "", untrusted.From{}, none(err)
	}
	module := cmp.Or(d.Project, master.Name)
	return fmt.Sprintf("the document %s of %s, written by %s", d.Name, module, d.Untrusted), untrusted.FromOf(d.ReadFrom).Through(untrusted.Data, module), nil
}

// documentFrom is where the untrusted text of the revision a document_get gives came from, by its mark; a name is
// looked up in its module, the caller's, the workspace's and the master's, any of them marked counts. spec: GATE-018
func (g *Gateway) documentFrom(ctx context.Context, act registry.Actor, input json.RawMessage) (string, untrusted.From, error) {
	var in struct {
		Document int64  `json:"document"`
		Project  string `json:"project"`
		Name     string `json:"name"`
		Revision int64  `json:"revision"`
		Record   int64  `json:"record"`
	}
	if json.Unmarshal(input, &in) != nil {
		return "", untrusted.From{}, nil
	}
	var found []db.Document
	if in.Document != 0 {
		d, err := g.st.Q.GetDocument(ctx, in.Document)
		if err != nil && none(err) != nil {
			return "", untrusted.From{}, err
		}
		if err == nil {
			found = append(found, d)
		}
	} else if in.Name != "" {
		scopes := []sql.NullInt64{{}}
		if act.ProjectID != 0 {
			scopes = append(scopes, store.ID(act.ProjectID))
		}
		for _, name := range []string{in.Project, master.Name} {
			if name == "" {
				continue
			}
			p, err := g.st.Q.GetProjectByName(ctx, db.GetProjectByNameParams{WorkspaceID: act.Workspace, Name: name})
			if err != nil && none(err) != nil {
				return "", untrusted.From{}, err
			}
			if err == nil && (name == in.Project || p.Builtin == 1) {
				scopes = append(scopes, store.ID(p.ID))
			}
		}
		for _, sc := range scopes {
			f := db.FindDocumentParams{WorkspaceID: act.Workspace, ProjectID: sc, Name: in.Name}
			if in.Record != 0 {
				f.RecordID = store.ID(in.Record)
			}
			d, err := g.st.Q.FindDocument(ctx, f)
			if err != nil && none(err) != nil {
				return "", untrusted.From{}, err
			}
			if err == nil {
				found = append(found, d)
			}
		}
	}
	for _, d := range found {
		r, err := g.st.Q.GetRevision(ctx, db.GetRevisionParams{DocumentID: d.ID, N: cmp.Or(in.Revision, d.Current)})
		if err != nil && none(err) != nil {
			return "", untrusted.From{}, err
		}
		if err != nil || r.Untrusted == "" {
			continue
		}
		project := master.Name
		if d.ProjectID.Valid {
			project = g.projectName(ctx, d.ProjectID.Int64)
		}
		return fmt.Sprintf("the document %s of %s, written by %s", d.Name, project, r.Untrusted), untrusted.FromOf(r.ReadFrom).Through(untrusted.Data, project), nil
	}
	return "", untrusted.From{}, nil
}

// names are the modules, processes and topic the input of a call names by the formats of its schema.
type names struct {
	projects, processes []int64
	topic               int64
}

// named are what the input of a call of c names: a project by name, a process, a record or a document by id, a topic;
// a module's command names its module, as the module writes the schema of its input; a row not there names none.
func (g *Gateway) named(ctx context.Context, workspace int64, c *registry.Command, input json.RawMessage) (names, error) {
	if c.ProjectID != 0 {
		return names{projects: []int64{c.ProjectID}}, nil
	}
	var schema struct {
		Properties map[string]struct {
			Format string `json:"format"`
		} `json:"properties"`
	}
	var in map[string]json.RawMessage
	var out names
	if json.Unmarshal(c.Input, &schema) != nil || json.Unmarshal(input, &in) != nil {
		return out, nil
	}
	for _, field := range slices.Sorted(maps.Keys(in)) {
		raw := in[field]
		format := schema.Properties[field].Format
		if field == "topic" {
			format = "topic"
		}
		var name string
		_ = json.Unmarshal(raw, &name)
		id, _ := strconv.ParseInt(name, 10, 64)
		if id == 0 {
			_ = json.Unmarshal(raw, &id)
		}
		var err error
		switch format {
		case "project":
			var p db.Project
			if p, err = g.st.Q.GetProjectByName(ctx, db.GetProjectByNameParams{WorkspaceID: workspace, Name: name}); err == nil {
				out.projects = append(out.projects, p.ID)
			}
		case "process":
			if id != 0 {
				out.processes = append(out.processes, id)
			}
		case "record":
			var r db.Record
			if r, err = g.st.Q.GetRecord(ctx, id); err == nil {
				out.projects = append(out.projects, r.ProjectID)
			}
		case "document":
			var d db.Document
			if d, err = g.st.Q.GetDocument(ctx, id); err == nil && d.ProjectID.Valid {
				out.projects = append(out.projects, d.ProjectID.Int64)
			}
		case "topic":
			out.topic = id
		}
		if err = none(err); err != nil {
			return out, err
		}
	}
	return out, nil
}

// Target is the module a call of command with input changes: that of a module's command, else the first project
// deck's command names in its input by field; empty for none, as a tool of the agent's provider.
func (g *Gateway) Target(ctx context.Context, workspace int64, command string, input json.RawMessage) (string, error) {
	c, err := g.reg.Lookup(ctx, workspace, command)
	if fault.Refusal(err) != nil {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	n, err := g.named(ctx, workspace, c, input)
	if err == nil {
		err = g.ofProcesses(ctx, &n)
	}
	if err != nil {
		return "", err
	}
	for _, id := range n.projects {
		p, err := g.st.Q.GetProject(ctx, id)
		if err == nil {
			return p.Name, nil
		}
		if err = none(err); err != nil {
			return "", err
		}
	}
	return "", nil
}

// numbers says a call of c gives nothing beyond numbers, booleans and enumerations: a read of deck's, or a write of
// records of a collection whose schema holds no free text (manifest.FreeText). spec: GATE-018, DGATE-011
func (g *Gateway) numbers(ctx context.Context, act registry.Actor, c *registry.Command, input json.RawMessage) bool {
	if c.ProjectID == 0 && c.Readable {
		return true
	}
	var in struct {
		Project    string `json:"project"`
		Collection string `json:"collection"`
		Record     int64  `json:"record"`
	}
	if json.Unmarshal(input, &in) != nil {
		return false
	}
	var project int64
	switch c.Name {
	case registry.Deck("record_upsert"):
		project = act.ProjectID
		if in.Project != "" {
			p, err := g.st.Q.GetProjectByName(ctx, db.GetProjectByNameParams{WorkspaceID: act.Workspace, Name: in.Project})
			if err != nil {
				return false
			}
			project = p.ID
		}
	case registry.Deck("record_update"):
		r, err := g.st.Q.GetRecord(ctx, in.Record)
		if err != nil {
			return false
		}
		project, in.Collection = r.ProjectID, r.Collection
	default:
		return false
	}
	if project == 0 {
		return false
	}
	m, _, err := docs.Rights(ctx, g.st.Q, project)
	if err != nil || m == nil {
		return false
	}
	col := m.Collection(in.Collection)
	return col != nil && !manifest.FreeText(col.Schema)
}
