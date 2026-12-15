package frame

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"deck2/internal/docs"
	"deck2/internal/events"
	"deck2/internal/gateway"
	"deck2/internal/manifest"
	"deck2/internal/money"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/words"
)

type todayGetIn struct {
	Lang string `opt:"" desc:"Language of the lines, such as ru; English without one"`
}

// todayLine is a line of the card of Today, the most pressing first: no model to work or the first setup, what waits,
// what failed, what runs, what the day did and cost and what runs next; a calm day says so first.
type todayLineView struct {
	ID    string `json:"id"`
	Kind  string `json:"kind" enum:"access|setup|module|asks|failures|running|opens|calm|day|asked|spent|next"`
	Title string `json:"title"`
	Text  string `json:"text,omitempty"`
	Icon  string `json:"icon"`
	Tone  string `json:"tone,omitempty"`
	Since string `json:"since,omitempty"`
	// Actions open the page of the line: a press on the line presses its open.
	Actions []*manifest.Press `json:"actions,omitempty"`
}

// accessAdd is a kind of account models_list says the owner may add now; Back one the owner removed.
type accessAdd struct {
	By   string `json:"by"`
	Back bool   `json:"back"`
}

// accessLine is the line that no model can work as an agent yet: a subscription to connect while deck finds a CLI,
// and a key to add, each opening Add an account. spec: SCR-036, DMST-027
func accessLine(tr func(string, ...any) string, adds []accessAdd) (string, string, []*manifest.Press) {
	add := map[string]any{"tab": "Models", "dialog": "account"}
	var acts []*manifest.Press
	if slices.ContainsFunc(adds, func(a accessAdd) bool { return a.By == "cli" && !a.Back }) {
		acts = append(acts, &manifest.Press{Label: tr("Connect a subscription"), Icon: "login", Screen: "settings", Params: add})
	}
	acts = append(acts, &manifest.Press{Label: tr("Add an API key"), Icon: "key", Screen: "settings", Params: add})
	return tr("No model can work as an agent yet"), tr("Sign in to an agent's CLI or add a key of a model API"), acts
}

// Access is the line of Today that no model can work as an agent yet in the language of ctx; ok false while one can.
func (s *Service) Access(ctx context.Context, act registry.Actor) (title, text string, acts []*manifest.Press, ok bool, err error) {
	lines, err := s.start(ctx, act)
	if err != nil || len(lines) == 0 || lines[0].Kind != "access" {
		return "", "", nil, false, err
	}
	return lines[0].Title, lines[0].Text, lines[0].Actions, true, nil
}

