package asks

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"deck2/internal/ask"
	"deck2/internal/docs"
	"deck2/internal/gateway"
	"deck2/internal/health"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
	"deck2/internal/words"
)

// The bounds of what an ask says at once, in characters: its headline and the caller's why.
const (
	headMax = 160
	whyMax  = 200
)

// headings name an ask by its kind, above its headline.
var headings = map[string]string{ask.KindCall: "Your yes is needed", ask.KindQuestion: "Question", ask.KindSignIn: "Sign-in",
	ask.KindUnknown: "Unknown outcome", ask.KindEnable: "Module to enable"}

// waitsSays are why a call waits for the owner by the row of the table of decisions it takes; %s is where the turn
// read from outside.
var waitsSays = map[string]string{
	"ask":        "Waits for your answer: you have not answered for this right yet",
	"marked":     "Waits: this work read text from outside deck (%s), so a way out goes only with your yes to this very call",
	"instructs":  "Waits: this work read text from outside deck (%s), so it changes what a module runs only with your yes",
	"over":       "Waits: this run spent the most its module allows per run; more goes only with your yes to this call",
	"draft_tool": "Waits: a draft or a trial run, so you answer each of its calls",
}

// readSays are why a marked call waits, plainly, by the kind of the first source of what its turn read; %s is where
// it came from. spec: GATE-040
var readSays = map[string]string{
	untrusted.Network:   "Waits: the module read the internet (%s), so I ask your yes to this very call",
	untrusted.WebFetch:  "Waits: the module read the internet (%s), so I ask your yes to this very call",
	untrusted.WebSearch: "Waits: the module read the internet (%s), so I ask your yes to this very call",
	untrusted.Tool:      "Waits: the module read an answer from outside (%s), so I ask your yes to this very call",
	untrusted.Token:     "Waits: the module read words from outside deck (%s), so I ask your yes to this very call",
	untrusted.File:      "Waits: the module read files from outside deck (%s), so I ask your yes to this very call",
}

// waitsLine is why a frozen call waits in the words of tr, by the row it takes; a call whose turn read from outside
// says so by its first source, short its words of where. Empty for a row that would not ask.
func waitsLine(tr func(string) string, row string, f *gateway.Frozen, short string) string {
	if f.Read != "" && row != "instructs" && waitsSays[row] != "" {
		row = "marked"
	}
	says := waitsSays[row]
	if f.From != nil && readSays[f.From.Source.Kind] != "" && (row == "marked" || row == "instructs") {
		says = readSays[f.From.Source.Kind]
	}
	if says == "" {
		return ""
	}
	if strings.Contains(says, "%s") {
		return fmt.Sprintf(tr(says), cmp.Or(short, f.Read, "?"))
	}
	return tr(says)
}

// WhyWaits is why the call frozen in payload waits for the owner, in lang; empty when it would not ask now.
func (s *Service) WhyWaits(ctx context.Context, payload, lang string) string {
	f, err := ask.Decode[gateway.Frozen](payload)
	if err != nil || s.Gateway == nil {
		return ""
	}
	tr := func(text string) string { return manifest.TrText(words.In(lang), text) }
	short := ""
	if f.Read != "" {
		short = shortRead(tr, f.From, f.Read)
	}
	return waitsLine(tr, s.Gateway.Waits(ctx, payload), &f, short)
}

// theirWords is the caller's why labelled as its words, on one line and bounded; it writes it in the owner's language.
func theirWords(tr func(string) string, why string) string {
	if strings.TrimSpace(why) == "" {
		return ""
	}
	short := untrusted.Short(why, whyMax)
	return fmt.Sprintf(tr("In its words: %s"), untrusted.Line(short, len(short)))
}

// headline is deck's line of what an ask changes, never the caller's: the module, what the call does by its command's
// title or the document it changes, the right in words, and for an outward call where it goes.
func headline(tr func(string) string, r askView) string {
	f := r.frozen
	line, named := tr(r.What), r.titled
	switch {
	case f == nil:
	case r.Diff != "" && len(f.Changes) == 1:
		line, named = tr(strings.TrimSuffix(f.Changes[0], " of "+r.Module)), false
	case f.Need != nil && !(registry.IsBuiltin(f.Call.Command) && f.Need.Subject == f.Call.Command):
		if w := rightWords(tr, *f.Need); w != "" {
			line += " · " + w
		}
	}
	if f != nil {
		host := manifest.Site(tr, outward(*f))
		if host != "" && !strings.Contains(line, host) {
			line = fmt.Sprintf(tr("%s, to %s"), line, host)
		}
	}
	if r.Module != "" && !named {
		line = lowerFirst(line)
	}
	if r.Module != "" {
		line = cmp.Or(r.moduleTitle, r.Module) + ": " + line
	}
	return untrusted.Short(line, headMax)
}

