package rights

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/store/db"
)

// RightRow is a right of a module on its subjects: what it lets the module do in deck's words of the catalog, why in
// the module's own, and the owner's answer, empty while the module asks when it first needs it.
type RightRow struct {
	Project string `json:"project"`
	// Module is the title of the module and Title that of the right, in the owner's words: the headings of the two
	// views of the screen of rights.
	Module  string             `json:"module"`
	Title   string             `json:"title"`
	Right   manifest.RightName `json:"right"`
	Who     string             `json:"who,omitempty"`
	Subject string             `json:"subject"`
	Says    string             `json:"says"`
	Why     string             `json:"why"`
	Answer  string             `json:"answer" enum:"always|no|"`
	// At is when the owner answered; Used when the module last used the right on this subject, by the journal.
	At   string `json:"at,omitempty"`
	Used string `json:"used,omitempty"`
	// Declared is false for an answer to a right no manifest names: a command of deck or a site the browser acts on.
	Declared bool `json:"declared"`
	// Exit says the right is a way out of a turn: the network, money, sending in the owner's name, other modules.
	Exit bool `json:"exit"`
	// Key says the owner's always to it takes a fresh passkey, so enabling the module does not give it in advance.
	Key bool `json:"key"`
	// State is the answer in the owner's words with its day, given or refused, and that a right given was never used; Icon
	// the icon of the right.
	State string `json:"state"`
	Icon  string `json:"icon"`
	// Builtin marks a right of deck's own master, which deck grants and the owner does not answer.
	Builtin bool `json:"builtin,omitempty"`
	// Actions are the presses of the row: the owner's answers to it, or the trust of a module's data. spec: GATE-019
	Actions []*manifest.Press `json:"actions"`
	// Subjects are those of the like rights a read folds into the row, its own first; Details names them a line each.
	Subjects []string `json:"subjects,omitempty"`
	Details  string   `json:"details,omitempty"`
	// UnusedDays are the whole days since the row was last used, or answered when it was not; 0 for neither.
	UnusedDays int `json:"unused_days"`
	// Marked says an answer of always to the network also holds on a turn that read text from outside.
	Marked bool `json:"marked,omitempty"`
	// local marks an answer of always to a name deck found led into the local network; shown is the subject as the
	// owner reads it; posts says a read of the module sends a body on it; free marks deck's always on free models.
	local bool
	free  bool
	shown string
	posts bool
	// id and icon are those of the row's module.
	id   int64
	icon string
}

// RightRows are the rights m declares, a row a subject, with the owner's answers rows gives; then the answers to rights no
// manifest names.
func RightRows(p db.Project, m *manifest.Manifest, rows []db.RightGrant, tr func(string) string, usedAt Used) []RightRow {
	if usedAt == nil {
		usedAt = func(int64, string, string) string { return "" }
	}
	answer := func(right, who, subject string) (db.RightGrant, bool) {
		i := slices.IndexFunc(rows, func(r db.RightGrant) bool { return r.Name == right && r.Who == who && r.Subject == subject })
		if i < 0 {
			return db.RightGrant{}, false
		}
		return rows[i], true
	}
	var out []RightRow
	seen := map[[3]string]bool{}
	for _, d := range m.Rights {
		r, _ := manifest.RightOf(d.Right)
		for _, subject := range d.What {
			key := [3]string{d.Right, d.Whom(), subject}
			if seen[key] {
				continue
			}
			seen[key] = true
			n := registry.Need{Right: d.Right, Who: d.Whom(), Subject: subject}
			v := RightRow{Project: p.Name, Module: cmp.Or(m.Title, p.Name), Title: RightGroup(tr, d.Right), Right: manifest.RightName(d.Right), Who: d.Whom(), Subject: subject, Why: d.Why, Declared: true, Exit: r.Exit || d.Whom() == manifest.Agents || m.Posts(n),
				Says: m.SaysOn(tr, d.Right, d.Who, subject), Key: m.Keyed(n), posts: m.Posts(n)}
			if g, ok := answer(d.Right, d.Whom(), subject); ok {
				v.Answer, v.At, v.local = g.Answer, g.CreatedAt, g.Addrs != "" && g.Answer == manifest.Always
				v.Marked = g.Marked != 0 && g.Answer == manifest.Always
				v.free = g.Answer == manifest.Always && g.Print == manifest.Free
			}
			if v.local {
				v.Says = manifest.Says(tr, d.Right, d.Who, []string{subject}, subject)
			}
			v.Used = usedAt(p.ID, d.Right, subject)
			out = append(out, v)
		}
	}
	for _, g := range rows {
		if seen[[3]string{g.Name, g.Who, g.Subject}] {
			continue
		}
		r, _ := manifest.RightOf(g.Name)
		n := registry.Need{Right: g.Name, Who: g.Who, Subject: g.Subject}
		out = append(out, RightRow{Project: p.Name, Module: cmp.Or(m.Title, p.Name), Title: RightGroup(tr, g.Name), Right: manifest.RightName(g.Name), Who: g.Who, Subject: g.Subject, Answer: g.Answer, At: g.CreatedAt, Exit: r.Exit || m.Posts(n),
			Says: m.SaysOn(tr, g.Name, g.Who, g.Subject), Key: m.Keyed(n), Used: usedAt(p.ID, g.Name, g.Subject), Marked: g.Marked != 0 && g.Answer == manifest.Always, posts: m.Posts(n)})
	}
	for i := range out {
		out[i].shown = out[i].Subject
		out[i].state(p, tr)
		out[i].Icon = icons[string(out[i].Right)]
	}
	return out
}

