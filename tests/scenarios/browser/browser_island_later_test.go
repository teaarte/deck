package browser

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// later sets the ask the island shows aside by its menu, until tomorrow morning.
func (b *playwright) later() {
	b.t.Helper()
	menu := `document.querySelector('[data-ask-menu="' + ` + islandEl + `.querySelector('[data-ask]').dataset.ask + '"]')`
	b.eval(`(` + islandEl + `.querySelector('[data-ask] [data-ask-more]').click(), '')`)
	b.until("the menu of the ask with Later", menu+`?.querySelector('[data-later="morning"]')?.checkVisibility()`)
	b.eval(`(` + menu + `.querySelector('[data-later="morning"]').click(), '')`)
}

// allAsks are the asks that wait, those set aside too.
func allAsks(e *harness.Env) []harness.Ask {
	e.T.Helper()
	var as []harness.Ask
	e.Must("deck.asks_list", map[string]any{"later": true}, &as)
	return as
}

// cardWords are the headline of the card of an ask in sel and its buttons in view, as the owner reads them.
func cardWords(sel string) string {
	return `((c) => c ? [c.querySelector('[data-headline]')?.innerText, [...c.querySelectorAll('button[data-verb]')].filter((x) => x.checkVisibility())
		.map((x) => x.dataset.verb + ':' + x.innerText.trim()).join('|')].join(' / ') : '')(document.querySelector('` + sel + `'))`
}