// rightWords are the right a call needs in the words of the catalog, with its subject where that is no command.
func rightWords(tr func(string) string, n registry.Need) string {
	r, ok := manifest.RightOf(n.Right)
	if !ok {
		return ""
	}
	w := lowerFirst(tr(r.Title))
	switch n.Right {
	case manifest.Login, manifest.Data, manifest.Files, manifest.Money:
		w += " " + n.Subject
	}
	return w
}

// outward is the host an outward call goes to: of the address it reaches, else of the network it needs.
func outward(f gateway.Frozen) string {
	for _, w := range strings.Fields(f.Target) {
		if u, err := url.Parse(w); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" {
			return u.Hostname()
		}
	}
	if f.Need != nil && f.Need.Right == manifest.Network {
		return f.Need.Subject
	}
	return ""
}

// questionTitle heads a question the picker shows in full: the short headers of its questions, else "Question".
func questionTitle(q ask.Question) string {
	var hs []string
	for _, raw := range q.Questions {
		var one struct {
			Header string `json:"header"`
		}
		if json.Unmarshal(raw, &one) == nil && one.Header != "" {
			hs = append(hs, one.Header)
		}
	}
	if len(hs) == 0 {
		return "Question"
	}
	return strings.Join(hs, " · ")
}

// shortRead is where the text a turn read from outside came from, short in the words of tr.
func shortRead(tr func(string) string, from *untrusted.From, read string) string {
	if from == nil {
		return untrusted.From{}.Says(tr, read)
	}
	return from.Says(tr, read)
}

// subject is the key of the asks that are one for the owner, with the account a sign-in waits on: a sign-in of an
// agent's login by its account, a call by its module, command, input, right and mark; none for the rest.
func (s *Service) subject(ctx context.Context, q db.Ask) (string, string) {
	provider := ""
	if q.ProcessID.Valid {
		if p, err := s.St.Q.GetProcess(ctx, q.ProcessID.Int64); err == nil {
			provider = p.Provider
		}
	}
	switch q.Kind {
	case ask.KindSignIn:
		if !ask.Provider(q) || provider == "" {
			return "", ""
		}
		return "sign_in\x00" + provider, provider
	case ask.KindCall:
		f, err := ask.Decode[gateway.Frozen](q.Payload)
		if err != nil || q.State != ask.StateOpen {
			return "", ""
		}
		account := ""
		if f.As == gateway.AsStart && f.Need != nil && f.Need.Right == manifest.Login {
			account = cmp.Or(provider, f.Need.Subject)
		}
		rights, _ := json.Marshal([]any{f.Need, f.More})
		from := ""
		if f.From != nil {
			from = f.From.String()
		}
		if f.Rewrites != "" && q.ProcessID.Valid {
			// The saves of one work to the instructions of one module wait as one. spec: GATE-018
			return strings.Join([]string{ask.KindCall, gateway.Rewrites, fmt.Sprint(q.ProcessID.Int64), f.Rewrites, f.As, f.Read, from}, "\x00"), account
		}
		return strings.Join([]string{ask.KindCall, fmt.Sprint(q.ProjectID.Int64), f.Call.Command, gateway.Canonical(f.Call.Input), f.As, f.Tool,
			string(rights), f.Read, from}, "\x00"), account
	}
	return "", ""
}

// mergedBy is the key the rows of asks merge by, with the account: the subject, or while the account is signed out
// its sign-in, one for every ask that waits on it.
func (s *Service) mergedBy(ctx context.Context, q db.Ask) (string, string) {
	key, account := s.subject(ctx, q)
	if account != "" && s.signedOut(ctx, account) {
		key = "sign_in\x00" + account
	}
	return key, account
}

// signedOut says the login of an account waits for the owner to sign in again.
func (s *Service) signedOut(ctx context.Context, account string) bool {
	h, err := health.Get(ctx, s.St.Q, health.Of{}, health.Provider(account))
	return err == nil && h.Status == health.NeedsLogin
}