// state puts in v its answer in the owner's words with its day, given or refused, and that a right given was never used.
func (v *RightRow) state(p db.Project, tr func(string) string) {
	state := map[string]string{manifest.Always: "always", manifest.No: "you said no"}[v.Answer]
	switch {
	case p.Builtin == 1:
		state = "deck's own"
	case v.free:
		// spec: MDL-041
		state = "free models only"
	case state != "":
	case v.Key:
		state = "asks you; always with your passkey"
	default:
		state = "asks you the first time"
	}
	v.State, v.Builtin = tr(state), p.Builtin == 1
	if v.At != "" && p.Builtin != 1 {
		day := v.At[:min(10, len(v.At))]
		if v.Answer == manifest.No {
			v.State = fmt.Sprintf(tr("refused %s"), day)
		} else {
			v.State += " · " + fmt.Sprintf(tr("given %s"), day)
		}
	}
	if v.Used == "" && (v.Answer == manifest.Always || p.Builtin == 1) {
		v.State += " · " + tr("never used")
	}
}

// Fold are the rows of one module of RightRows with its like rows, of one right, whom and answer, folded into the
// first of them: their subjects in Subjects, the whys apart, the last answer and use. spec: GATE-019
func Fold(p db.Project, rows []RightRow, tr func(string) string) []RightRow {
	out := make([]RightRow, 0, len(rows))
	at := map[[10]string]int{}
	for _, r := range rows {
		key := [10]string{string(r.Right), r.Who, r.Answer, fmt.Sprint(r.Declared), fmt.Sprint(r.Key), fmt.Sprint(r.Exit), fmt.Sprint(r.local), fmt.Sprint(r.Marked), "", fmt.Sprint(r.free)}
		if r.posts {
			key[8] = r.Subject
		}
		r.Subjects = []string{r.Subject}
		i, ok := at[key]
		if !ok {
			at[key] = len(out)
			out = append(out, r)
			continue
		}
		f := &out[i]
		f.Subjects = append(f.Subjects, r.Subject)
		f.shown += "\n" + r.shown
		if r.Why != "" && !slices.Contains(strings.Split(f.Why, "; "), r.Why) {
			f.Why = strings.TrimPrefix(f.Why+"; "+r.Why, "; ")
		}
		f.At, f.Used = max(f.At, r.At), max(f.Used, r.Used)
		f.state(p, tr)
	}
	for i := range out {
		f := &out[i]
		names := strings.Split(f.shown, "\n")
		if len(names) > 1 || f.Right == manifest.Send {
			f.Details = strings.Join(f.Subjects, "\n")
		}
		if len(names) == 1 && f.shown == f.Subject {
			continue
		}
		said := names
		if len(names) > 3 {
			said = []string{fmt.Sprintf(tr("%s and %d more"), strings.Join(names[:3], ", "), len(names)-3)}
		}
		var local []string
		if f.local {
			local = said
		}
		f.Says = manifest.Says(tr, string(f.Right), f.Who, said, local...)
	}
	return out
}

// presses are the owner's answers a row takes, deck's one home of them: revoke what is given, give or refuse what
// asks, ask again what was refused; the master's network says whether it reads pages after text from outside.
func (v *RightRow) presses(tr func(string) string) {
	set := func(answer string) map[string]any {
		return map[string]any{"project": v.Project, "right": v.Right, "who": v.Who, "subject": v.Subject, "subjects": v.Subjects, "answer": answer}
	}
	press := func(label, icon, answer string) *manifest.Press {
		return &manifest.Press{Label: tr(label), Icon: icon, Command: registry.Deck("right_set"), Params: set(answer)}
	}
	v.Actions = []*manifest.Press{}
	network := v.Right == manifest.Network && v.Answer == manifest.Always
	switch {
	case v.Builtin && network && !v.Marked:
		read := press("Read by its right", "world", manifest.Always)
		read.Params["marked"], read.Confirm = "yes", true
		v.Actions = append(v.Actions, read)
	case v.Builtin && network:
		ask := press("Ask me for each page", "hand-stop", manifest.Always)
		ask.Params["marked"] = "no"
		v.Actions = append(v.Actions, ask)
	case v.Builtin:
	case v.Answer == manifest.Always:
		v.Actions = append(v.Actions, &manifest.Press{Verb: "revoke", Command: registry.Deck("right_set"), Params: set("revoke")})
	case v.Answer == manifest.No:
		v.Actions = append(v.Actions, press("Ask again", "arrow-back-up", "revoke"))
		if v.Declared {
			v.Actions = append(v.Actions, press("Allow always", "check", manifest.Always))
		}
	case v.Declared:
		v.Actions = append(v.Actions, press("Allow always", "check", manifest.Always), press("Say no", "ban", manifest.No))
	}
}

// icons are the icons of the rights of the catalog.
var icons = map[string]string{manifest.Network: "world", manifest.Login: "key", manifest.Data: "database", manifest.Files: "folder",
	manifest.Money: "coin", manifest.Send: "send", manifest.Modules: "apps"}

// Used is when a module last used a right on a subject, empty when it did not.
type Used func(project int64, right, subject string) string

// RightGroup is a right of the catalog as the heading of its lines, in the owner's words.
func RightGroup(tr func(string) string, right string) string {
	if r, ok := manifest.RightOf(right); ok {
		return tr(r.Title)
	}
	return right
}
