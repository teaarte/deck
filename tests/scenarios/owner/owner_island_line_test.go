package owner

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/internal/words"
	"deck2/tests/harness"
)

// fetcherModule is a module with a title, whose command fetches.
var fetcherModule = harness.Manifest(`{"title": "News fetcher", "commands": [
    {"name": "fetch", "title": "Fetch", "description": "Fetches the news.",
      "input": {"type": "object", "properties": {"clip": {"type": "string"}}},
      "executor": {"type": "agent", "prompt": "Fetch the news."}}]}`)

// TestTheCalmLineNamesTheModuleAndItsState (SCR-036): the calm island's line names the module by its title and says
// its state, failed or working, and Deki's turn by Deki; never the command's title or the master. spec: DSCR-032
func TestTheCalmLineNamesTheModuleAndItsState(t *testing.T) {
	t.Parallel()
	release, hold := make(chan struct{}), make(chan struct{})
	defer close(release)
	defer close(hold)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if strings.Contains(c.Req.Prompt, "think it over") {
			select {
			case <-hold:
			case <-ctx.Done():
			}
			return provider.Result{Text: "done"}
		}
		var in struct{ Clip string }
		if m := harness.InputOf.FindStringSubmatch(c.Req.Prompt); m != nil {
			_ = json.Unmarshal([]byte(m[1]), &in)
		}
		switch in.Clip {
		case "slow":
			select {
			case <-release:
			case <-ctx.Done():
			}
		case "broken":
			return provider.Fail(fault.TaskFailed, "the source is down")
		}
		return provider.Result{Text: "fetched"}
	}))
	e.Project("news", fetcherModule)
	line := func(c harness.Client) (string, string) {
		t.Helper()
		var m map[string]json.RawMessage
		c.Must("deck.widget_get", map[string]any{"widget": "island"}, &m)
		parts := harness.ChatParts(t, m)
		var state, line string
		_ = json.Unmarshal(parts["state"], &state)
		_ = json.Unmarshal(parts["line"], &line)
		return state, line
	}
	ru := words.In("ru")
	says := func(state, form, title string) {
		t.Helper()
		en := fmt.Sprintf(form, title)
		e.Until(fmt.Sprintf("the island says %q", en), func() bool {
			st, l := line(e.In("en"))
			return st == state && l == en
		})
		if _, l := line(e.In("ru")); ru[form] == "" || l != fmt.Sprintf(ru[form], cmp.Or(ru[title], title)) {
			t.Fatalf("the line in Russian names the module and its state: %q", l)
		}
	}

	broken := e.Start("news", "fetch", map[string]any{"clip": "broken"})
	e.WaitState(broken, "error")
	says("error", "%s failed", "News fetcher")
	e.Must("deck.process_dismiss", map[string]any{"process": broken}, nil)

	slow := e.Start("news", "fetch", map[string]any{"clip": "slow"})
	e.WaitState(slow, "running")
	says("working", "%s is working", "News fetcher")
	release <- struct{}{}
	e.WaitState(slow, "done")

	e.Say(0, "think it over")
	says("chat", "%s is replying", "Deki")
}