// said is a row in the words of lang: its heading, deck's headline, the caller's why as its words, why it waits when
// waits, its mechanics under details, and the buttons that decide it, the same on Today, in the chat and at a button.
func (s *Service) said(ctx context.Context, q db.Ask, r askView, lang string, waits bool) askView {
	ws := words.In(lang)
	tr := func(text string) string { return manifest.TrText(ws, text) }
	r.Who, r.Always = tr(r.Who), trLines(tr, r.Always)
	switch {
	case q.Kind == ask.KindQuestion:
		r.What = tr(r.What)
	case ask.Provider(q):
		r.What, r.Text = tr(r.What), tr(r.Text)
	case registry.IsBuiltin(r.Command):
		// A call of several, as assignments, says each on its line.
		r.Where = trLines(tr, r.Where)
	}
	r.Change, r.Work = trLines(tr, r.Change), tr(r.Work)
	if r.Read != "" {
		r.Read = shortRead(tr, r.from, r.Read)
	}
	if n := strings.LastIndex(r.Diff, "\n"); n >= 0 && strings.HasPrefix(r.Diff[n+1:], "… ") {
		// The line that counts the lines past the cut is deck's.
		r.Diff = r.Diff[:n+1] + tr(r.Diff[n+1:])
	}
	if waits && q.Kind == ask.KindCall && q.State == ask.StateOpen && s.Gateway != nil && r.frozen != nil {
		r.Waits = waitsLine(tr, s.Gateway.Waits(ctx, q.Payload), r.frozen, r.Read)
	}
	r.Why = theirWords(tr, r.Why)
	r.Heading = tr(headings[r.Kind])
	switch r.Kind {
	case ask.KindQuestion:
		r.Headline = r.What
	case ask.KindEnable:
		r.Headline = fmt.Sprintf(tr("Enable %s"), cmp.Or(r.ProjectTitle, r.Project))
	case ask.KindSignIn:
		r.Headline = cmp.Or(r.Where, r.account)
		if r.Headline != "" {
			r.Headline = fmt.Sprintf(tr("Sign in to %s"), r.Headline)
		}
		r.Headline = cmp.Or(r.Headline, r.What)
	default:
		r.Headline = headline(tr, r)
	}
	if q.Kind == ask.KindCall && r.What != "" {
		r.Allow = tr(fmt.Sprintf("Allow once: %s", r.What))
	}
	r.Actions = buttons(r)
	if q.Kind == ask.KindCall && q.State == ask.StateOpen && !r.Expired && weighed(r) && r.Project != "" {
		n := inView(r)
		r.Actions = slices.Insert(r.Actions, n, detailsPress(r, s.declared(ctx, q.ProjectID.Int64, *r.frozen.Need), tr))
	}
	if q.Kind == ask.KindCall && q.State == ask.StateOpen {
		r.Actions = append(r.Actions, explain(r.ID, tr))
	}
	r.Actions = append(r.Actions, later(ws, r.ID))
	r.Details = r.details()
	if r.account != "" && (q.Kind == ask.KindSignIn || s.signedOut(ctx, r.account)) {
		r = s.signIn(ctx, q, r, tr, ws)
	}
	r.InView = inView(r)
	for _, a := range r.Actions {
		// The buttons of an ask speak its language, not the reader's.
		if label, icon := manifest.Verb(ws, a.Verb); label != "" && a.Label == "" {
			a.Label = label
			if a.Icon == "" {
				a.Icon = icon
			}
		}
	}
	return r
}

// signIn is an ask that waits on the login of its account: while the login is missing, "Sign in to <account>" with
// that account's sign-in its one action, a work's request of a right after it; once back, the sign-in goes on.
func (s *Service) signIn(ctx context.Context, q db.Ask, r askView, tr func(string) string, ws map[string]string) askView {
	name := r.account
	if s.Account != nil {
		name = s.Account(ctx, q.WorkspaceID, r.account)
	}
	r.Headline, r.Heading = fmt.Sprintf(tr("Sign in to %s"), name), tr(headings[ask.KindSignIn])
	if q.Kind == ask.KindSignIn {
		r.What, r.Why, r.Details = r.Headline, "", joined(r.Text, r.By)
	}
	if !s.signedOut(ctx, r.account) {
		return r
	}
	sign := manifest.Call("sign_in", registry.Deck("agent_login"), map[string]any{"provider": r.account})
	sign.Primary = true
	r.Kind, r.What, r.Why, r.Waits, r.Change, r.Allow = ask.KindSignIn, r.Headline, "", "", "", ""
	r.Work, r.Always, r.Kept = "", "", false
	r.Actions = []*manifest.Press{sign, later(ws, r.ID)}
	return r
}

