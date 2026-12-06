package registry

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestPermits(t *testing.T) {
	for _, row := range []struct {
		patterns []string
		name     string
		permits  bool
		what     string
	}{
		{[]string{"deck.record_get"}, "deck.record_get", true, "the name itself"},
		{[]string{"deck.record_get"}, "deck.record_gets", false, "a longer name"},
		{[]string{"deck.record_get"}, "deck.record_ge", false, "a shorter name"},
		{[]string{"dec.*"}, "dec.add", true, "a command under the module"},
		{[]string{"dec.*"}, "dec.sub.add", true, "a command deeper under it"},
		{[]string{"dec.*"}, "decx.add", false, "a module that starts the same"},
		{[]string{"dec.*"}, "dec", false, "the module name alone"},
		{[]string{"dec"}, "dec.add", false, "a module name without .*"},
		{[]string{"*"}, "deck.project_delete", true, "the wildcard"},
		{[]string{"*.add"}, "dec.add", false, "a wildcard in front"},
		{[]string{"dec*"}, "dec.add", false, "a star without the dot"},
		{[]string{"DEC.*"}, "dec.add", false, "another case"},
		{nil, "dec.add", false, "an empty list"},
		{[]string{"notes.get", "dec.*"}, "dec.add", true, "one of several"},
	} {
		if got := Permits(row.patterns, row.name); got != row.permits {
			t.Errorf("Permits(%q, %q) = %v, want %v: %s", row.patterns, row.name, got, row.permits, row.what)
		}
	}
}

func TestTouched(t *testing.T) {
	now := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	for _, row := range []struct {
		kind    string
		touched time.Duration
		none    bool
		fresh   bool
		what    string
	}{
		{Owner, 0, false, true, "the owner touched the passkey just now"},
		{Owner, time.Minute, false, true, "a minute ago"},
		{Owner, 4*time.Minute + 59*time.Second, false, true, "just under five minutes ago"},
		{Owner, 5 * time.Minute, false, true, "five minutes ago, the end of the batch"},
		{Owner, 5*time.Minute + time.Second, false, false, "a second past five minutes"},
		{Owner, time.Hour, false, false, "an hour ago"},
		{Owner, 7 * 24 * time.Hour, false, false, "a week ago, the longest a session lasts"},
		{Owner, -time.Second, false, false, "a touch in the future, a clock that went back"},
		{Owner, 0, true, false, "a session no ceremony began, or a call of the owner deck makes itself"},
		{Master, 0, false, false, "the master, whatever its time"},
		{Agent, 0, false, false, "an agent"},
		{Trigger, 0, false, false, "a trigger"},
		{Token, 0, false, false, "an automation token"},
	} {
		a := Actor{Kind: row.kind}
		if !row.none {
			a.Passkey = now.Add(-row.touched)
		}
		if got := Touched(a, now); got != row.fresh {
			t.Errorf("Touched(%s, %v ago) = %v, want %v: %s", row.kind, row.touched, got, row.fresh, row.what)
		}
	}
}