// laterEnv is a deck with the module of posts that wait for the owner, a master that explains, and the browser on it.
func laterEnv(t *testing.T) (*harness.Env, *playwright, func(id string) int64) {
	t.Helper()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{}`) })
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Result{Text: "It posts a note to the service."}
	}))
	e.Project("notes", asksModule(svc.URL))
	e.SaveScript("notes", "scripts/main.py", harness.PythonLib+`
one = json.load(sys.stdin).get("one")
got = [deck("notes.post", {"id": i + (one or ""), "text": "hi " + i})[0] for i in (["p"] if one else ["a", "b", "c"])]
print(json.dumps({"got": got}))
`)
	_, tok := e.Token("terminal", "deck.*", "notes.*")
	post := func(id string) int64 {
		t.Helper()
		if code, out := e.As(tok).Call("notes.post", map[string]any{"id": id, "text": "hi"}); code >= 300 || !strings.Contains(string(out), `"waiting"`) {
			t.Fatalf("a post waits for the owner: %d %s", code, out)
		}
		as := e.Asks()
		return as[len(as)-1].ID
	}
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/")
	b.until("a calm island", islandEl+`?.dataset.island === 'idle' && `+islandStill)
	return e, b, post
}

// openChat opens the chat beside the screen.
func (b *playwright) openChat() {
	b.t.Helper()
	b.eval(`(document.querySelector('[data-chat-toggle][aria-expanded="true"]') || document.querySelector('[data-chat-toggle]').click(), '')`)
}

// TestRealBrowserLaterHidesAnAskEverywhere: Later in the island sets the ask aside on the server: it leaves the island
// and its count, the chat's card goes, and a reload keeps it gone. spec: SCR-036, DSCR-032
func TestRealBrowserLaterHidesAnAskEverywhere(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e, b, post := laterEnv(t)
	a := strconv.FormatInt(post("a"), 10)
	b.until("the island grown into the ask", `'grown' in `+islandEl+`.dataset && `+islandEl+`.querySelector('[data-ask="`+a+`"]') && `+islandStill)
	e.Must("deck.chat_send", map[string]any{"text": "Explain this request", "screen": `{"ask": ` + a + `}`}, nil)
	b.openChat()
	b.until("the ask's card in the chat", `document.querySelector('[data-chat-ask][data-ask="`+a+`"]')`)
	// Later sets the ask aside and answers nothing, so the island never says Answered.
	b.eval(`(window.answeredSign = false, new MutationObserver(() => { window.answeredSign ||= !!document.querySelector('[data-island-answered]') })
		.observe(document.body, {childList: true, subtree: true}), '')`)
	b.later()
	b.until("the ask left the island, its count and the chat", `!('grown' in `+islandEl+`.dataset) && !`+islandEl+`.querySelector('[data-island-count]') &&
		`+islandEl+`.dataset.island !== 'ask' && !document.querySelector('[data-chat-ask][data-ask="`+a+`"]') && `+islandStill)
	if got := b.eval(`new Promise((r) => setTimeout(() => r(String(window.answeredSign)), 1000))`); got != "false" {
		t.Fatal("an ask set aside by Later is not said Answered on the island")
	}
	b.shot("later-everywhere")
	if as := e.Asks(); len(as) != 0 {
		t.Fatalf("an ask set aside is out of what waits: %+v", as)
	}
	if as := allAsks(e); len(as) != 1 || strconv.FormatInt(as[0].ID, 10) != a {
		t.Fatalf("Later answers nothing: %+v", as)
	}
	b.eval(`(location.reload(), '')`)
	b.until("after a reload the island calm", islandEl+`?.dataset.island && `+islandStill)
	if got := b.eval(`new Promise((r) => setTimeout(() => r(String(` + islandEl + `.dataset.island === 'ask' || !!` + islandEl + `.querySelector('[data-island-count], [data-ask]'))), 1500))`); got != "false" {
		t.Fatal("after a reload the ask set aside stays out of the island")
	}
	b.openChat()
	b.until("the chat open", `document.querySelector('[data-chat-panel] [data-chat-input]')`)
	if got := b.eval(`String(!!document.querySelector('[data-chat-ask]'))`); got != "false" {
		t.Fatal("after a reload the ask set aside stays out of the chat")
	}
}

// TestRealBrowserTheIslandGrowsOnceForANewAsk: a new ask grows the island once, not again on a move or a reload; a new
// one while it waits pulses the count; an ask a press made opens it, with no card at the screen's foot. spec: SCR-036, SCR-041
func TestRealBrowserTheIslandGrowsOnceForANewAsk(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	_, b, post := laterEnv(t)
	a := strconv.FormatInt(post("a"), 10)
	b.until("a new ask grows the island", `'grown' in `+islandEl+`.dataset && `+islandEl+`.querySelector('[data-ask="`+a+`"]') && `+islandStill)
	b.press(`[data-island-pill]`)
	b.until("a press folds it to the count", `!('grown' in `+islandEl+`.dataset) && `+islandEl+`.querySelector('[data-island-count]')?.innerText === '1' && `+islandStill)
	// stays is "false" when the island did not grow in the second and a half after the screen showed.
	stays := `new Promise((r) => setTimeout(() => r(String('grown' in ` + islandEl + `.dataset)), 1500))`
	b.eval(`(location.hash = '#/p/notes/main', '')`)
	b.until("the module's screen", `[...document.querySelectorAll('button')].some((x) => x.innerText.trim().startsWith('Post one')) && `+islandStill)
	if got := b.eval(stays); got != "false" {
		t.Fatal("a move between screens does not grow the island for an ask it showed")
	}
	b.eval(`(location.reload(), '')`)
	b.until("after a reload the ask counted", islandEl+`?.querySelector('[data-island-count]')?.innerText === '1' && `+islandStill)
	if got := b.eval(stays); got != "false" {
		t.Fatal("a reload does not grow the island for an ask it showed")
	}

	pulse := b.eval(islandEl + `.querySelector('[data-island-count]')?.dataset.pulse ?? ''`)
	bb := strconv.FormatInt(post("b"), 10)
	b.until("a newer ask, while one waits, pulses the count", islandEl+`.querySelector('[data-island-count]')?.innerText === '2' &&
		`+islandEl+`.querySelector('[data-island-count]').dataset.pulse !== '`+pulse+`' && `+islandStill)
	if got := b.eval(stays); got != "false" {
		t.Fatal("a newer ask does not grow the island while another waits")
	}

	b.eval(`([...document.querySelectorAll('button')].find((x) => x.innerText.trim().startsWith('Post one')).click(), '')`)
	b.until("the ask the press made opens the island first", `'grown' in `+islandEl+`.dataset && `+islandEl+`.querySelector('[data-ask]') &&
		!['`+a+`', '`+bb+`'].includes(`+islandEl+`.querySelector('[data-ask]').dataset.ask) && `+islandStill)
	if got := b.eval(`String(document.querySelectorAll('[data-ask]').length === 1 && !document.querySelector('[data-press-ask], [data-toast]'))`); got != "true" {
		t.Fatal("the ask of a press is one card, in the island, none at the screen's foot")
	}
	b.shot("island-press-ask")
}

// TestRealBrowserOneAskCardEverywhere: an ask is one card in the island, a Today row's card and the chat: the same
// headline and the same yes and no in view, the rest in its menu; a sign-in shows its one button, Sign in. spec: SCR-041
func TestRealBrowserOneAskCardEverywhere(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e, b, post := laterEnv(t)
	a := strconv.FormatInt(post("a"), 10)
	card := `[data-island] [data-ask="` + a + `"]`
	b.until("the island grown into the ask", `document.querySelector('`+card+`') && `+islandStill)
	island := b.eval(cardWords(card))
	head, buttons, _ := strings.Cut(island, " / ")
	if head == "" || strings.Count(buttons, "|") != 1 || !strings.HasPrefix(buttons, "allow:") || !strings.Contains(buttons, "|deny") {
		t.Fatalf("the island's card has deck's headline and its yes and no in view: %s", island)
	}
	if got := b.eval(`document.querySelector('` + card + ` [data-heading]').innerText`); got != "Your yes is needed" {
		t.Fatalf("a call's card is headed by its kind: %q", got)
	}
	if got := b.eval(`String(!!document.querySelector('[data-ask-menu="` + a + `"] [data-verb="deny_because"]') && !!document.querySelector('[data-ask-menu="` + a + `"] [data-later="hour"]'))`); got != "true" {
		t.Fatal("no with a reason and Later wait in the card's menu")
	}
	b.shot("one-card-island")

	b.press(`[data-island-pill]`)
	b.until("the island folded", `!('grown' in `+islandEl+`.dataset) && `+islandStill)
	b.gear()
	b.eval(`(document.querySelector('[data-gear-menu] [data-gear-item="today"]').click(), '')`)
	b.openDecision(head)
	focus := decisionCard
	no := strings.SplitN(strings.Split(buttons, "|")[1], ":", 2)[0]
	b.until("Today's card of the ask", focus+`?.innerText.includes(`+strconv.Quote(head)+`) && `+focus+`.querySelector('button[data-verb="allow"]')?.checkVisibility() &&
		`+focus+`.querySelector('button[data-verb="`+no+`"]')?.checkVisibility()`)
	b.shot("one-card-today")
	b.eval(`(document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })), '')`)
	b.until("Today folded", `!('today' in `+islandEl+`.dataset) && `+islandStill)

	e.Must("deck.chat_send", map[string]any{"text": "Explain this request", "screen": `{"ask": ` + a + `}`}, nil)
	b.openChat()
	b.until("the same card in the topic", `document.querySelector('[data-chat-ask][data-ask="`+a+`"]')`)
	if chat := b.eval(cardWords(`[data-chat-ask][data-ask="` + a + `"]`)); chat != island {
		t.Fatalf("the card in the chat is the island's:\n%s\n%s", chat, island)
	}
	b.shot("one-card-chat")

	c := harness.NewCLI(t)
	c.Stream(0, "nologin.jsonl")
	s := harness.New(t, harness.WithCLI(c))
	s.Must("deck.project_create", map[string]any{"name": "other", "manifest": harness.Declared(harness.OnLogin(harness.PlainManifest))}, nil)
	s.Grant("other", "login", "claude-code")
	s.WaitState(s.Start("other", "work", nil), "waiting:sign_in")
	// The self-check of the CLI says what a CLI signed out says: its row goes, then the row of a login missing.
	s.SQL(`DELETE FROM health WHERE subject = 'provider:claude-code'`)
	// The row of a login missing, as the self-check writes it.
	s.SQL(`INSERT INTO health (subject, status, error) VALUES ('provider:claude-code', 'needs_login', 'not signed in')`)
	b.Open(s, "#/")
	sign := `[data-island] [data-ask][data-kind="sign_in"]`
	b.until("the island grown into the sign-in", `document.querySelector('`+sign+`') && `+islandStill)
	if got := b.eval(cardWords(sign)); got != "Sign in to Claude Code / sign_in:Sign in" {
		t.Fatalf("a sign-in's card is its one button, Sign in: %s", got)
	}
	if got := b.eval(`document.querySelector('` + sign + ` [data-heading]').innerText`); got != "Sign-in" {
		t.Fatalf("a sign-in is headed by its kind, not a yes: %q", got)
	}
	b.shot("one-card-sign-in")
}