// merged are rows with the asks of one subject as the first of them, with their count; its answers answer them all.
func merged(rows []askView) []askView {
	at := map[string]int{}
	out := make([]askView, 0, len(rows))
	for _, r := range rows {
		i, ok := at[r.subject]
		if r.subject == "" || r.Expired || !ok {
			if r.subject != "" && !r.Expired {
				at[r.subject] = len(out)
			}
			out = append(out, r)
			continue
		}
		out[i].also = append(out[i].also, r.ID)
		if r.Diff != "" {
			// Each change the one answer makes shows under the details.
			out[i].Details = joined(out[i].Details, r.Headline, r.Diff)
		}
	}
	for i := range out {
		r := &out[i]
		if len(r.also) == 0 {
			continue
		}
		r.Count = len(r.also) + 1
		for _, a := range r.Actions {
			if a.Command == registry.Deck("ask_answer") && a.Params["ask"] == r.ID {
				a.Params["also"] = r.also
			}
		}
	}
	return out
}

// explainText is the owner's message the Explain button of a request sends.
const explainText = "Explain this request: what changes, why, which rights and what I risk."

// explain opens a topic of the master holding the request. spec: GATE-039
func explain(id int64, tr func(string) string) *manifest.Press {
	p := manifest.Call("", registry.Deck("chat_send"), map[string]any{"text": tr(explainText), "screen": fmt.Sprintf(`{"ask": %d}`, id)})
	p.Label, p.Icon, p.Chat = tr("Explain"), "message-question", true
	return p
}

// detailsPress opens the module's settings at Rights with the details of the right a request asks on its declared
// subject. spec: GATE-042
func detailsPress(r askView, subject string, tr func(string) string) *manifest.Press {
	return &manifest.Press{Verb: "details", Label: tr("Details"), Icon: "info-circle", Screen: "settings", Project: r.Project,
		Params: map[string]any{"tab": "Rights", "dialog": "right_details", "right": r.frozen.Need.Right, "subject": subject}}
}

// declared is the subject of its manifest a module's need stands on, one it names before *; the need's own when none.
func (s *Service) declared(ctx context.Context, project int64, n registry.Need) string {
	m, _, err := docs.Rights(ctx, s.St.Q, project)
	if err != nil {
		return n.Subject
	}
	who := manifest.Declared{Right: n.Right, Who: n.Who}.Whom()
	found := ""
	for _, d := range m.Rights {
		for _, has := range d.What {
			if d.Right == n.Right && d.Whom() == who && manifest.Covers(n.Right, has, n.Subject) && (found == "" || found == "*") {
				found = has
			}
		}
	}
	return cmp.Or(found, n.Subject)
}

// later is the last button of every ask: it sets the ask aside until the time the owner picks, the last the one
// deck.ask_later takes without one, and it waits on Today. spec: SCR-036
func later(ws map[string]string, ask int64) *manifest.Press {
	p := manifest.Answer("later", registry.Deck("ask_later"), "until", map[string]any{"ask": ask})
	p.Label, p.Icon = manifest.Verb(ws, "later")
	p.Hold, p.Options = true, []string{LaterHour, LaterEvening, LaterMorning}
	for _, w := range []string{"In an hour", "This evening", "Tomorrow morning"} {
		p.Labels = append(p.Labels, manifest.Tr(ws, w))
	}
	return p
}

// details are what a request keeps under its disclosure, never shown at once: its diff, where its text came from, who
// asks and the call, where it reaches past its change and its input whole.
func (r askView) details() string {
	where, input := "", ""
	if r.Where != r.Change {
		where = r.Where
	}
	if r.Kind == ask.KindCall || r.Kind == ask.KindUnknown {
		if b, err := json.MarshalIndent(r.Payload, "", "  "); err == nil {
			input = string(b)
		}
	}
	return joined(r.Diff, r.Read, r.By, r.Command, where, input)
}

// joined are the lines that are not empty, one under another.
func joined(lines ...string) string {
	return strings.Join(slices.DeleteFunc(lines, func(l string) bool { return l == "" || l == "null" }), "\n")
}

// lowerFirst is a phrase with its first letter small, as it reads after a colon; a name of one word stays.
func lowerFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if next, _ := utf8.DecodeRuneInString(s[n:]); !strings.Contains(s, " ") || unicode.IsUpper(next) {
		return s
	}
	return string(unicode.ToLower(r)) + s[n:]
}
