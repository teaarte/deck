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
	buttons := `[...document.querySelectorAll('[data-block] button')].filter((x) => x.offsetParent)`
	labels := []string{"Upload a wallpaper", "Draw a wallpaper", "Create a new theme", "Edit the mascot", "Draw the missing covers for this theme"}
	b.until("the Look's buttons", buttons+`.map((x) => x.innerText.trim()).filter((x) => `+fmt.Sprintf("%q", strings.Join(labels, "|"))+`.split('|').includes(x)).join('|') === `+fmt.Sprintf("%q", strings.Join(labels, "|")))
	b.shot("look-buttons")
	b.eval(`(() => { window.sent = 0; const f = window.fetch;
		window.fetch = (u, o) => { if (String(u).includes('chat_send')) window.sent++; return f(u, o); }; return '' })()`)
	b.eval(`(` + buttons + `.find((x) => x.innerText.trim() === 'Create a new theme').click(), '')`)
	input := `document.querySelector('[data-chat-panel] [data-chat-input]')`
	b.until("the chat open with the theme's draft", input+`?.value === 'Create a new theme of deck: '`)
	if got := b.eval(`[window.sent, document.querySelectorAll('[data-chat-panel] [data-message-id]').length].join(' ')`); got != "0 0" {
		t.Fatalf("the press sends nothing and the new topic has no message: %s", got)
	}
	b.eval(`(` + buttons + `.find((x) => x.innerText.trim() === 'Upload a wallpaper').click(), '')`)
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

// TestRealBrowserPushesTurnOnAndOff: deck's button of this device subscribes the browser and hands deck its
// subscription, its stop ends both, and another device's stop ends that device's pushes. spec: DWEB-004
func TestRealBrowserPushesTurnOnAndOff(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/deck/settings?tab=Devices")
	button := func(label string) string {
		return `[...document.querySelectorAll('[data-block] button')].find((x) => x.offsetParent && x.innerText.trim() === '` + label + `')`
	}
	b.until("this device's button of pushes from deck", button("Get pushes here"))
	// Chromium's push service is out of a test's reach: a stand-in subscribes only by deck's key, as the service would.
	var key struct{ Key string }
	if e.Must("deck.push_key_get", nil, &key); key.Key == "" {
		t.Fatal("deck gives the key of its pushes")
	}
	b.eval(`(() => { window.pushSub = null;
		const make = () => ({ endpoint: 'https://push.example.com/send/test', getKey: (n) => new TextEncoder().encode(n).buffer,
			unsubscribe: async () => { window.pushSub = null; return true } });
		Notification.requestPermission = async () => 'granted';
		PushManager.prototype.getSubscription = async () => window.pushSub;
		PushManager.prototype.subscribe = async (o) => {
			const k = btoa(String.fromCharCode(...new Uint8Array(o.applicationServerKey))).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
			if (k !== '` + key.Key + `') throw new DOMException('not the key of deck: ' + k, 'InvalidAccessError');
			return (window.pushSub = make()) };
		return '' })()`)
	pushed := func() []string {
		var ds []struct {
			Name       string
			Push, This bool
		}
		e.Must("deck.devices_list", nil, &ds)
		var on []string
		for _, d := range ds {
			if d.Push {
				on = append(on, fmt.Sprint(d.Name, d.This))
			}
		}
		return on
	}
	press := func(label string) {
		b.until("the button "+label, button(label)+` && !`+button(label)+`.disabled && !`+button(label)+`.dataset.loading`)
		b.eval(`(` + button(label) + `.click(), '')`)
	}

	press("Get pushes here")
	b.until("this device listed with its stop", button("Stop pushes here")+` && window.pushSub`)
	if on := pushed(); len(on) != 1 || !strings.HasSuffix(on[0], "true") {
		t.Fatalf("the browser's subscription reaches deck's list of devices as this device's: %v", on)
	}
	b.shot("pushes-on")
	press("Stop pushes here")
	b.until("the stop ends the browser's subscription", button("Get pushes here")+` && !window.pushSub`)
	if on := pushed(); len(on) != 0 {
		t.Fatalf("the stop ends the pushes in deck: %v", on)
	}

	e.Device("phone").Must("deck.push_subscribe", map[string]any{"endpoint": "https://push.example.com/send/phone", "p256dh": "k", "auth": "a"}, nil)
	phone := `[...[...document.querySelectorAll('[data-block]')].find((x) => x.querySelector('[data-block-head]')?.innerText.trim().startsWith('Pushes'))?.querySelectorAll('tr') ?? []].find((r) => r.innerText.includes('phone'))?.querySelector('button')`
	b.until("the phone listed with its stop", phone)
	b.eval(`(` + phone + `.click(), '')`)
	e.Until("the phone's stop ends its pushes", func() bool { return len(pushed()) == 0 })
}
