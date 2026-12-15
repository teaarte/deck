package providers

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"deck2/tests/harness"
)

// cardsIn are the rows of a block of Settings' Models tab by their titles, as the client reads the block.
func cardsIn(e *harness.Env, block string, params map[string]any) map[string]harness.ListItem {
	e.T.Helper()
	id, _ := e.FindBlock("", "settings", block)
	q := harness.Merge(params, map[string]any{"tab": "Models", "block": id})
	out := map[string]harness.ListItem{}
	for _, it := range harness.BlockData[[]harness.ListItem](e.T, e.Read("", "settings", q).Data[id]["items"]) {
		out[it.Title] = it
		if _, ok := out[fmt.Sprint(it.ID)]; !ok {
			out[fmt.Sprint(it.ID)] = it
		}
	}
	return out
}

// giveOf is the button Give it work of an account's card, nil when the card has none.
func giveOf(it harness.ListItem) map[string]any {
	for _, a := range it.Actions {
		if a["command"] == "deck.assignment_set" {
			return a
		}
	}
	return nil
}

// worksOn are the works models_list says go to an account.
func worksOn(e *harness.Env, account string) []string {
	e.T.Helper()
	var m struct {
		Accounts []struct {
			Name  string
			Works []string
		}
	}
	e.Must("deck.models_list", nil, &m)
	for _, a := range m.Accounts {
		if a.Name == account {
			return a.Works
		}
	}
	e.T.Fatalf("no account %s: %+v", account, m.Accounts)
	return nil
}

// strs are the strings of a list a button carries.
func strs(v any) []string {
	var out []string
	list, _ := v.([]any)
	for _, x := range list {
		out = append(out, fmt.Sprint(x))
	}
	return out
}

// TestAnAccountsCardNamesTheModulesOnItAndWhyItIsIdle: spec: MDL-045, DMDL-029. An account's card names the modules and
// commands whose work goes to it; an account no work goes to says why by the fit of a model to a work.
func TestAnAccountsCardNamesTheModulesOnItAndWhyItIsIdle(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.ChecksPass()
	e := harness.New(t, harness.WithCLI(c), harness.WithProvider(&harness.Fake{}))
	secondLogin(e, "good-code-2")
	e.Project("one", harness.Declare(harness.PlainManifest, firstLogin))
	e.Project("bare", harness.PlainManifest)
	e.UseModels("one.work", "claude-code")
	e.UseModels("bare.work", "fake")

	var m struct {
		Accounts []struct {
			Name, Idle string
			Works      []string
		}
	}
	e.Must("deck.models_list", nil, &m)
	works := map[string][]string{}
	for _, a := range m.Accounts {
		works[a.Name] = a.Works
		if a.Name == "claude-code" && (a.Idle != "" || !slices.Contains(a.Works, "one · Work") || slices.Contains(a.Works, "bare · Work")) ||
			a.Name == "claude-code-2" && (len(a.Works) != 0 || !strings.Contains(a.Idle, "which module bare does not declare")) {
			t.Fatalf("models_list gives each account the works on it and why it is idle: %+v", m.Accounts)
		}
	}
	cards := cardsIn(e, "Models, where they come from", nil)
	first, second := cards["claude-code"], cards["claude-code-2"]
	if !strings.HasPrefix(first.Meta, works["claude-code"][0]+"; ") || !strings.Contains(first.Meta, "more") {
		t.Fatalf("the card names the modules and commands whose work goes to the account, the rest counted: %+v", first)
	}
	if !strings.Contains(second.Meta, "claude-code-2 is a subscription login, which module bare does not declare") {
		t.Fatalf("an account no work goes to says why, by the fit: %+v", second)
	}

	e.Must("deck.account_switch", map[string]any{"name": "claude-code", "off": true}, nil)
	e.UseModels("one.work", "claude-code-2")
	if w := worksOn(e, "claude-code-2"); !slices.Contains(w, "one · Work") {
		t.Fatalf("the work given to the second login shows on its card: %v", w)
	}
	if it := cardsIn(e, "Models, where they come from", nil)["claude-code"]; !strings.Contains(it.Meta, "turned off") {
		t.Fatalf("an account turned off says it takes no work while off: %+v", it)
	}
}