func Test_reachable(t *testing.T) {
	needs := func(context.Context, Actor, Subject, json.RawMessage) ([]Need, error) { return nil, nil }
	subject := func(context.Context, At, json.RawMessage) Subject { return Subject{} }
	all := []string{Owner, Master, Agent, Trigger}
	deck := &Command{Name: "deck.record_get", Callers: all}
	ownerOnly := &Command{Name: "deck.pair_link", Callers: []string{Owner}}
	untokened := (&Command{Name: "deck.thing", Callers: all}).NoTokens()
	module := &Command{Name: "notes.add", Callers: all, ProjectID: 7}
	gated := &Command{Name: "notes.send", Callers: all, ProjectID: 7, Gate: Gate{Needs: needs}}
	held := &Command{Name: "notes.fix", Callers: all, ProjectID: 7, Gate: Gate{Needs: needs, Subject: subject}}
	for _, row := range []struct {
		actor Actor
		cmd   *Command
		may   bool
		what  string
	}{
		{Actor{Kind: Owner}, deck, true, "the owner, a command of deck"},
		{Actor{Kind: Owner}, ownerOnly, true, "the owner, a command of the owner"},
		{Actor{Kind: Owner}, module, true, "the owner, a command of any module"},
		{Actor{Kind: Master}, ownerOnly, false, "the master, a command of the owner alone"},
		{Actor{Kind: Agent, ProjectID: 7}, ownerOnly, false, "an agent, a command of the owner alone"},
		{Actor{Kind: Token}, ownerOnly, false, "a token counts as the master"},
		{Actor{Kind: Token, Commands: []string{"deck.thing"}}, untokened, false, "a token, a command kept from tokens it lists"},
		{Actor{Kind: Master}, untokened, true, "the master, a command kept from tokens"},
		{Actor{Kind: Token, Commands: []string{"deck.record_get"}}, deck, true, "a token, a command it lists"},
		{Actor{Kind: Token, Commands: []string{"deck.*"}}, deck, true, "a token, every command of deck"},
		{Actor{Kind: Token}, deck, false, "a token without a list calls nothing"},
		{Actor{Kind: Token, Commands: []string{"notes.*"}}, deck, false, "a token, a command it does not list"},
		{Actor{Kind: Agent, ProjectID: 7}, module, true, "an agent, a command of its own module"},
		{Actor{Kind: Agent, ProjectID: 8}, module, false, "an agent, a command of another module"},
		{Actor{Kind: Trigger, ProjectID: 8}, module, false, "a trigger, a command of another module"},
		{Actor{Kind: Master}, module, true, "the master, a command of a module"},
		{Actor{Kind: Agent, ProjectID: 7, Commands: []string{"notes.list"}}, module, false, "an agent whose command does not list the call"},
		{Actor{Kind: Agent, ProjectID: 7, Commands: []string{"notes.*"}}, module, true, "an agent whose command lists its module"},
		{Actor{Kind: Agent, ProjectID: 7, Commands: []string{}}, module, false, "an agent whose command lists no calls"},
		{Actor{Kind: Agent, ProjectID: 7, Trial: true}, module, true, "a trial run, a call that stays in deck"},
		{Actor{Kind: Agent, ProjectID: 7, Trial: true}, gated, false, "a trial run, a call that may need a right"},
		{Actor{Kind: Agent, ProjectID: 7, Trial: true}, held, true, "a trial run, a gated call with a subject goes on to the gateway"},
		{Actor{Kind: Agent, ProjectID: 7}, gated, true, "a gated call outside a trial: the gateway decides it"},
	} {
		if got := reachable(row.actor, row.cmd) == nil; got != row.may {
			t.Errorf("reachable(%+v, %s) = %v, want %v: %s", row.actor, row.cmd.Name, got, row.may, row.what)
		}
	}
}

func Test_fits(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	clock := now
	r := New(nil, []byte("key"), func() time.Time { return clock })
	sign := func(d Drawn) string {
		b, _ := json.Marshal(d)
		return r.SignAllows(DrawnKey, string(b))
	}
	tag := Drawn{Block: "b2", Command: "web.tag", Params: map[string]any{"tag": "a", "n": 2}, Fill: []string{"text", "note"},
		Items: []string{"note"}, IDs: []string{"7", "8"}, Stays: true}
	drawn := sign(tag)
	clock = now.Add(-8 * 24 * time.Hour)
	old := sign(tag)
	clock = now
	forged := string("10"[min(int(drawn[0]-'0'), 1)]) + drawn[1:]
	for _, row := range []struct {
		block, name, drawn, input string
		fits                      bool
		what                      string
	}{
		{"b2", "web.tag", drawn, `{"tag": "a", "n": 2, "text": "x", "note": 7}`, true, "an exact fit"},
		{"b2", "web.tag", drawn, `{"tag": "a", "n": 2}`, true, "the fixed params alone"},
		{"b2", "web.tag", drawn, `{"tag": "a", "n": 2, "retry_key": "k"}`, true, "a reserved field beside"},
		{"b2", "web.tag", "", `{"tag": "a", "n": 2}`, false, "a frame's call with no drawn"},
		{"b2", "web.mark", drawn, `{"tag": "a", "n": 2}`, false, "another command"},
		{"b2", "web.tag", drawn, `{"tag": "b", "n": 2}`, false, "a changed fixed param"},
		{"b2", "web.tag", drawn, `{"tag": "a", "n": 3}`, false, "a changed fixed number"},
		{"b2", "web.tag", drawn, `{"n": 2}`, false, "a fixed param left out"},
		{"b2", "web.tag", drawn, `{"tag": "a", "n": 2, "title": "x"}`, false, "a field outside from_block"},
		{"b2", "web.tag", drawn, `{"tag": "a", "n": 2, "note": 9}`, false, "an item id not drawn"},
		{"b2", "web.tag", old, `{"tag": "a", "n": 2}`, false, "an expired signature"},
		{"b3", "web.tag", drawn, `{"tag": "a", "n": 2}`, false, "a signature of another block"},
		{"b2", "web.tag", forged, `{"tag": "a", "n": 2}`, false, "a signature deck did not make"},
		{"b2", "web.tag", r.SignAllows("web.tag", NoCalls), `{"tag": "a", "n": 2}`, false, "the calls a button allows, not a drawn button"},
	} {
		if got := r.fits(row.block, row.name, row.drawn, json.RawMessage(row.input)) == nil; got != row.fits {
			t.Errorf("fits(%s, %s, %s) = %v, want %v: %s", row.block, row.name, row.input, got, row.fits, row.what)
		}
	}
}
