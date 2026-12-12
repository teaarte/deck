package browser

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserTheLogAttachesAFile: the clip under a process's log opens the file picker, a picked file shows as a
// chip that its cross takes off, and the remark goes to the agent with the files left. spec: DPROC-017
func TestRealBrowserTheLogAttachesAFile(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	p := e.Project("jobs", harness.TestManifest([]string{harness.AgentCommand("job", "")}, nil))
	job := e.Run(p, "job")
	e.WaitState(job, "done")
	b := Open(t)
	var paths []string
	for _, name := range []string{"keep.txt", "drop.txt"} {
		path := filepath.Join(b.dir, name)
		if err := os.WriteFile(path, []byte("body of "+name), 0o600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	b.Open(e, "#/deck/process/"+fmt.Sprint(job))
	b.until("the clip beside the remark", `document.querySelector('[data-log-say-box] [aria-label="Attach files"]')`)
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.locator('[data-log-say-box] [aria-label="Attach files"]').click(); }`})
	b.call("browser_file_upload", map[string]any{"paths": paths})
	chips := `[...document.querySelectorAll('[data-log-say-box] .mantine-Badge-root')].map((x) => x.innerText.trim()).join(' ')`
	b.until("both files picked by the clip", chips+` === 'keep.txt drop.txt'`)
	b.eval(`([...document.querySelectorAll('[data-log-say-box] .mantine-Badge-root')].find((x) => x.innerText.includes('drop.txt')).querySelector('button').click(), '')`)
	b.until("the dropped file off", chips+` === 'keep.txt'`)
	b.type_(`document.querySelector('[data-log-say-box] input[placeholder="What to change"]')`, "use the file")
	b.eval(`(document.querySelector('[data-log-say-box] button[aria-label="Send"]').click(), '')`)
	e.Until("the second turn with the remark and the file left", func() bool {
		cs := e.Fake.Calls()
		return len(cs) == 2 && strings.Contains(cs[1].Prompt, "use the file") && strings.Contains(cs[1].Prompt, "keep.txt") &&
			!strings.Contains(cs[1].Prompt, "drop.txt")
	})
	b.until("the chips gone once sent", `!document.querySelector('[data-log-say-box] .mantine-Badge-root')`)
}

// TestRealBrowserTheCardsRefresh: arranging the desktop offers Refresh all cards only while the master runs, and its
// press starts one run of the master's skin over the modules with data. spec: DSCR-022
func TestRealBrowserTheCardsRefresh(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("shelf", harness.WidgetsManifest)
	e.Must("deck.record_upsert", map[string]any{"project": "shelf", "collection": "items", "records": harness.Jsonl(map[string]any{"name": "a", "n": 1})}, nil)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 1000})
	b.Open(e, "")
	b.until("the card of the module", `document.querySelector('[data-cell="shelf"]')`)
	b.arrange()
	if got := b.eval(`String(!!document.querySelector('[data-cards-refresh]'))`); got != "false" {
		t.Fatalf("a paused master offers no refresh: %s", got)
	}
	b.eval(`(document.querySelector('[data-placing-done]').click(), '')`)
	b.until("the arranging done", `!document.querySelector('[data-apps][data-placing]')`)

	e.MasterAwake()
	b.Open(e, "")
	b.until("the card of the module", `document.querySelector('[data-cell="shelf"]')`)
	b.arrange()
	refresh := `document.querySelector('[data-apps][data-placing] [data-cards-refresh]')`
	b.until("the refresh among the arranging buttons", refresh+`?.innerText.trim() === 'Refresh all cards'`)
	b.shot("cards-refresh")
	b.eval(`(` + refresh + `.click(), '')`)
	e.Until("one run of the master's skin", func() bool { return len(e.RunsOf("master", "skin")) == 1 })
	e.WaitState(e.RunsOf("master", "skin")[0].ID, "done")
	if got := b.eval(`String(!!document.querySelector('[data-apps-failed]'))`); got != "false" {
		t.Fatalf("the press fails: %s", b.eval(`document.querySelector('[data-apps-failed]').innerText`))
	}
	if runs := e.RunsOf("master", "skin"); len(runs) != 1 {
		t.Fatalf("one press is one run: %+v", runs)
	}
}

// TestRealBrowserTheLookOffersDeki: the Look's buttons of Deki open the chat with their draft in its input and send
// nothing, and its upload opens the wallpaper's dialog. spec: DSCR-024
func TestRealBrowserTheLookOffersDeki(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/deck/settings?tab=Look")
	buttons := `[...document.querySelectorAll('[data-look-button]')].filter((x) => x.offsetParent)`
	b.until("the Look's buttons", buttons+`.map((x) => x.dataset.lookButton).join(' ') === 'photo-up photo palette brush sparkles'`)
	b.shot("look-buttons")
	b.eval(`(() => { window.sent = 0; const f = window.fetch;
		window.fetch = (u, o) => { if (String(u).includes('chat_send')) window.sent++; return f(u, o); }; return '' })()`)
	b.eval(`(` + buttons + `.find((x) => x.dataset.lookButton === 'palette').click(), '')`)
	input := `document.querySelector('[data-chat-panel] [data-chat-input]')`
	b.until("the chat open with the theme's draft", input+`?.value === 'Create a new theme of deck: '`)
	if got := b.eval(`[window.sent, document.querySelectorAll('[data-chat-panel] [data-message-id]').length].join(' ')`); got != "0 0" {
		t.Fatalf("the press sends nothing and the new topic has no message: %s", got)
	}
	b.eval(`(` + buttons + `.find((x) => x.dataset.lookButton === 'photo-up').click(), '')`)
	b.until("the wallpaper's dialog", `[...document.querySelectorAll('[role=dialog]')].some((x) => x.innerText.includes('Upload a wallpaper') && x.querySelector('[data-field]'))`)
}

// TestRealBrowserTheChatSuggests: a new topic on a module's screen suggests its commands the owner may give without
// input, its agents' first; a suggestion goes into the input and sends with it. spec: DSCR-033
func TestRealBrowserTheChatSuggests(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("jobs", harness.Manifest(`{"commands": [`+harness.AgentCommand("tidy", "")+`, `+
		harness.AgentCommand("sum", `{"type": "object", "properties": {"n": {"type": "integer"}}, "required": ["n"]}`)+`],
  "screens": [{"name": "main", "title": "Jobs", "blocks": [{"type": "actions", "actions": [{"label": "Tidy", "command": "tidy"}]}]}],
  "menu": ["main"]}`))
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/p/jobs/main")
	b.until("the cockpit", `document.querySelector('[data-chat-toggle]')`)
	b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	suggest := `[...document.querySelectorAll('[data-chat-empty] [data-suggest]')]`
	b.until("the module's command without input suggested, none that needs one", suggest+`.map((x) => x.innerText.trim()).join('|') === 'tidy'`)
	b.shot("chat-suggest")
	b.eval(`(` + suggest + `[0].click(), '')`)
	b.until("the suggestion in the input", `document.querySelector('[data-chat-panel] [data-chat-input]')?.value === 'tidy'`)
	b.eval(`(document.querySelector('[data-chat-send]').click(), '')`)
	e.Until("the suggestion sent as the owner's message", func() bool {
		ms := e.ChatMessages(1)
		return len(ms) > 0 && ms[0].Role == "owner" && ms[0].Text == "tidy"
	})
}

// TestRealBrowserPushesTurnOnAndOff: Settings turns pushes on for this device by the browser's subscription, lists
// the device with its stop, and turns them off by the toggle and by the stop. spec: DWEB-004
func TestRealBrowserPushesTurnOnAndOff(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/deck/settings?tab=Devices")
	toggle := `document.querySelector('[data-pushes] [data-push-toggle]')`
	b.until("the push toggle, enabled by deck's key", toggle+` && !`+toggle+`.disabled && `+toggle+`.innerText.trim() === 'Get pushes here'`)
	// Chromium's push service is not reachable from a test: the browser's subscription stands in for it.
	b.eval(`(() => { let sub = null;
		const make = () => ({ endpoint: 'https://push.example.com/send/test', getKey: (n) => new TextEncoder().encode(n).buffer,
			unsubscribe: async () => { sub = null; return true } });
		Notification.requestPermission = async () => 'granted';
		PushManager.prototype.getSubscription = async () => sub;
		PushManager.prototype.subscribe = async () => (sub = make());
		return '' })()`)
	pushed := func() []bool {
		var ds []struct{ Push bool }
		e.Must("deck.devices_list", nil, &ds)
		var on []bool
		for _, d := range ds {
			if d.Push {
				on = append(on, true)
			}
		}
		return on
	}
	turn := func(label string) {
		b.until("the toggle "+label, toggle+`?.innerText.trim() === '`+label+`' && !`+toggle+`.disabled && !`+toggle+`.dataset.loading`)
		b.eval(`(` + toggle + `.click(), '')`)
	}

	turn("Get pushes here")
	b.until("this device listed with its stop", `document.querySelectorAll('[data-pushes] [data-push-device]').length === 1 && `+toggle+`.innerText.trim() === 'Stop pushes here'`)
	if on := pushed(); len(on) != 1 {
		t.Fatalf("deck keeps one device with pushes: %v", on)
	}
	b.shot("pushes-on")
	turn("Stop pushes here")
	b.until("no device listed", `!document.querySelector('[data-pushes] [data-push-device]')`)
	if on := pushed(); len(on) != 0 {
		t.Fatalf("the toggle stops the pushes in deck: %v", on)
	}

	turn("Get pushes here")
	b.until("this device listed again", `document.querySelector('[data-pushes] [data-push-device] button')`)
	b.eval(`(document.querySelector('[data-pushes] [data-push-device] button').click(), '')`)
	b.until("its stop takes it off the list", `!document.querySelector('[data-pushes] [data-push-device]')`)
	if on := pushed(); len(on) != 0 {
		t.Fatalf("the device's stop ends its pushes in deck: %v", on)
	}
	if got := b.eval(`String(!!document.querySelector('[data-failed-press]'))`); got != "false" {
		t.Fatalf("a press failed: %s", b.eval(`document.querySelector('[data-failed-press]').innerText`))
	}
}