// today are the lines of the card of Today, read by the reads of deck as the caller.
func (s *Service) today(ctx context.Context, act registry.Actor, in todayGetIn) ([]todayLineView, error) {
	ws := words.In(registry.Lang(ctx))
	tr := func(str string, a ...any) string { return fmt.Sprintf(manifest.TrText(ws, str), a...) }
	out, err := s.start(ctx, act)
	if err != nil {
		return nil, err
	}
	a, err := s.attention(ctx, act)
	if err != nil {
		return nil, err
	}
	if n := len(a.asks); n > 0 {
		title := tr("One decision waits")
		if n > 1 {
			title = tr("Decisions wait: %d", n)
		}
		out = append(out, todayLineView{ID: "asks", Kind: "asks", Title: title, Text: cmp.Or(a.asks[0].Allow, a.asks[0].What), Icon: "hand-finger", Tone: "warn"})
	}
	if n := len(a.fails); n > 0 {
		title := tr("One failure")
		if n > 1 {
			title = tr("Failures: %d", n)
		}
		text := a.fails[0].Text
		if r := a.fails[0].Repeats; r > 1 {
			text += fmt.Sprintf(" · ×%d", r)
		}
		out = append(out, todayLineView{ID: "failures", Kind: "failures", Title: title, Text: text, Icon: "alert-circle", Tone: "error", Since: a.fails[0].CreatedAt})
	}
	for i, p := range a.runs {
		if i == 2 {
			break
		}
		out = append(out, todayLineView{ID: fmt.Sprint("running-", p.ID), Kind: "running", Title: cmp.Or(p.Topic, p.Title, p.Command), Text: p.Word,
			Icon: "activity", Since: p.Since})
	}
	if title, text := holding(a.runs, tr); title != "" {
		out = append(out, todayLineView{ID: "opens", Kind: "opens", Title: title, Text: text, Icon: "world"})
	}
	if len(out) == 0 {
		out = append(out, todayLineView{ID: "calm", Kind: "calm", Title: tr("All is well: nothing to decide, no failures."), Icon: "check", Tone: "ok"})
	}
	// The day is the owner's, in their zone, as the schedule and the spend count it.
	loc := settings.Zone(ctx, s.St.Q, act.Workspace)
	y, m, d := s.St.Now().In(loc).Date()
	done, err := s.St.Q.CountDoneSince(ctx, db.CountDoneSinceParams{Since: store.Time(time.Date(y, m, d, 0, 0, 0, 0, loc)), WorkspaceID: act.Workspace})
	if err != nil {
		return nil, err
	}
	out = append(out, todayLineView{ID: "day", Kind: "day", Title: tr("Done today: %d", done), Icon: "checks"})
	asked, err := s.St.Q.ListRecentRequests(ctx, db.ListRecentRequestsParams{WorkspaceID: act.Workspace, Since: store.Time(time.Date(y, m, d, 0, 0, 0, 0, loc))})
	if err != nil {
		return nil, err
	}
	if len(asked) > 0 {
		out = append(out, todayLineView{ID: "asked", Kind: "asked", Title: tr("Requests today: %d", len(asked)), Icon: "hand-finger"})
	}
	var spent []struct {
		CostUSD float64 `json:"cost_usd"`
	}
	if err := s.read(ctx, act, "spend_days_list", map[string]any{"days": 1}, &spent); err == nil {
		var sum float64
		for _, d := range spent {
			sum += d.CostUSD
		}
		out = append(out, todayLineView{ID: "spent", Kind: "spent", Title: tr("Spent today: %s", money.Dollars(sum)), Icon: "coin"})
	}
	var ts []struct {
		Title        string
		ProjectTitle string `json:"project_title"`
		NextAt       string `json:"next_at"`
		Paused       bool
	}
	if err := s.read(ctx, act, "triggers_list", map[string]any{}, &ts); err != nil {
		return nil, err
	}
	next := -1
	for i, t := range ts {
		if !t.Paused && t.NextAt != "" && (next < 0 || t.NextAt < ts[next].NextAt) {
			next = i
		}
	}
	if next >= 0 {
		out = append(out, todayLineView{ID: "next", Kind: "next", Title: tr("Next: %s", ts[next].Title), Text: ts[next].ProjectTitle, Icon: "clock",
			Since: ts[next].NextAt})
	}
	for i := range out {
		if out[i].Actions == nil {
			out[i].Actions = opensOf(out[i])
		}
	}
	return out, nil
}

// start is the step of the setup Today and the island start with while deck cannot work yet, one at a time: a model
// that works as an agent, a talk with Deki, a first module; none once a module is set up. spec: SCR-036, MST-032
func (s *Service) start(ctx context.Context, act registry.Actor) ([]todayLineView, error) {
	ws := words.In(registry.Lang(ctx))
	tr := func(str string, a ...any) string { return fmt.Sprintf(manifest.TrText(ws, str), a...) }
	works, err := s.AgentWorks(ctx, act)
	if err != nil {
		return nil, err
	}
	if !works {
		var models struct{ Adds []accessAdd }
		if err := s.read(ctx, act, "models_list", map[string]any{}, &models); err != nil {
			return nil, err
		}
		title, text, acts := accessLine(tr, models.Adds)
		return []todayLineView{{ID: "access", Kind: "access", Title: title, Text: text, Icon: "key", Tone: "warn", Actions: acts}}, nil
	}
	if set, err := s.moduleSetUp(ctx, act); err != nil || set {
		return []todayLineView{}, err
	}
	named := settings.Named(ctx, s.St.Q, act.Workspace)
	talked, err := s.St.Q.MasterAnswered(ctx, act.Workspace)
	if err != nil {
		return nil, err
	}
	if talked == 0 {
		return []todayLineView{{ID: "setup", Kind: "setup", Title: named(ws, tr("Set deck up with Deki")),
			Text: named(ws, tr("Deki finds the agents of this machine, picks a model for itself and builds the first module with you")), Icon: "sparkles",
			Actions: []*manifest.Press{{Label: tr("Start the setup"), Icon: "sparkles", Command: registry.Deck("chat_send"), Chat: true,
				Params: map[string]any{"text": tr("First setup of deck") + "\n\n" + tr("Walk me through the first setup of deck by your skill first-setup.")}}}}}, nil
	}
	return []todayLineView{{ID: "module", Kind: "module", Title: tr("Set up a first module"),
		Text: tr("Add one of the modules deck offers as a draft, see what it can do and enable it"), Icon: "box",
		Actions: []*manifest.Press{{Label: tr("Pick a module"), Icon: "box", Screen: "cockpit"}}}}, nil
}

