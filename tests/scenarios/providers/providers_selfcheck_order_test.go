package providers

import (
	"context"
	"fmt"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"deck2/internal/health"
	"deck2/tests/harness"
)

// TestTheStartOfDeckRunsNoTurnOfACLICheckedBefore: a CLI spends turns of the subscription, so deck does not check one
// it checked before as it starts; the owner's button does.
func TestTheStartOfDeckRunsNoTurnOfACLICheckedBefore(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.ChecksPass()
	e := harness.ClockCLIEnv(t, c)
	if err := health.Write(context.Background(), e.App.Store, health.Of{}, "provider:claude-code", health.OK, ""); err != nil {
		t.Fatal(err)
	}
	e.App.Providers.Checks(context.Background(), e.Clock.Now())
	e.Settle()
	if n := c.Calls(); n != 0 {
		t.Fatalf("the start of deck runs no turn of a CLI checked before: %d calls", n)
	}
	if h := e.HealthRowOf("provider:claude-code"); h["status"] != "ok" {
		t.Fatalf("no self-check of the CLI runs at the start: %v", h)
	}
	e.Must("deck.provider_check", map[string]any{"provider": "claude-code"}, nil)
	e.WaitHealth("provider:claude-code", "ok")
}

// TestAFreshCLIWithoutALoginNeedsOneAsDeckStarts: a CLI deck never checked is checked as deck starts, so a fresh
// install shows it needs a login; without one the CLI refuses before any model call, so nothing is spent.
func TestAFreshCLIWithoutALoginNeedsOneAsDeckStarts(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.Stream(1, "nologin.jsonl")
	e := harness.ClockCLIEnv(t, c)
	e.App.Providers.Checks(context.Background(), e.Clock.Now())
	e.WaitHealth("provider:claude-code", "needs_login")
	e.Settle()
	n := c.Calls()
	if n == 0 {
		t.Fatal("the self-check ran the CLI")
	}
	e.App.Providers.Checks(context.Background(), e.Clock.Now())
	e.Settle()
	e = e.Restart()
	e.App.Providers.Checks(context.Background(), e.Clock.Now())
	e.Settle()
	if c.Calls() != n {
		t.Fatalf("a CLI that needs a login is checked once, not again at the next tick or start: %d calls, then %d", n, c.Calls())
	}
	var calls []map[string]any
	e.ModelCalls("", 0, &calls)
	for _, call := range calls {
		if call["gen_ai.usage.input_tokens"] != 0.0 || call["gen_ai.usage.output_tokens"] != 0.0 || call["cost_usd"] != nil && call["cost_usd"] != 0.0 {
			t.Fatalf("a CLI without a login spends no model call: %v", call)
		}
	}
}

// TestACLIDeckLeftRedIsCheckedAsDeckStarts: a CLI that was red or in a self-check as deck stopped is checked at the
// start, so the turns it holds do not wait for it forever.
func TestACLIDeckLeftRedIsCheckedAsDeckStarts(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.ChecksPass()
	e := harness.ClockCLIEnv(t, c)
	if err := health.Write(context.Background(), e.App.Store, health.Of{}, "provider:claude-code", health.Error, "self-check failed"); err != nil {
		t.Fatal(err)
	}
	e.App.Providers.Checks(context.Background(), e.Clock.Now())
	e.WaitHealth("provider:claude-code", "ok")
}

// TestTheModelsOfOneConnectionAreCheckedOneAtATime: two models of one connection checked together take turns, so
// their calls never meet the limit a minute of the account at once; the calls of a check are in the journal.
func TestTheModelsOfOneConnectionAreCheckedOneAtATime(t *testing.T) {
	t.Parallel()
	f := harness.NewACP(t)
	var inflight, most atomic.Int64
	llm := harness.NewModels(t, nil).Chat(func(int, harness.ChatRequest) harness.ChatReply {
		now := inflight.Add(1)
		defer inflight.Add(-1)
		for m := most.Load(); now > m && !most.CompareAndSwap(m, now); m = most.Load() {
		}
		time.Sleep(50 * time.Millisecond)
		return harness.TextReply("ok")
	})
	for i := 4; i <= 12; i++ {
		f.Stream(i, "selfcheck_"+strconv.Itoa((i-1)%3+1)+".jsonl")
	}
	e := harness.New(t, harness.WithACP(f, llm))
	e.Must("deck.model_set", map[string]any{"connection": "acp", "name": "acp2", "model": "m2", "agent": "goose"}, nil)
	e.WaitHealth("provider:acp2", "ok")
	most.Store(0)
	e.App.Providers.Check("acp")
	e.App.Providers.Check("acp2")
	e.Until("both self-checks end", func() bool { return f.Calls() >= 12 && inflight.Load() == 0 })
	e.WaitHealth("provider:acp", "ok")
	e.WaitHealth("provider:acp2", "ok")
	if n := most.Load(); n != 1 {
		t.Fatalf("the models of one connection are checked one at a time: %d calls at once", n)
	}
	var calls []map[string]any
	e.ModelCalls("", 0, &calls)
	checks := 0
	for _, c := range calls {
		if c["command"] == "self-check" && fmt.Sprint(c["process"]) == "0" {
			checks++
		}
	}
	if checks == 0 {
		t.Fatalf("the calls of a self-check are in the journal of model calls: %+v", calls)
	}
}