// TestGiveItWorkOffersWorksByTheirTitles: spec: MDL-045, DMDL-029. Give it work offers the works the account's model fits
// by their titles grouped by module, each with the model it has now; a press puts the account first on that work.
func TestGiveItWorkOffersWorksByTheirTitles(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.ChecksPass()
	e := harness.New(t, harness.WithCLI(c), harness.WithProvider(&harness.Fake{}))
	secondLogin(e, "good-code-2")
	e.Project("one", harness.Declare(harness.PlainManifest, firstLogin))
	e.Project("bare", harness.PlainManifest)
	e.UseModels("one.work", "claude-code")
	e.UseModels("bare.work", "fake")

	give := giveOf(cardsIn(e, "Models, where they come from", nil)["claude-code-2"])
	if give == nil {
		t.Fatal("an account that fits a work offers Give it work")
	}
	values, labels, groups, notes := strs(give["options"]), strs(give["labels"]), strs(give["groups"]), strs(give["notes"])
	at := -1
	for i := range groups {
		if groups[i] == "bare" && i < len(labels) && labels[i] == "Work" {
			t.Fatalf("a work the account does not fit is not offered: %v %v", groups, labels)
		}
		if groups[i] == "one" && i < len(labels) && labels[i] == "Work" {
			at = i
		}
	}
	if at < 0 || len(values) != len(labels) || len(groups) != len(labels) || notes[at] != "now: Claude Code" {
		t.Fatalf("the work offered by its title under its module, with the model it has now: %v %v %v %v", values, labels, groups, notes)
	}
	var one []map[string]string
	if err := json.Unmarshal([]byte(values[at]), &one); err != nil || len(one) != 1 || one[0]["project"] != "one" || one[0]["command"] != "work" ||
		one[0]["model"] != "claude-code-2" {
		t.Fatalf("the value is the assignment that gives the work: %q %v", values[at], err)
	}
	a := harness.Merge(give, nil)
	a["params"] = harness.Merge(a["params"].(map[string]any), map[string]any{"assignments": values[at]})
	if code, out := e.Press(a); code != 200 {
		t.Fatalf("the press gives the work: %d %s", code, out)
	}
	var m harness.ModelsOut
	e.Must("deck.models_list", nil, &m)
	if !slices.ContainsFunc(m.Assignments, func(a harness.AssignmentOut) bool {
		return a.Project == "one" && a.Command == "work" && fmt.Sprint(a.Models) == "[claude-code-2 claude-code]"
	}) {
		t.Fatalf("the account goes first on the work, the model before stays after it: %+v", m.Assignments)
	}
	if it := cardsIn(e, "Models, where they come from", nil)["claude-code-2"]; !slices.Contains(worksOn(e, "claude-code-2"), "one · Work") ||
		slices.Contains(strs(giveOf(it)["labels"]), "Work") && slices.Contains(strs(giveOf(it)["groups"]), "one") {
		t.Fatalf("the card names the work given and offers it no more: %+v", it)
	}
}

// TestAddingALoginNamesTheModulesThatWillUseIt: spec: MDL-045, MDL-047. Adding a login of a CLI names by title, Deki
// too, the modules that will work on it by their right on the CLI; one that declares none or was said no to is not named.
func TestAddingALoginNamesTheModulesThatWillUseIt(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.ChecksPass()
	e := harness.New(t, harness.WithCLI(c), harness.WithProvider(&harness.Fake{}))
	e.Project("one", harness.Declare(harness.PlainManifest, firstLogin))
	e.Project("bare", harness.PlainManifest)
	e.Project("held", harness.OnLogin(harness.PlainManifest))
	e.Must("deck.right_set", map[string]any{"project": "held", "right": "login", "subject": "claude-code", "answer": "no"}, nil)

	dialog := func(p map[string]any) map[string]any {
		b, _ := json.Marshal(p)
		return map[string]any{"dialog": "account", "params": string(b)}
	}
	add := cardsIn(e, "What to add", dialog(nil))["Claude Code"]
	named := func(meta string) bool {
		return strings.HasPrefix(meta, "Modules that will work on it: ") && strings.Contains(meta, "one") &&
			!strings.Contains(meta, "bare") && !strings.Contains(meta, "held") && strings.Contains(meta, "Deki") && !strings.Contains(meta, "master")
	}
	if !named(add.Meta) {
		t.Fatalf("the kind of account to add names the modules that will work on it: %+v", add)
	}
	step := cardsIn(e, "Add the account", dialog(map[string]any{"adding": "claude-code", "account": "claude-code-2"}))["Claude Code"]
	if !named(step.Meta) {
		t.Fatalf("the step that adds the login names the modules that will work on it: %+v", step)
	}
}

// TestEveryLoginIsOneAccountUnderItsHarness: spec: MDL-045, DMDL-029. Each login is one account under its CLI's maker
// with its models' marks; speech models are a service, an aggregator its name, an agent no account and no group.
func TestEveryLoginIsOneAccountUnderItsHarness(t *testing.T) {
	t.Parallel()
	e, own, _, _ := claudeOnNode(t, time.Minute)
	own.ChecksPass()
	secondLogin(e, "good-code-2")
	e.Must("deck.connection_set", map[string]any{"name": "speech", "api": "openai", "url": "http://127.0.0.1:9000/v1", "local": true}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "speech", "model": "whisper-1", "kind": "stt"}, nil)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "some/model", "kind": "text"}, nil)
	e.Must("deck.agent_set", map[string]any{"name": "mine", "command": []string{"mine-agent", "acp"}}, nil)

	var m struct {
		Accounts []struct {
			Name, Title, Group, By string
			Logos                  []string
		}
	}
	e.Must("deck.models_list", nil, &m)
	seen := map[string]int{}
	group, title := map[string]string{}, map[string]string{}
	for _, a := range m.Accounts {
		seen[a.Name]++
		group[a.Name], title[a.Name] = a.Group, a.Title
		if a.Group == "Agents" {
			t.Fatalf("an agent is said in the details of an account, not as a group of its own: %+v", a)
		}
		if a.Group == "Claude" && (a.By != "cli" || len(a.Logos) == 0) {
			t.Fatalf("a login of Claude Code is an account of a CLI with the marks of its models: %+v", a)
		}
	}
	for _, login := range []string{"claude-code", "claude-code-2", "claude-code@Mac"} {
		if seen[login] != 1 || group[login] != "Claude" {
			t.Fatalf("the login %s is one account under Claude: %+v", login, m.Accounts)
		}
	}
	if title["claude-code@Mac"] != "Claude Code · on Mac" {
		t.Fatalf("a node's login reads by its account and node: %+v", m.Accounts)
	}
	if group["speech"] != "Services" || group["openrouter"] != "OpenRouter" || seen["mine"] != 0 {
		t.Fatalf("a connection of speech models is a service, an aggregator stands under its name, an agent running no model no account: %+v", m.Accounts)
	}
}