type todayStartListIn struct {
	Lang string `opt:"" desc:"Language of the line, such as ru; English without one"`
}

func (s *Service) todayStart(ctx context.Context, act registry.Actor, _ todayStartListIn) ([]todayLineView, error) {
	return s.start(ctx, act)
}

// moduleSetUp says the owner has set up a module of their own: one not built in and no longer a draft.
func (s *Service) moduleSetUp(ctx context.Context, act registry.Actor) (bool, error) {
	ps, err := s.St.Q.ListWorkspaceProjects(ctx, act.Workspace)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(ps, func(p db.Project) bool { return p.Builtin == 0 && p.Status != "draft" }), nil
}

// read calls a read of deck as the caller and takes its result.
func (s *Service) read(ctx context.Context, act registry.Actor, name string, input map[string]any, out any) error {
	raw, _ := json.Marshal(input)
	got, err := s.Call(ctx, gateway.Call{Who: act, Command: registry.Deck(name), Input: raw, Inside: true})
	if err != nil {
		return err
	}
	b, err := json.Marshal(got)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

func (s *Service) todayCommands() []*registry.Command {
	return []*registry.Command{
		registry.Read("today_get", "Today in brief",
			"Lists the lines of the card of Today, the most pressing first: what waits for the owner, what failed, what runs, what the day cost and what runs next.",
			registry.OwnerSide, s.today).On(events.Asks, events.Feed, events.Processes, events.Health, events.Usage, events.Triggers, events.Projects, events.Secrets, events.Models, events.Assignments, events.Documents),
		registry.Read("today_start_list", "What deck needs first",
			"Lists the step of the setup Today starts with while deck cannot work yet: a model that works as an agent, a talk with Deki, a first module; empty once a module is set up.",
			registry.OwnerSide, s.todayStart).Brief("id", "kind", "title").Untooled().On(events.Health, events.Projects, events.Secrets, events.Models, events.Settings, events.Chat),
	}
}

// opensOf is the open of a line of Today: what waits on Today, a failure in Health, a run on its page, the day in
// the schedule, the spend in Spend.
func opensOf(l todayLineView) []*manifest.Press {
	open := func(screen string, params map[string]any, record int64) []*manifest.Press {
		return []*manifest.Press{manifest.Open(screen, record).With(params)}
	}
	switch l.Kind {
	case "asks":
		return open("cockpit", nil, 0)
	case "failures":
		return open("settings", map[string]any{"tab": "Health"}, 0)
	case "running":
		if id, err := strconv.ParseInt(strings.TrimPrefix(l.ID, "running-"), 10, 64); err == nil {
			return open("process", nil, id)
		}
	case "day", "next":
		return open("schedule", nil, 0)
	case "spent":
		return open("spend", nil, 0)
	case "opens":
		return open("cockpit", nil, 0)
	case "asked":
		return open("settings", map[string]any{"tab": "Rights"}, 0)
	}
	return nil
}

// openRun is an open process as Today reads it: its name and what its box holds open.
type openRun struct {
	ID                      int64
	Project, Title, Command string
	Topic, Since, Word      string
	TopicID                 int64 `json:"topic_id"`
	Opens                   *struct {
		Hosts []string
		Login string
	}
}

// holding says how many open runs hold the network and how many a login, and which, a line each; nothing when none.
func holding(runs []openRun, tr func(string, ...any) string) (title, text string) {
	var network, login []string
	for _, p := range runs {
		switch {
		case p.Opens == nil:
		case p.Opens.Login != "":
			login = append(login, cmp.Or(p.Title, p.Command)+" · "+p.Opens.Login)
		case len(p.Opens.Hosts) > 0:
			network = append(network, cmp.Or(p.Title, p.Command)+" · "+strings.Join(p.Opens.Hosts, ", "))
		}
	}
	if len(network)+len(login) == 0 {
		return "", ""
	}
	return tr("Now with the network: %d · with a login: %d", len(network), len(login)), strings.Join(append(network, login...), "\n")
}

// titles give a project's title in the owner's words by its id, Deki for deck's own, its name when unknown.
func (s *Service) titles(ctx context.Context, act registry.Actor) func(id int64, name string) string {
	titled := docs.Titled(ctx, s.St.Q, act.Workspace)
	return func(id int64, name string) string { return cmp.Or(titled(id, name), name) }
}
