package providers

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestAccountsAreOnePlace: two Claude Code accounts and one of Codex added, signed in, given work and checked in one
// wizard; one list shows, renames, signs in again and removes them; no step offers a choice deck's data rules out.
func TestAccountsAreOnePlace(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.ChecksPass()
	// Only a login deck signed in passes the self-check; one with no sign-in answers that it needs one.
	before, err := os.ReadFile(filepath.Join(c.Dir, "before"))
	if err != nil {
		t.Fatal(err)
	}
	c.Before(strings.Replace(string(before), "if grep -q -e 'self-check of deck'", `if [ -s "$c/login" ] && grep -q -e 'self-check of deck'`, 1))
	nologin, err := os.ReadFile(harness.Testdata("claude/nologin.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c.Dir, "stream.login."), nologin, 0o644); err != nil {
		t.Fatal(err)
	}
	x := harness.NewCodex(t)
	x.Stream(1, "nologin.jsonl")
	e := harness.New(t, harness.WithCLI(c), harness.WithCodex(x))
	e.App.Providers.Check("claude-code")
	e.App.Providers.Check("codex")
	e.WaitHealth("provider:claude-code", "needs_login")
	e.WaitHealth("provider:codex", "needs_login")

	at := func(params map[string]any) map[string]any {
		b, _ := json.Marshal(params)
		return map[string]any{"tab": "Models", "dialog": "account", "params": string(b)}
	}
	models := map[string]any{"tab": "Models"}
	ids := map[string]string{}
	// in is the read of the block of Settings with this title alone, as the client reads a block it shows.
	in := func(title string, params map[string]any) map[string]any {
		t.Helper()
		if ids[title] == "" {
			ids[title], _ = e.FindBlock("", "settings", title)
		}
		return harness.Merge(params, map[string]any{"block": ids[title]})
	}
	one := func(title string, params map[string]any) harness.Data {
		t.Helper()
		q := in(title, params)
		return e.Read("", "settings", q).Data[q["block"].(string)]
	}
	rows := func(title string, params map[string]any) []harness.ListItem {
		t.Helper()
		return harness.BlockData[[]harness.ListItem](t, one(title, params)["items"])
	}
	press := func(a map[string]any, input map[string]any) []byte {
		t.Helper()
		a = harness.Merge(a, nil)
		a["params"] = harness.Merge(a["params"].(map[string]any), input)
		code, out := e.Press(a)
		if code != 200 {
			t.Fatalf("the press of %v: %d %s", a, code, out)
		}
		return out
	}
	// pick is the first step: the kind of account picked opens the sign-in of its first login that needs one, else the
	// steps of the account it names.
	pick := func(kind string) map[string]any {
		t.Helper()
		for _, it := range rows("What to add", at(nil)) {
			if it.Logo == kind {
				p := harness.Merge(it.Actions[0]["params"].(map[string]any), nil)
				if p["login"] != nil {
					p["account"] = p["login"]
				}
				delete(p, "tab")
				delete(p, "dialog")
				return p
			}
		}
		t.Fatalf("no kind %s to add", kind)
		return nil
	}
	// signin is the read of the sign-in dialog of an account.
	signin := func(name string) map[string]any {
		b, _ := json.Marshal(map[string]any{"login": name})
		return map[string]any{"tab": "Models", "dialog": "signin", "params": string(b)}
	}
	// account is the row of an account in the one list, where the wizard ends.
	account := func(name string) []harness.ListItem {
		t.Helper()
		var out []harness.ListItem
		for _, it := range rows("Models, where they come from", models) {
			if it.Title == name || fmt.Sprint(it.ID) == name {
				out = append(out, it)
			}
		}
		return out
	}
	// walk ends the wizard at the account's row of the one list, then signs it in, gives it the work and checks it,
	// each by a button of that row.
	walk := func(p map[string]any, signIn func(), work string, checked func() bool) {
		t.Helper()
		name := p["account"].(string)
		if p["adding"] != nil {
			step := rows("Add the account", at(p))
			if len(step) != 1 || harness.Verb(t, step[0].Actions, "sign_in")["params"].(map[string]any)["login"] != name {
				t.Fatalf("the wizard's last step opens the sign-in of the account: %+v", step)
			}
		}
		acc := account(name)
		if len(acc) != 1 {
			t.Fatalf("the account added stands in the one list: %+v", acc)
		}
		if acc[0].Tone == "ok" || !harness.HasVerb(acc[0].Actions, "sign_in") {
			t.Fatalf("an account not signed in offers its sign-in: %+v", acc)
		}
		if harness.Verb(t, acc[0].Actions, "sign_in")["params"].(map[string]any)["login"] != name {
			t.Fatalf("Sign in on the card opens the account's sign-in: %+v", acc)
		}
		var l harness.SignInRow
		if err := json.Unmarshal(press(e.Button("", "settings", signin(name), "deck.agent_login", map[string]any{"provider": name}), nil), &l); err != nil || l.URL == "" {
			t.Fatalf("Sign in of the dialog gives the link: %+v %v", l, err)
		}
		if b := harness.BlockData[[]harness.ScreenRow](t, e.Read("", "settings", signin(name)).Block("Step 1: open the link").Data["rows"]); !strings.Contains(fmt.Sprint(b), l.URL) {
			t.Fatalf("the sign-in dialog shows the link of the account: %+v", b)
		}
		signIn()
		e.Until("the sign-in of "+name+" to end", func() bool { return len(signIns(e)) == 0 })
		e.WaitHealth("provider:"+name, "ok")
		acc = account(name)
		var give map[string]any
		for _, a := range acc[0].Actions {
			if a["command"] == "deck.assignment_set" {
				give = a
			}
		}
		labels, _ := give["labels"].([]any)
		at := slices.IndexFunc(labels, func(l any) bool { return l == work })
		if at < 0 {
			t.Fatalf("a login is offered the works it fits by their titles: %+v", acc[0].Actions)
		}
		press(give, map[string]any{"assignments": give["options"].([]any)[at]})
		calls := c.Calls() + x.Calls()
		check := harness.Verb(t, account(name)[0].Actions, "check")
		// The check after the sign-in may still be ending; a press then is refused, and the owner presses again.
		e.Until("the check of "+name+" to start", func() bool { code, _ := e.Press(check); return code == 200 })
		e.Until("the check turn of "+name, func() bool { return c.Calls()+x.Calls() > calls && checked() })
		e.WaitHealth("provider:"+name, "ok")
	}
	code := func(name, code string) func() {
		return func() {
			// The dialog's step 2 is a form of the code, its account fixed.
			var form struct{ Fixed map[string]any }
			_ = json.Unmarshal(e.View("", "settings", signin(name)).Block("Step 2: enter the code").Data["value"], &form)
			if form.Fixed["provider"] != name {
				t.Fatalf("the code goes to the account's sign-in: %+v", form)
			}
			press(map[string]any{"command": "deck.agent_login_finish", "params": form.Fixed}, map[string]any{"code": code})
		}
	}
	claudeChecked := func() bool { return true }

	first := pick("claude-code")
	if first["account"] != "claude-code" || first["adding"] != nil {
		t.Fatalf("the first Claude Code account is the CLI's own login while it needs a sign-in: %v", first)
	}
	if b, _ := json.Marshal(e.Screen("", "settings", at(first))); strings.Contains(string(b), `"command":"deck.connection_set"`) {
		t.Fatal("an account that is there is not added again")
	}
	walk(first, code("claude-code", "good-code-1"), "Look into an error", claudeChecked)

	second := pick("claude-code")
	if second["account"] != "claude-code-2" {
		t.Fatalf("the next Claude Code account takes a name of its own: %v", second)
	}
	add := e.Button("", "settings", in("Add the account", at(second)), "deck.connection_set", map[string]any{"name": "claude-code-2"})
	press(add, nil)
	e.WaitHealth("provider:claude-code-2", "needs_login")
	walk(second, code("claude-code-2", "good-code-2"), "The look of cards", claudeChecked)

	third := pick("codex")
	if third["account"] != "codex" {
		t.Fatalf("Codex while it needs a sign-in is its own login: %v", third)
	}
	for i, s := range []string{"selfcheck.jsonl", "selfcheck_resume.jsonl", "selfcheck_offline.jsonl"} {
		x.Stream(2+i, s)
		x.Stream(5+i, s)
	}
	walk(third, func() {
		if err := os.WriteFile(filepath.Join(x.Dir, "approve"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}, "Look into an error", func() bool { return x.Calls() >= 7 })

	list := func() map[string]harness.ListItem {
		out := map[string]harness.ListItem{}
		for _, it := range rows("Models, where they come from", models) {
			out[fmt.Sprint(it.ID)] = it
		}
		return out
	}
	got := list()
	for name, work := range map[string]string{"claude-code": "Deki · Reply", "claude-code-2": "deck · The look of cards", "codex": "Deki · Look into an error"} {
		if it, ok := got[name]; !ok || it.Tone != "ok" || !strings.Contains(it.Meta, work) || !strings.HasPrefix(it.Text, "Signed in · Works") {
			t.Fatalf("the one list shows %s with its work and state: %+v", name, got)
		}
	}
	var m harness.ModelsOut
	e.Must("deck.models_list", nil, &m)
	for _, a := range m.Assignments {
		if a.Command == "on_error" && fmt.Sprint(a.Models) != "[codex claude-code quiet]" {
			t.Fatalf("each account given the work goes first, the one before after it: %+v", a)
		}
	}
	if give := got["claude-code"].Actions; slices.ContainsFunc(give, func(a map[string]any) bool {
		return a["command"] == "deck.assignment_set" && fmt.Sprint(a["labels"]) != "[Look into an error The look of cards]"
	}) {
		t.Fatalf("an account is offered only the work it does not have yet: %+v", give)
	}
	for _, name := range []string{"claude-code", "claude-code-2"} {
		if harness.Verb(t, got[name].Actions, "remove")["command"] != "deck.account_delete" {
			t.Fatalf("every login is removed alike: %+v", got[name].Actions)
		}
	}

	var rename map[string]any
	for _, a := range got["claude-code-2"].Actions {
		if a["command"] == "deck.account_rename" {
			rename = a
		}
	}
	press(rename, map[string]any{"title": "Work"})
	if it, ok := list()["claude-code-2"]; !ok || it.Title != "Work" || !slices.Contains(strings.Split(it.Details, "\n"), "claude-code-2") {
		t.Fatalf("a renamed account reads by its new name, its name in its details: %+v", list())
	}
	e.Refused("deck.account_rename", map[string]any{"name": "nobody", "title": "x"}, 404, "no account")
	var l harness.SignInRow
	if err := json.Unmarshal(press(e.Button("", "settings", signin("claude-code-2"), "deck.agent_login", map[string]any{"provider": "claude-code-2"}), nil), &l); err != nil || !l.Paste {
		t.Fatalf("the sign-in dialog signs an account in again: %+v %v", l, err)
	}
	e.Must("deck.agent_login_finish", map[string]any{"provider": "claude-code-2", "code": "good-code-3"}, nil)
	e.Until("the sign-in again to end", func() bool { return len(signIns(e)) == 0 })
	press(harness.Verb(t, list()["claude-code-2"].Actions, "remove"), nil)
	if _, ok := list()["claude-code-2"]; ok {
		t.Fatalf("Remove on the list removes the account: %+v", list())
	}
	again := pick("claude-code")
	if again["account"] != "claude-code-2" {
		t.Fatalf("a removed account leaves its name free: %v", again)
	}
	press(e.Button("", "settings", in("Add the account", at(again)), "deck.connection_set", map[string]any{"name": "claude-code-2"}), nil)
	if _, ok := list()["claude-code-2"]; !ok {
		t.Fatalf("a removed account takes its name for the owner with it: %+v", list())
	}

	e.Must("deck.account_switch", map[string]any{"name": "codex", "off": true}, nil)
	for _, it := range rows("What to add", at(nil)) {
		if strings.Contains(fmt.Sprint(it.Actions), "codex") {
			t.Fatalf("a CLI turned off is no account to add: %+v", it)
		}
	}
}
