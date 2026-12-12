package browser

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image/color"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"deck2/internal/app"
	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestRealBrowserMasterChat talks to the master from the side panel in the real browser: a topic and its reply,
// a question answered in the feed, a turn stopped, and the panel on the whole screen of a phone.
func TestRealBrowserMasterChat(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch {
		case strings.Contains(c.Req.Prompt, "which list"):
			c.Req.OnEvent(provider.Event{Kind: provider.EventTool, ID: "t1", Title: "records_list", Text: "{}"})
			d := c.Approve(ctx, "AskUserQuestion", map[string]any{"questions": []any{map[string]any{"question": "Which list?",
				"options": []any{map[string]any{"label": "shop"}, map[string]any{"label": "market"}}}}})
			upd, _ := d["updatedInput"].(map[string]any)
			answers, _ := upd["answers"].(map[string]any)
			return provider.Result{Text: fmt.Sprint("Picked ", answers["Which list?"])}
		case strings.Contains(c.Req.Prompt, "post it") && !strings.Contains(c.Req.Prompt, "This continues"):
			out, _ := c.Tool(ctx, "notes__post", map[string]any{"id": "a", "text": "milk"})
			return provider.Result{Text: "Asked: " + out}
		case strings.Contains(c.Req.Prompt, "think long"):
			c.Req.OnEvent(provider.Event{Kind: provider.EventMessage, Text: "Reading the list"})
			c.Req.OnEvent(provider.Event{Kind: provider.EventTool, ID: "t2", Title: "records_list", Text: "{}"})
			c.Req.OnEvent(provider.Event{Kind: provider.EventMessage, Text: "Weighing the shops"})
			c.Req.OnEvent(provider.Event{Kind: provider.EventTool, ID: "t3", Title: "Bash", Text: "{}"})
			<-ctx.Done()
			return provider.Result{}
		}
		return provider.Result{Text: "Put it into **groceries** as task #1. [Open](#/p/groceries/tasks)"}
	}), harness.WithConfig(

		func(c *app.Config) { c.QuestionWait = 2 * time.Minute; c.ConfirmTTL = time.Hour }))

	e.Must("deck.project_create", map[string]any{"name": "groceries", "prompt": "# Groceries: the shopping list.\n", "manifest": harness.TasksManifest}, nil)
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{"id": "x"}`) })
	e.Project("notes", harness.PostManifest(svc.URL, ""))
	e.Secret("notes", "svc", "k")

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/p/groceries/tasks")
	b.until("the tasks", `document.querySelector('[data-block]')`)
	b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	b.until("the chat beside the screen", `document.querySelector('[data-chat-panel] [data-chat-input]') && document.querySelector('[data-block]')`)
	b.until("an empty topic says what to do", `document.querySelector('[data-chat-empty]')?.innerText.includes('?')`)
	b.shot("chat-empty")
	say := func(text string) {
		b.type_(`document.querySelector('[data-chat-input]')`, text)
		b.eval(`(document.querySelector('[data-chat-send]').click(), '')`)
	}
	say("we are out of milk")
	b.until("the master's reply in the feed", `[...document.querySelectorAll('[data-message="master"]')].some((m) => m.querySelector('strong')?.innerText === 'groceries')`)
	b.shot("chat-reply")
	b.until("the screen the message goes with, by its titles", `document.querySelector('[data-context]')?.innerText.includes('groceries · Tasks')`)
	b.eval(`(document.querySelector('[data-context] button').click(), '')`)
	b.until("a message without the screen", `document.querySelector('[data-context-off]')`)
	b.eval(`(document.querySelector('[data-context-off]').click(), '')`)
	b.until("the screen back", `document.querySelector('[data-context]')`)
	ms := e.ChatMessages(1)
	if len(ms) != 2 || !strings.Contains(string(ms[0].Screen), `"project":"groceries"`) || !strings.Contains(string(ms[0].Screen), `"screen":"tasks"`) {
		t.Fatalf("the message carries the screen the owner is on: %+v", ms)
	}

	say("which list then?")
	b.until("the question in the feed", `document.querySelector('[data-question]')?.innerText.includes('Which list?')`)
	b.until("the turn with its calls folded", `document.querySelector('[data-turn] [data-turn-fold]') && !document.querySelector('[data-turn-log]')`)
	b.eval(`(document.querySelector('[data-turn-fold]').click(), '')`)
	b.until("the calls under Log", `document.querySelector('[data-turn] [data-turn-line]')?.innerText.includes('records_list')`)
	b.eval(`(document.querySelector('[data-question] [data-option="market"]').click(), '')`)
	b.eval(`([...document.querySelectorAll('[data-question] button')].filter((x) => !x.disabled && x.innerText.trim() !== '').pop().click(), '')`)
	b.until("the reply after the answer", `[...document.querySelectorAll('[data-message="master"]')].some((m) => m.innerText.includes('Picked market'))`)
	b.until("the question gone", `!document.querySelector('[data-question]')`)

	say("think long about it")
	b.until("the running turn says the call it makes in words with a timer and stop, its steps folded", `(() => { const t = document.querySelector('[data-turn="running"]'); return t && t.querySelector('[data-turn-now]')?.innerText === 'runs a command' &&
		/^\d+:\d\d$/.test(t.querySelector('[data-turn-timer]')?.innerText ?? '') && t.querySelector('[data-verb="stop"]') && !t.querySelector('[data-turn-step]') && !t.querySelector('[data-turn-log]') })()`)
	b.until("the head of the panel says it works", `document.querySelector('[data-chat-panel] [data-chat-live]')`)
	b.until("Deki in the turn in the pose of what it does", `document.querySelector('[data-turn="running"] [data-turn-head] [data-pose]')?.dataset.pose === 'working'`)
	b.shot("chat-turn")
	b.eval(`(document.querySelector('[data-turn-fold]').click(), '')`)
	b.until("the raw calls under Log", `document.querySelector('[data-turn-log] [data-turn-line]')?.innerText.includes('records_list') && document.querySelector('[data-turn-log] [data-verb="open"]')`)
	b.shot("chat-turn-log")
	b.eval(`(document.querySelector('[data-turn-fold]').click(), '')`)
	b.until("the log folded again", `!document.querySelector('[data-turn-log]')`)
	for _, w := range []int{1000, 800, 360, 300} {
		b.call("browser_resize", map[string]any{"width": w, "height": 800})
		b.until(fmt.Sprintf("the chat within its panel at %d", w), `(() => { const box = document.querySelector('[data-chat-panel]') ?? document.querySelector('[data-chat-phone] .mantine-Drawer-content'); if (!box) return false;
			const r = box.getBoundingClientRect(); return document.querySelector('[data-chat-send]') && ![...box.querySelectorAll('*')].some((x) => { const q = x.getBoundingClientRect(); return q.width > 0 && (q.right > r.right + 1 || q.left < r.left - 1) }) })()`)
		b.shot(fmt.Sprintf("chat-width-%d", w))
	}
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.until("the turn back in the side panel", `document.querySelector('[data-chat-panel] [data-turn] [data-verb="stop"]')`)
	b.eval(`(document.querySelector('[data-turn] [data-verb="stop"]').click(), '')`)
	b.until("the stopped reply says how far it got and goes on", `document.querySelector('[data-reply-cut][data-stopped] [data-verb="continue"]') && !document.querySelector('[data-turn]') && !document.querySelector('[data-chat-live]')`)
	b.shot("chat-stopped")

	say("post it to the notes")
	b.until("the yes it waits for, in the topic", `document.querySelector('[data-chat-ask] [data-verb="allow"]')?.innerText.includes('notes.post') || document.querySelector('[data-chat-ask] [data-verb="allow"]')?.innerText.includes('post')`)
	b.shot("chat-ask")
	b.eval(`(document.querySelector('[data-chat-ask] [data-verb="allow"]').click(), '')`)
	b.until("the card steps aside once the yes went", `!document.querySelector('[data-chat-ask]')`)
	e.Until("the call made", func() bool { return len(svc.Requests()) == 1 })

	e.Must("deck.theme_save", map[string]any{"name": "square", "text": `{"version": 1, "title": {"en": "Square"}, "mood": "flat", "roundness": 0}`}, nil)
	e.Must("deck.theme_use", map[string]any{"name": "square"}, nil)
	b.until("a theme of radius 0 squares the whole chat", `(() => { const p = document.querySelector('[data-chat-panel]'); if (!p || !document.querySelector('[data-bubble]') || !document.querySelector('[data-reply-cut]')) return false;
		const round = [p, ...p.querySelectorAll('*')].filter((x) => x.getBoundingClientRect().width > 0 && ['TopLeft', 'TopRight', 'BottomLeft', 'BottomRight'].some((c) => parseFloat(getComputedStyle(x)['border' + c + 'Radius']) > 0));
		return round.length === 0 })()`)
	b.shot("chat-square")
	e.Must("deck.theme_use", map[string]any{"name": "juce"}, nil)

	b.call("browser_resize", map[string]any{"width": 390, "height": 844})
	b.open(b.base + "/#/deck/cockpit")
	b.until("the chat on the whole phone screen", `(() => { const i = document.querySelector('[data-chat-input]'); if (!i) return false;
		const r = i.getBoundingClientRect(); return r.width > 300 && !document.querySelector('[data-chat-panel]') })()`)
	b.until("the newest topic open on the phone", `document.querySelector('[data-message="master"]')`)
	b.eval(`(document.querySelector('[data-new-topic]').click(), '')`)
	b.until("a new topic", `!document.querySelector('[data-message]')`)
	say("from the phone")
	b.until("the reply on the phone", `[...document.querySelectorAll('[data-message="master"]')].some((m) => m.innerText.includes('groceries'))`)
	b.shot("chat-phone")
	link := `([...document.querySelectorAll('[data-message="master"] a')].pop().click(), '')`
	b.eval(link)
	b.until("the screen of the link in place of the chat over it", `location.hash === '#/p/groceries/tasks' && !document.querySelector('[data-chat-phone] [data-chat-input]')?.offsetParent && document.querySelector('[data-block]')`)
	b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	b.until("the chat over the screen again", `document.querySelector('[data-chat-phone] [data-message="master"] a')`)
	b.eval(link)
	b.until("a link to the screen under the chat shows that screen", `!document.querySelector('[data-chat-phone] [data-chat-input]')?.offsetParent`)
	var ts []harness.ChatTopic
	e.ChatTopics(false, &ts)
	if len(ts) != 2 || ts[0].Title != "from the phone" {
		t.Fatalf("the phone opened a topic of its own: %+v", ts)
	}
	b.open(b.base + fmt.Sprintf("/#/?chat=%d", ts[1].ID))
	b.until("the address of a topic opens that topic", `!location.hash.includes('chat=') && [...document.querySelectorAll('[data-message="owner"]')].some((m) => m.innerText.includes('we are out of milk'))`)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	for _, at := range []struct{ address, place, title string }{{"#/deck/settings", "Settings", "Settings · deck"},
		{"#/p/master/settings", "Deki · Settings", "Settings · Deki · deck"}, {"#/deck/cockpit", "Desktop", "Desktop · deck"}} {
		b.open(b.base + "/" + at.address)
		b.until("the composer and the title name "+at.address+" as its tab and the dock do", fmt.Sprintf(`document.querySelector('[data-context]')?.innerText.trim() === %q && document.title === %q
			&& document.querySelector('[data-dock-home]')?.getAttribute('aria-label') === 'Desktop'`, at.place, at.title))
	}
}

// TestRealBrowserVoice records the microphone in the chat of the real browser: the recording goes to the whisper
// server as WAV, and its text lands in the input, where the owner sends it.
func TestRealBrowserVoice(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	heard := make(chan []byte, 1)
	whisper := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		b, _ := io.ReadAll(f)
		select {
		case heard <- b:
		default:
		}
		_, _ = w.Write([]byte(`{"text": "buy oat milk"}`))
	}))
	t.Cleanup(whisper.Close)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Result{Text: "Put it into groceries."}
	}))

	e.Must("deck.connection_set", map[string]any{"name": "whisper", "api": "raw", "url": whisper.URL + "/inference", "local": true}, nil)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/deck/cockpit")
	b.until("the cockpit", `document.querySelector('[data-chat-toggle]')`)
	b.eval(`(() => { navigator.mediaDevices.getUserMedia = async () => { const ctx = new AudioContext(); const o = ctx.createOscillator();
		const dst = ctx.createMediaStreamDestination(); o.connect(dst); o.start(); return dst.stream; }; return '' })()`)
	b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	b.until("the mic", `document.querySelector('[data-mic]')`)
	b.eval(`(document.querySelector('[data-mic]').click(), '')`)
	b.until("the recording in place of the field, nothing blinking", `document.querySelector('[data-mic-stop]') && document.querySelector('[data-hearing]') && !document.querySelector('[data-chat-input]') &&
		document.querySelector('[data-composer]').getAnimations({ subtree: true }).filter((a) => a.playState === 'running' && a.effect?.getTiming().iterations === Infinity).length === 0`)
	b.shot("chat-voice")
	time.Sleep(1500 * time.Millisecond)
	b.eval(`(document.querySelector('[data-mic-stop]').click(), '')`)
	b.until("the text in the input", `document.querySelector('[data-chat-input]').value === 'buy oat milk'`)
	if wav := harness.Receive(t, "the recording to reach whisper", heard); len(wav) < 44 || string(wav[:4]) != "RIFF" || string(wav[8:12]) != "WAVE" || binary.LittleEndian.Uint32(wav[24:28]) != 16000 {
		t.Fatalf("the recording is 16 kHz WAV: %d bytes %q", len(wav), wav[:min(len(wav), 12)])
	}
	b.eval(`(document.querySelector('[data-chat-send]').click(), '')`)
	b.until("the reply", `[...document.querySelectorAll('[data-message="master"]')].some((m) => m.innerText.includes('groceries'))`)
	b.shot("chat-voice")
}

// fakeMic gives the page a microphone that plays a tone.
const fakeMic = `(() => { navigator.mediaDevices.getUserMedia = async () => { const ctx = new AudioContext(); const o = ctx.createOscillator();
	const dst = ctx.createMediaStreamDestination(); o.connect(dst); o.start(); return dst.stream; }; return '' })()`

// clockedMic hands the recorder a block of tone on each tick of the page's timers, so Playwright's clock moves it.
const clockedMic = `(() => { const make = AudioContext.prototype.createScriptProcessor;
	AudioContext.prototype.createScriptProcessor = function (size, ins, outs) { const node = make.call(this, size, ins, outs); let f = null;
		const tone = new Float32Array(size).map((_, k) => 0.5 * Math.sin(k / 10));
		const tick = setInterval(() => f?.({ inputBuffer: { getChannelData: () => tone } }), size / this.sampleRate * 1000);
		Object.defineProperty(node, 'onaudioprocess', { get: () => f, set: (g) => { f = g; if (!g) clearInterval(tick) } });
		return node; }; return '' })()`

// voiceEnv is deck with whisper at a server that answers each recording with answer, and the chat open in the
// real browser with a microphone.
func voiceEnv(t *testing.T, answer func(n int, wav []byte) (int, string)) *playwright {
	var mu sync.Mutex
	n := 0
	whisper := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		b, _ := io.ReadAll(f)
		mu.Lock()
		n++
		code, body := answer(n, b)
		mu.Unlock()
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(whisper.Close)
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "whisper", "api": "raw", "url": whisper.URL + "/inference", "local": true}, nil)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/deck/cockpit")
	b.until("the cockpit", `document.querySelector('[data-chat-toggle]')`)
	b.eval(fakeMic)
	b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	b.until("the mic", `document.querySelector('[data-mic]')`)
	return b
}

// TestRealBrowserVoiceOfMinutes: a recording of more than three minutes reaches whisper in pieces of at most a
// minute while it goes on, and after Stop its whole text lands in the input in order.
func TestRealBrowserVoiceOfMinutes(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	checkBuiltClient(t)
	var seconds []float64
	b := voiceEnv(t, func(n int, wav []byte) (int, string) {
		seconds = append(seconds, float64(len(wav)-44)/32000)
		return 200, fmt.Sprintf(`{"text": "piece %d"}`, n)
	})
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.clock.install(); }`})
	b.eval(clockedMic)
	b.eval(`(document.querySelector('[data-mic]').click(), '')`)
	b.until("the recording", `document.querySelector('[data-mic-stop]')`)
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.clock.runFor('03:10'); }`})
	b.until("the recording going on past two minutes", `document.querySelector('[data-mic-stop]')?.innerText.includes('19')`)
	b.eval(`(document.querySelector('[data-mic-stop]').click(), '')`)
	b.until("the whole text in the input", `document.querySelector('[data-chat-input]').value === 'piece 1 piece 2 piece 3 piece 4'`)
	if len(seconds) != 4 || seconds[0] > 60.1 || seconds[0] < 44 || seconds[3] > 15 {
		t.Fatalf("the recording reached whisper in pieces of at most a minute: %v", seconds)
	}
}

// TestRealBrowserVoiceKeptOnFailure: a recording whisper did not turn into text stays with why, and Recognize again
// sends the same recording once more, whose text lands in the input.
func TestRealBrowserVoiceKeptOnFailure(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	checkBuiltClient(t)
	var got [][]byte
	b := voiceEnv(t, func(n int, wav []byte) (int, string) {
		got = append(got, wav)
		if n == 1 {
			return 503, `{"error": "whisper is loading"}`
		}
		return 200, `{"text": "call the plumber"}`
	})
	b.eval(`(document.querySelector('[data-mic]').click(), '')`)
	b.until("the recording", `document.querySelector('[data-mic-stop]')`)
	time.Sleep(1500 * time.Millisecond)
	b.eval(`(document.querySelector('[data-mic-stop]').click(), '')`)
	b.until("the recording kept with why", `document.querySelector('[data-voice-failed]')?.innerText.includes('503')`)
	b.eval(`(document.querySelector('[data-voice-again]').click(), '')`)
	b.until("the text in the input", `document.querySelector('[data-chat-input]').value === 'call the plumber' && !document.querySelector('[data-voice-failed]')`)
	if len(got) != 2 || !bytes.Equal(got[0], got[1]) {
		t.Fatalf("the same recording went again: %d", len(got))
	}
}

// TestRealBrowserVoiceAfterAFailedOne: a second tap while the microphone starts records once; a recording made while
// a failed one waits lands in the input, and Discard drops only the failed one.
func TestRealBrowserVoiceAfterAFailedOne(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	checkBuiltClient(t)
	b := voiceEnv(t, func(n int, wav []byte) (int, string) {
		if n == 1 {
			return 503, `{"error": "whisper is loading"}`
		}
		return 200, `{"text": "second thought"}`
	})
	record := func() {
		b.eval(`(document.querySelector('[data-mic]').click(), document.querySelector('[data-mic]')?.click(), '')`)
		b.until("the recording", `document.querySelector('[data-mic-stop]')`)
		time.Sleep(1500 * time.Millisecond)
		b.eval(`(document.querySelector('[data-mic-stop]').click(), '')`)
	}
	record()
	b.until("the recording kept with why", `document.querySelector('[data-voice-failed]')`)
	record()
	b.until("the second recording in the input, the first still kept", `document.querySelector('[data-chat-input]').value === 'second thought' && document.querySelector('[data-voice-failed]') && !document.querySelector('[data-mic-stop]')`)
	b.eval(`(document.querySelector('[data-voice-discard]').click(), '')`)
	b.until("the failed one dropped, the text kept", `!document.querySelector('[data-voice-failed]') && document.querySelector('[data-chat-input]').value === 'second thought'`)
	time.Sleep(1500 * time.Millisecond)
	if v := b.eval(`document.querySelector('[data-mic-stop]') ? 'recording' : 'quiet'`); !strings.Contains(v, "quiet") {
		t.Fatalf("the second tap started no recording of its own: %s", v)
	}
}

// TestRealBrowserVoiceWithoutAMicrophone: a page the browser gives no microphone, such as deck on http over the
// network, says why and takes a recording as a file, which reaches whisper as 16 kHz WAV.
func TestRealBrowserVoiceWithoutAMicrophone(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	heard := make(chan []byte, 1)
	whisper := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		b, _ := io.ReadAll(f)
		select {
		case heard <- b:
		default:
		}
		_, _ = w.Write([]byte(`{"text": "call the plumber"}`))
	}))
	t.Cleanup(whisper.Close)
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "whisper", "api": "raw", "url": whisper.URL + "/inference", "local": true}, nil)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/deck/cockpit")
	b.until("the cockpit", `document.querySelector('[data-chat-toggle]')`)
	b.eval(`(Object.defineProperty(navigator, 'mediaDevices', { value: undefined, configurable: true }), '')`)
	b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	b.until("the mic", `document.querySelector('[data-mic]')`)
	b.eval(`(document.querySelector('[data-mic]').click(), '')`)
	b.until("why there is no microphone", `document.querySelector('[data-no-mic]') && document.body.innerText.includes('https')`)
	b.eval(`(() => {
		const rate = 44100, n = rate, buf = new ArrayBuffer(44 + n * 2), v = new DataView(buf);
		const text = (at, s) => [...s].forEach((c, i) => v.setUint8(at + i, c.charCodeAt(0)));
		text(0, 'RIFF'); v.setUint32(4, 36 + n * 2, true); text(8, 'WAVE'); text(12, 'fmt '); v.setUint32(16, 16, true);
		v.setUint16(20, 1, true); v.setUint16(22, 1, true); v.setUint32(24, rate, true); v.setUint32(28, rate * 2, true);
		v.setUint16(32, 2, true); v.setUint16(34, 16, true); text(36, 'data'); v.setUint32(40, n * 2, true);
		for (let i = 0; i < n; i++) v.setInt16(44 + i * 2, Math.sin(i / 20) * 8000, true);
		const input = document.querySelector('[data-voice-input]'), dt = new DataTransfer();
		dt.items.add(new File([buf], 'memo.wav', { type: 'audio/wav' }));
		input.files = dt.files;
		input.dispatchEvent(new Event('change', { bubbles: true }));
		return '';
	})()`)
	b.until("the text in the input", `document.querySelector('[data-chat-input]').value === 'call the plumber'`)
	if wav := harness.Receive(t, "the recording to reach whisper", heard); len(wav) < 44 || string(wav[:4]) != "RIFF" || binary.LittleEndian.Uint32(wav[24:28]) != 16000 {
		t.Fatalf("the file reaches whisper as 16 kHz WAV: %d bytes", len(wav))
	}
}

// TestRealBrowserChatDeletesAWaitingMessage: a message the master has not taken has a delete button, which takes
// it away; the message its waiting reply took has none.
func TestRealBrowserChatDeletesAWaitingMessage(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() == "work" {
			select {
			case <-release:
			case <-ctx.Done():
			}
		}
		return provider.Result{Text: "Hi."}
	}))

	e.Must("deck.setting_set", map[string]any{"name": "agent_limit", "value": "1"}, nil)
	e.WaitState(e.Run(e.Project("busy", harness.TestManifest([]string{harness.AgentCommand("work", "")}, nil)), "work"), "running")

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/deck/cockpit")
	b.until("the cockpit", `document.querySelector('[data-block]')`)
	b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	b.until("the chat", `document.querySelector('[data-chat-panel] [data-chat-input]')`)
	say := func(text string) {
		b.type_(`document.querySelector('[data-chat-input]')`, text)
		b.eval(`(document.querySelector('[data-chat-send]').click(), '')`)
	}
	say("first")
	b.until("the first message, taken by the reply that waits for a slot", `document.querySelectorAll('[data-message="owner"]').length === 1 && !document.querySelector('[data-message="owner"] [data-verb="delete"]')`)
	say("sent by mistake")
	b.until("the second message with its delete button", `document.querySelectorAll('[data-message="owner"]').length === 2 && document.querySelectorAll('[data-message="owner"] [data-verb="delete"]').length === 1`)
	b.shot("chat-delete")
	b.eval(`(document.querySelector('[data-message="owner"] [data-verb="delete"]').click(), '')`)
	b.until("the deleted message gone", `document.querySelectorAll('[data-message="owner"]').length === 1 && !document.querySelector('[data-message="owner"] [data-verb="delete"]')`)
	var topics []struct{ ID int64 }
	e.ChatTopics(false, &topics)
	if ms := e.ChatMessages(topics[0].ID); len(ms) != 1 || ms[0].Text != "first" {
		t.Fatalf("only the message the master took stays: %+v", ms)
	}
	b.until("what the reply waits for, in the language of the interface", `document.querySelector('[data-turn="waiting"]')?.innerText.includes('waits for a slot')`)
	e.Must("deck.setting_set", map[string]any{"name": "language", "value": "ru"}, nil)
	b.until("what the reply waits for, in Russian", `(() => { const x = document.querySelector('[data-turn="waiting"]')?.innerText ?? ''; return x.includes('свободного места') && !x.includes('slot') })()`)
}

// TestRealBrowserChatInput: pasted and dropped files attach as the plus does, the field has no focus ring, the turn is
// one line that opens in place, and a message tells its model, cost and time on hover or a press.
func TestRealBrowserChatInput(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if strings.Contains(c.Req.Prompt, "think long") {
			c.Req.OnEvent(provider.Event{Kind: provider.EventMessage, Text: "Reading the list"})
			c.Req.OnEvent(provider.Event{Kind: provider.EventTool, ID: "t2", Title: "records_list", Text: "{}"})
			c.Req.OnEvent(provider.Event{Kind: provider.EventMessage, Text: "Weighing the shops"})
			c.Req.OnEvent(provider.Event{Kind: provider.EventTool, ID: "t3", Title: "Bash", Text: "{}"})
			<-ctx.Done()
			return provider.Result{}
		}
		return provider.Result{Text: "Put it into groceries."}
	}))

	e.Must("deck.theme_save", map[string]any{"name": "ringed", "text": `{"version": 1, "title": {"en": "Ringed"}, "mood": "flat",
		"css": ".field:focus { box-shadow: 0 0 0 3px color-mix(in srgb, var(--accent) 22%, transparent); }"}`}, nil)
	e.Must("deck.theme_use", map[string]any{"name": "ringed"}, nil)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/deck/cockpit")
	b.until("the cockpit", `document.querySelector('[data-chat-toggle]')`)
	b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	b.until("the chat", `document.querySelector('[data-chat-input]')`)

	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.locator('[data-chat-input]').click(); await page.keyboard.type('a'); }`})
	b.until("the field in focus without a ring", `(() => { const i = document.querySelector('[data-chat-input]'); const st = getComputedStyle(i);
		return document.activeElement === i && st.boxShadow === 'none' && st.outlineStyle === 'none' })()`)
	b.shot("input-focus-pc")
	b.eval(pasteFiles)
	b.until("the pasted picture and file over the field", `document.querySelector('[data-attached-picture] img')?.naturalWidth === 16 &&
		document.querySelector('[data-attached-file]')?.textContent.includes('list.txt') && document.querySelector('[data-chat-input]').value === 'a'`)
	b.eval(`(() => { const dt = new DataTransfer(); dt.setData('text/html', '<table><tr><td>1</td></tr></table>'); dt.setData('text/plain', '1');
		dt.items.add(new File(['x'], 'cells.png', { type: 'image/png' }));
		document.querySelector('[data-chat-input]').dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true })); return '' })()`)
	b.eval(`(() => { const dt = new DataTransfer(); dt.items.add(new File(['eggs'], 'dropped.txt', { type: 'text/plain' }));
		document.querySelector('[data-composer]').dispatchEvent(new DragEvent('drop', { dataTransfer: dt, bubbles: true, cancelable: true })); return '' })()`)
	b.until("the dropped file beside them, a copy of cells from an app kept as its text", `[...document.querySelectorAll('[data-attached-file]')].some((f) => f.textContent.includes('dropped.txt')) &&
		document.querySelectorAll('[data-attached] > *').length === 3`)
	b.shot("input-paste-pc")
	b.type_(`document.querySelector('[data-chat-input]')`, "we are out of milk")
	b.eval(`(document.querySelector('[data-chat-send]').click(), '')`)
	b.until("the reply", `[...document.querySelectorAll('[data-message="master"]')].some((m) => m.innerText.includes('groceries'))`)
	ms := e.ChatMessages(1)
	var names []string
	for _, f := range ms[0].Files {
		names = append(names, f.Name)
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"dropped.txt", "image.png", "list.txt"}) {
		t.Fatalf("the pasted and dropped files went with the message: %v", names)
	}
	// A file of the message is a badge of the smallest control step, as high as an xs control.
	b.until("the files of the message as badges", `document.querySelectorAll('[data-message="owner"] [data-file-badge]').length === 3`)
	if got := b.eval(`(() => { const box = document.body.appendChild(document.createElement('div')); box.style.height = 'var(--deck-control-xs)';
		const xs = box.getBoundingClientRect().height; box.remove();
		return [...document.querySelectorAll('[data-message="owner"] [data-file-badge]')].map((x) => Math.abs(x.getBoundingClientRect().height - xs) < 0.75 ? 'ok' : x.getBoundingClientRect().height + ' not ' + xs).join() })()`); got != "ok,ok,ok" {
		t.Fatalf("a file badge stands at the xs control height: %s", got)
	}

	hover := func(sel string) {
		b.call("browser_run_code_unsafe", map[string]any{"code": fmt.Sprintf(`async (page) => { await page.locator(%q).last().hover(); }`, sel)})
	}
	tools := func(sel string) string {
		return fmt.Sprintf(`[...document.querySelectorAll(%q)].pop()?.querySelector(':scope > [data-line-tools]')`, sel)
	}
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.mouse.move(5, 890); }`})
	b.until("how a message went hidden without hover", `getComputedStyle(`+tools(`[data-message="master"]`)+`).opacity === '0'`)
	hover(`[data-message="master"]`)
	b.until("the mark of the model, the time it took and when, on hover", `(() => { const m = `+tools(`[data-message="master"]`)+`; return getComputedStyle(m).opacity === '1' &&
		m.querySelector('[data-work-meta] [data-model-mark="fake"]') && /\d{1,2}:\d\d/.test(m.querySelector('[data-work-meta]').innerText) })()`)
	b.shot("input-hover-pc")
	hover(`[data-message="owner"]`)
	b.until("when the owner wrote it, on hover", `(() => { const m = `+tools(`[data-message="owner"]`)+`; return getComputedStyle(m).opacity === '1' &&
		/^\d{1,2}:\d\d/.test(m.innerText) })()`)
	b.shot("input-hover-owner-pc")

	b.type_(`document.querySelector('[data-chat-input]')`, "think long about it")
	b.eval(`(document.querySelector('[data-chat-send]').click(), '')`)
	b.until("the turn in one line: what it does, a timer, the model and Stop, its steps folded", oneLineTurn)
	b.shot("input-turn-pc")
	b.eval(`(document.querySelector('[data-turn-fold]').click(), '')`)
	b.until("one line a call under the line, as wide as it and not moved right", openedTurn)
	b.shot("input-turn-open-pc")
	b.eval(`(document.querySelector('[data-turn-fold]').click(), '')`)
	b.until("the turn folded again", `!document.querySelector('[data-turn-open]') && document.querySelector('[data-turn-fold]').getAttribute('aria-expanded') === 'false'`)

	b.call("browser_resize", map[string]any{"width": 390, "height": 844})
	b.until("the chat on the phone", `document.querySelector('[data-chat-input]')?.getBoundingClientRect().width > 300 && document.querySelector('[data-turn="running"]')`)
	b.until("the turn in one line on the phone", oneLineTurn)
	b.shot("input-turn-phone")
	b.eval(`(document.querySelector('[data-turn-fold]').click(), '')`)
	b.until("one line a call on the phone, not moved right", openedTurn)
	b.shot("input-turn-open-phone")
	b.eval(`(document.querySelector('[data-turn-fold]').click(), '')`)
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.mouse.move(5, 5); }`})
	b.eval(`([...document.querySelectorAll('[data-message="owner"] [data-bubble]')][0].click(), '')`)
	b.until("on a phone a press shows when the message was written", `(() => { const m = document.querySelector('[data-message="owner"]');
		return m.dataset.shown !== undefined && getComputedStyle(m.querySelector(':scope > [data-line-tools]')).opacity === '1' })()`)
	b.shot("input-press-phone")
}

// pasteFiles pastes a picture and a text file into the chat input as a paste from the clipboard does.
const pasteFiles = `(() => { const i = document.querySelector('[data-chat-input]'); const c = document.createElement('canvas'); c.width = c.height = 16;
	const g = c.getContext('2d'); g.fillStyle = '#c33'; g.fillRect(0, 0, 16, 16);
	const bin = atob(c.toDataURL('image/png').split(',')[1]); const bytes = Uint8Array.from(bin, (x) => x.charCodeAt(0));
	const dt = new DataTransfer(); dt.items.add(new File([bytes], 'image.png', { type: 'image/png' })); dt.items.add(new File(['milk, oats'], 'list.txt', { type: 'text/plain' }));
	i.focus(); i.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true })); return '' })()`

// oneLineTurn holds when the running turn is one line of Deki, what it does, the timer, the model, the fold and
// Stop, with nothing under it.
const oneLineTurn = `(() => { const t = document.querySelector('[data-turn="running"]'); const h = t?.querySelector('[data-turn-head]'); if (!h) return false;
	const r = h.getBoundingClientRect(); const parts = ['[data-pose]', '[data-turn-now]', '[data-turn-timer]', '[data-turn-model]', '[data-verb="stop"]'].map((q) => h.querySelector(q));
	return parts.every((p) => p && p.getBoundingClientRect().width > 0 && p.getBoundingClientRect().top >= r.top - 1 && p.getBoundingClientRect().bottom <= r.bottom + 1) &&
		r.height <= 46 && h.querySelector('[data-turn-now]').innerText === 'runs a command' && h.querySelector('[data-turn-model]').dataset.turnModel === 'fake' &&
		h.querySelector('[data-turn-model] [data-logo], [data-turn-model] [data-logo-letter]') &&
		h.querySelector('[data-turn-fold]').getAttribute('aria-expanded') === 'false' && !t.querySelector('[data-turn-step]') && !t.querySelector('[data-turn-open]') &&
		t.getBoundingClientRect().height < r.height + 2 })()`

// openedTurn holds when the turn shows its two calls under its line, one line each and no list of steps, starting at
// most a few pixels right of the line and ending within it.
const openedTurn = `(() => { const t = document.querySelector('[data-turn="running"]'); const h = t?.querySelector('[data-turn-head]'); const body = t?.querySelector('[data-turn-open]');
	if (!body) return false; const r = h.getBoundingClientRect();
	const inner = [...body.querySelectorAll('[data-turn-line]')];
	return h.querySelector('[data-turn-fold]').getAttribute('aria-expanded') === 'true' && !body.querySelector('[data-turn-step]') && inner.length === 2 && inner.some((l) => l.innerText.includes('records_list')) &&
		[body, ...body.querySelectorAll('*')].every((x) => { const q = x.getBoundingClientRect(); return q.width === 0 || (q.left >= r.left - 1 && q.right <= r.right + 1) }) &&
		inner.every((l) => l.getBoundingClientRect().left - r.left <= 20) })()`

// TestRealBrowserChatStaysOnTheLastReply: the feed of the master opens, reloads and grows at its last reply:
// DECK_REAL_BROWSER=1 go test ./tests/scenarios/browser -run TestRealBrowserChatStaysOnTheLastReply -v.
func TestRealBrowserChatStaysOnTheLastReply(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Result{Text: "## Done\n\n" + strings.Repeat("A long line of the reply that takes room in the feed. ", 12)}
	}))

	e.Must("deck.project_create", map[string]any{"name": "groceries", "prompt": "# Groceries: the shopping list.\n"}, nil)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 800})
	b.Open(e, "#/deck/cockpit")
	b.until("the cockpit", `document.querySelector('[data-chat-toggle]')`)
	b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	b.until("the chat", `document.querySelector('[data-chat-input]')`)
	for i := range 6 {
		b.type_(`document.querySelector('[data-chat-input]')`, "message "+string(rune('a'+i)))
		b.eval(`(document.querySelector('[data-chat-send]').click(), '')`)
		b.until("the reply", `document.querySelectorAll('[data-message="master"]').length === `+string(rune('1'+i)))
	}
	bottom := `(() => { const v = document.querySelector('[data-feed] .mantine-ScrollArea-viewport') || document.querySelector('[data-feed]');
		return v.scrollHeight > v.clientHeight + 100 && v.scrollHeight - v.scrollTop - v.clientHeight < 8 })()`
	b.until("the feed at its last reply", bottom)
	e.Must("deck.project_create", map[string]any{"name": "other", "prompt": "# Other.\n"}, nil)
	b.until("the feed at its last reply after an event", bottom)
	b.open(b.base + "/#/p/groceries/board")
	b.until("the feed at its last reply after a move", bottom)
	b.eval(`(location.reload(), '')`)
	b.until("the chat after a reload", `document.querySelectorAll('[data-message="master"]').length === 6`)
	b.until("the feed at its last reply after a reload", bottom)
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { const box = await page.locator('[data-feed]').boundingBox();
		await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2); await page.mouse.wheel(0, -5000); }`})
	b.until("the owner up in the feed", `document.querySelector('[data-feed] .mantine-ScrollArea-viewport').scrollTop < 100`)
	b.type_(`document.querySelector('[data-chat-input]')`, "one more")
	b.eval(`(document.querySelector('[data-chat-send]').click(), '')`)
	b.until("the feed at the reply to a message the owner sent from above", `document.querySelectorAll('[data-message="master"]').length === 7 && `+bottom)
}

// TestRealBrowserTheChatIsLight: no module filter, a model as its mark, a paid one signed, one line a call, started
// processes folded: DECK_REAL_BROWSER=1 go test ./tests/scenarios/browser -run TestRealBrowserTheChatIsLight -v. spec: MST-008
func TestRealBrowserTheChatIsLight(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	f := harness.NewACP(t)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch {
		case c.Command() == "work":
			<-ctx.Done()
			return provider.Result{}
		case strings.Contains(c.Req.Prompt, "start two works"):
			var in struct{ Topic int64 }
			if m := harness.InputOf.FindStringSubmatch(c.Req.Prompt); m != nil {
				_ = json.Unmarshal([]byte(m[1]), &in)
			}
			c.Req.OnEvent(provider.Event{Kind: provider.EventTool, ID: "t1", Title: "records_list", Text: "{}"})
			c.Req.OnEvent(provider.Event{Kind: provider.EventToolUpdate, ID: "t1", Status: "completed"})
			for _, task := range []string{"first", "second"} {
				if out, bad := c.Tool(ctx, "master__work", map[string]any{"task": task, "topic": in.Topic}); bad {
					return provider.Result{Text: "refused: " + out}
				}
			}
			<-ctx.Done()
			return provider.Result{}
		}
		return provider.Result{Text: "ok"}
	}), harness.WithConfig(func(c *app.Config) { c.ACPBinaries = map[string]string{"goose": filepath.Join(f.Dir, "goose")} }))
	// Two agent models of a connection, one priced and one on a subscription, without a self-check of their agent.
	e.SQL(`INSERT INTO connection (workspace_id, name, url) VALUES (1, 'cloud', 'https://api.example/v1');
		INSERT INTO model (workspace_id, connection_id, name, model, agent, input_usd, output_usd) SELECT 1, id, 'priced', 'gpt-5', 'goose', 1, 4 FROM connection WHERE name = 'cloud';
		INSERT INTO model (workspace_id, connection_id, name, model, agent, input_usd, subscription) SELECT 1, id, 'monthly', 'glm-5', 'goose', 1, 1 FROM connection WHERE name = 'cloud'`)
	e.Project("web", harness.WebNotes)
	e.MasterSaid(e.Say(0, "about web", map[string]any{"screen": `{"project":"web","screen":"main"}`}), 1)
	e.MasterSaid(e.Say(0, "about master", map[string]any{"screen": `{"project":"master","screen":"documents"}`}), 1)
	e.MasterSaid(e.Say(0, "about nothing"), 1)

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/p/web/main")
	b.until("the chat button", `document.querySelector('[data-chat-toggle]')`)
	b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	b.until("the bar of the chat without a module filter", `document.querySelector('[data-topics]') && document.querySelector('[data-new-topic]') && document.querySelector('[data-topic-model]') && !document.querySelector('[data-topic-project]')`)
	options := `(() => { document.querySelector('[data-topics]').click(); const id = document.querySelector('[data-topics]').getAttribute('aria-controls');
		const box = id && document.getElementById(id); return [...(box || document).querySelectorAll('[role=option]')].map((o) => (o.querySelector('[data-topic-title]') || o).innerText.trim()).join('|') })()`
	b.until("every topic on a module's screen, newest first", options+` === 'about nothing|about master|about web'`)
	b.eval(`([...document.querySelectorAll('[role=option]')].find((o) => (o.querySelector('[data-topic-title]') || o).innerText.trim() === 'about web').click(), '')`)
	b.until("the topic picked", `document.querySelector('[data-topics]').value === 'about web'`)
	b.until("the open topic first", options+` === 'about web|about nothing|about master'`)
	b.eval(`(document.body.click(), '')`)

	b.until("the model of the topic, the master's own, as its mark alone", `(() => { const m = document.querySelector('[data-topic-model]'); return m?.dataset.topicModel === 'fake' && m.dataset.own === undefined
		&& m.querySelector('[data-logo], [data-logo-letter]') && !m.innerText.includes('fake') && !m.querySelector('[data-paid]') })()`)
	b.eval(`(document.querySelector('[data-topic-model]').click(), '')`)
	b.until("the models to pick, only the priced one with the paid sign", `document.querySelector('[data-topic-models] [data-model="priced"] [data-paid]')
		&& document.querySelector('[data-topic-models] [data-model="monthly"]') && !document.querySelector('[data-topic-models] [data-model="monthly"] [data-paid]')
		&& !document.querySelector('[data-topic-models] [data-model="quiet"] [data-paid]')`)
	b.shot("light-models")
	b.eval(`(document.querySelector('[data-topic-models] [data-model="quiet"]').click(), '')`)
	b.until("the topic keeps the model picked", `document.querySelector('[data-topic-model]').dataset.own !== undefined`)
	// quiet only says ok: the turns below go back to the master's own model.
	b.eval(`(document.querySelector('[data-topic-model]').click(), '')`)
	b.until("the models to pick again", `document.querySelector('[data-topic-models] [data-model=""]')`)
	b.eval(`(document.querySelector('[data-topic-models] [data-model=""]').click(), '')`)
	b.until("the topic back on the master's own model", `document.querySelector('[data-topic-model]').dataset.own === undefined`)

	b.type_(`document.querySelector('[data-chat-input]')`, "remember this line")
	b.eval(`(document.querySelector('[data-chat-send]').click(), '')`)
	b.until("the input empty after sending", `document.querySelector('[data-chat-input]').value === ''`)
	key := func(k string) {
		b.eval(`(document.querySelector('[data-chat-input]').dispatchEvent(new KeyboardEvent('keydown', { key: '` + k + `', bubbles: true })), '')`)
	}
	key("ArrowUp")
	b.until("arrow up brings back the message sent", `document.querySelector('[data-chat-input]').value === 'remember this line'`)
	key("ArrowDown")
	b.until("arrow down goes back to an empty input", `document.querySelector('[data-chat-input]').value === ''`)

	b.type_(`document.querySelector('[data-chat-input]')`, "start two works")
	b.eval(`(document.querySelector('[data-chat-send]').click(), '')`)
	b.until("the work strip folded in one line of how many", `(() => { const w = document.querySelector('[data-chat-work]'); return w?.dataset.chatWork === '2' && !w.querySelector('[data-chat-work-pill]') })()`)
	b.eval(`(document.querySelector('[data-chat-work-fold]').click(), '')`)
	b.until("the work strip opened into a pill each", `document.querySelectorAll('[data-chat-work] [data-chat-work-pill]').length === 2`)
	b.until("the turn with its model's mark", `document.querySelector('[data-turn="running"] [data-turn-model] [data-model-mark]')`)
	b.eval(`(document.querySelector('[data-turn-fold]').click(), '')`)
	b.until("one line a call, none for deck's inner calls, and the processes only in the work strip", `(() => { const body = document.querySelector('[data-turn-open]'); if (!body) return false;
		const calls = [...body.querySelectorAll('[data-turn-line]')];
		return calls.some((l) => l.innerText.includes('records_list')) && calls.filter((l) => l.innerText.includes('records_list')).length === 1 && !body.querySelector('[data-turn-step]')
			&& !document.querySelector('[data-turn-processes], [data-work]') && document.querySelectorAll('[data-chat-work] [data-chat-work-pill]').length === 2 })()`)
	b.shot("light-turn")
	b.eval(`(document.querySelector('[data-turn] [data-verb="stop"]').click(), '')`)
	b.until("the turn stopped", `!document.querySelector('[data-turn="running"]')`)

	b.eval(`(document.querySelector('[data-new-topic]').click(), '')`)
	b.until("a new topic", `document.querySelector('[data-topics]').value === ''`)
	b.eval(`(document.querySelector('[data-topic-model]').click(), '')`)
	b.until("the models of a new topic", `document.querySelector('[data-topic-models] [data-model="priced"]')`)
	b.eval(`(document.querySelector('[data-topic-models] [data-model="priced"]').click(), '')`)
	b.until("the paid model wears its sign by its mark in the bar", `document.querySelector('[data-topic-model="priced"] [data-paid]')`)
	b.shot("light-paid")
}

// TestRealBrowserAWorkToldInItsTopic: a failed work goes on by its button; then one block tells the long result whole,
// its table seen without "Show all", a small "Open the process", on a computer and a phone. spec: MST-029
func TestRealBrowserAWorkToldInItsTopic(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	long := strings.Repeat("Шаг сделан, одна фраза — одно дело. ", 90) +
		"\n\n| Модуль | Состояние | Что дальше |\n| --- | --- | --- |\n| Заметки | готов | завести |\n| Календарь | ждёт ключ | спросить |\n\nЧто заводить первым?"
	var from atomic.Int64
	var works atomic.Int32
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch {
		case strings.Contains(c.Req.Prompt, "go on where you stopped"):
			return provider.Result{Text: long}
		case c.Command() != "work":
			return harness.HandOver(ctx, c, &from)
		case works.Add(1) == 1:
			return provider.Fail(fault.TaskFailed, "the site is down")
		}
		return provider.Result{Text: "a second fresh run"}
	}))

	e.Must("deck.setting_set", map[string]any{"name": "language", "value": "ru"}, nil)
	e.Project("plain", harness.PlainManifest)
	topic := e.Say(0, "сделай")
	e.Told(topic, "error", "ru")
	b := Open(t)
	open := func(phone bool) {
		if phone {
			b.call("browser_resize", map[string]any{"width": 390, "height": 844})
		} else {
			b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
		}
		b.Open(e, "#/deck/cockpit")
		b.until("the cockpit or its chat", `document.querySelector('[data-chat-toggle], [data-told]')`)
		time.Sleep(500 * time.Millisecond)
		b.eval(`(document.querySelector('[data-told]')?.offsetParent || document.querySelector('[data-chat-toggle]').click(), '')`)
	}
	for _, phone := range []bool{false, true} {
		open(phone)
		b.until("the failed work with its button that goes on", `[...document.querySelectorAll('[data-told="error"] button')].some((x) => x.innerText.trim() === 'Продолжить')`)
		b.shot("told-failed-" + map[bool]string{false: "computer", true: "phone"}[phone])
	}
	b.eval(`([...document.querySelectorAll('[data-told="error"] button')].find((x) => x.innerText.trim() === 'Продолжить').click(), '')`)
	for _, phone := range []bool{true, false} {
		if !phone {
			open(phone)
		}
		look := map[bool]string{false: "computer", true: "phone"}[phone]
		b.until("the whole result", `document.querySelector('[data-told="done"] [data-told-result]')?.innerText.includes('Что заводить первым?')`)
		if got := b.eval(`(() => { const r = document.querySelector('[data-told="done"] [data-told-result]'), t = r.querySelector('table'),
			o = [...document.querySelectorAll('[data-told="done"] button')].find((x) => x.innerText.trim() === 'Открыть процесс'),
			tr = t && t.getBoundingClientRect(), ob = o && o.getBoundingClientRect();
			if (document.querySelectorAll('[data-told]').length !== 1) return 'blocks of the work: ' + document.querySelectorAll('[data-told]').length;
			if ([...document.querySelectorAll('[data-told] button')].some((x) => x.innerText.trim() === 'Показать всё')) return 'folded behind Show all';
			if (r.getBoundingClientRect().height < 600) return 'cut in height: ' + r.getBoundingClientRect().height;
			if (!t || !t.innerText.includes('ждёт ключ') || tr.width < 120 || tr.height < 40) return 'no readable table';
			if (!o || ob.height > 32) return 'no small Open the process';
			return 'whole' })()`); got != "whole" {
			t.Fatalf("a long result on a %s is one block, whole, its table readable, a small Open the process: %s", look, got)
		}
		b.shot("told-whole-" + look)
		if !phone {
			break
		}
	}
	if works.Load() != 1 {
		t.Fatalf("the work went on in its session, not afresh: %d fresh runs", works.Load())
	}
}

// TestRealBrowserChatOpensAnAttachedPicture: a picture attached to a message opens on a press in the viewer of files,
// whole, from the address the server gives.
func TestRealBrowserChatOpensAnAttachedPicture(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result { return provider.Result{Text: "Seen."} }))
	id := e.Upload("master", "shot.png", "image/png", harness.Solid(color.RGBA{R: 200, G: 40, B: 90, A: 255}))
	e.MasterSaid(e.Say(0, "look at this", map[string]any{"files": []string{fmt.Sprint(id)}}), 1)
	e.App.Files.Thumbs(context.Background())

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/deck/cockpit")
	b.until("the cockpit", `document.querySelector('[data-chat-toggle]')`)
	b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	b.until("the picture in the message", `document.querySelector('[data-message="owner"] [data-attached] img[data-thumb="image"]')`)
	b.eval(`(document.querySelector('[data-message="owner"] [data-attached]').click(), '')`)
	b.until("the picture whole in the viewer", `(() => { const i = document.querySelector('[data-lightbox] img[data-media-full]');
		return i && i.complete && i.naturalWidth === 640 && document.querySelector('[data-lightbox]').innerText.includes('shot.png') })()`)
	if got := b.eval(fmt.Sprintf(`performance.getEntriesByType('resource').some((r) => new URL(r.name).pathname === %q)`, fmt.Sprintf("/api/files/%d", id))); got != "true" {
		t.Fatalf("the viewer reads the picture at the address the server gives: %s", got)
	}
	b.shot("chat-picture")
	if b.eval(`document.querySelector('[data-message="owner"]').hasAttribute('data-shown')`) == "true" {
		t.Fatal("a press on the picture opens it, not the details of the message")
	}
	b.call("browser_press_key", map[string]any{"key": "Escape"})
	b.until("the viewer closed", `!document.querySelector('[data-lightbox] img')`)
}

// TestRealBrowserTopicMarkExplainsOnTap: on a phone a tap on the mark of a topic whose replies read text from outside
// shows where that text came from.
func TestRealBrowserTopicMarkExplainsOnTap(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	page := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { _, _ = w.Write([]byte("<p>news</p>")) })
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() == "read" {
			text, _ := c.Tool(ctx, "web_fetch", map[string]any{"url": page.URL + "/news"})
			c.Tool(ctx, "record_upsert", map[string]any{"collection": "ideas", "records": harness.Jsonl(map[string]any{"title": text, "score": 1})})
			return provider.Result{Structured: []byte(`{"n": 1}`)}
		}
		c.Tool(ctx, "records_list", map[string]any{"project": "pages", "collection": "ideas"})
		return provider.Result{Text: "read it"}
	}))
	e.Project("pages", harness.Manifest(`{
  "rights": [{"right": "network", "what": ["127.0.0.1"], "why": "reads the pages it keeps"}],
  "collections": [{"name": "ideas", "description": "Short ideas", "key": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}, "score": {"type": "integer"}}, "required": ["title", "score"]}}],
  "commands": [`+harness.AgentCommand("read", `{"type": "object", "properties": {}}`)+`]}`))
	e.WaitState(e.Start("pages", "read", nil), "done")
	e.MasterSaid(e.Say(0, "what is in pages?"), 1)
	var ts []struct{ Read string }
	e.ChatTopics(false, &ts)
	if len(ts) != 1 || ts[0].Read == "" {
		t.Fatalf("the replies of the topic read text from outside: %+v", ts)
	}
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 390, "height": 844})
	b.Open(e, "#/deck/cockpit")
	b.until("Deki in the dock", `document.querySelector('[data-dock-deki]')`)
	b.eval(`(document.querySelector('[data-dock-deki]').click(), '')`)
	b.until("the mark of the topic", `document.querySelector('[data-topic-read]')?.getBoundingClientRect().width > 0`)
	b.eval(`(() => { const m = document.querySelector('[data-topic-read]'); const at = { bubbles: true, pointerType: 'touch', isPrimary: true };
		for (const k of ['pointerover', 'pointerenter', 'pointerdown']) m.dispatchEvent(new PointerEvent(k, at));
		for (const k of ['pointerup', 'pointerout', 'pointerleave']) m.dispatchEvent(new PointerEvent(k, at));
		m.click(); return '' })()`)
	b.until("a tap on the mark says where the text came from", `[...document.querySelectorAll('[role=dialog], [role=tooltip], [data-topic-read-why]')].some((d) => d.getBoundingClientRect().width > 0 && d.innerText.includes('read text from outside'))`)
	b.shot("topic-read-tap-390")
}

// TestRealBrowserChatRepliesWithAQuote: a fragment picked in a reply is quoted, sent and shown above the message, and a
// press on the quote scrolls to the original and marks it. spec: MST-030
func TestRealBrowserChatRepliesWithAQuote(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	filler := strings.Repeat("A long line of the reply that takes room in the feed. ", 14)
	var n atomic.Int32
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if n.Add(1) == 1 {
			return provider.Result{Text: "First a plan.\n\nThen **pick this** part of it, and more.\n\n" + filler}
		}
		return provider.Result{Text: filler}
	}))
	topic := e.Say(0, "tell me a plan")
	original := e.MasterSaid(topic, 1)[0]
	for i := range 4 {
		e.Say(topic, fmt.Sprintf("and then %d?", i))
		e.MasterSaid(topic, i+2)
	}

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 800})
	b.Open(e, "#/deck/cockpit")
	b.until("the cockpit", `document.querySelector('[data-chat-toggle]')`)
	b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	b.until("the original in the feed", fmt.Sprintf(`document.querySelector('[data-message-id="%d"] strong')`, original.ID))
	b.eval(fmt.Sprintf(`(() => { const s = document.querySelector('[data-message-id="%d"] strong'); s.scrollIntoView({ block: 'center' });
		const r = document.createRange(); r.setStart(s.firstChild, 0); r.setEnd(s.nextSibling, ' part of it'.length);
		getSelection().removeAllRanges(); getSelection().addRange(r); return '' })()`, original.ID))
	b.until("Reply under the selection", `document.querySelector('[data-reply-picked]')?.getBoundingClientRect().width > 0`)
	b.shot("quote-picked")
	b.eval(`(document.querySelector('[data-reply-picked]').click(), '')`)
	b.until("the fragment quoted over the input", fmt.Sprintf(`(() => { const q = document.querySelector('[data-quoting="%d"] [data-quoting-text]');
		return q && q.innerText.includes('pick this') && q.innerText.includes('part of it') && !q.innerText.includes('First a plan') })()`, original.ID))
	b.type_(`document.querySelector('[data-chat-input]')`, "Why this part?")
	b.eval(`(document.querySelector('[data-chat-send]').click(), '')`)
	b.until("the quote gone from the input once sent", `!document.querySelector('[data-quoting]') && document.querySelector('[data-chat-input]').value === ''`)
	sent := fmt.Sprintf(`[...document.querySelectorAll('[data-message="owner"]')].find((m) => m.innerText.includes('Why this part?'))?.querySelector('[data-quote="%d"]')`, original.ID)
	b.until("the quote over the sent message", sent+`?.innerText.includes('part of it')`)
	b.shot("quote-sent")

	var view struct {
		Messages []struct {
			Text  string `json:"text"`
			Quote *struct {
				Message int64  `json:"message"`
				Text    string `json:"text"`
			} `json:"quote"`
		} `json:"messages"`
	}
	e.ChatRead(map[string]any{"topic": fmt.Sprint(topic)}, &view)
	quoted := ""
	for _, m := range view.Messages {
		if m.Text == "Why this part?" && m.Quote != nil && m.Quote.Message == original.ID {
			quoted = m.Quote.Text
		}
	}
	if !strings.Contains(quoted, "pick this") || !strings.Contains(quoted, "part of it") || strings.Contains(quoted, "First a plan") {
		t.Fatalf("the message keeps the fragment picked, not the whole reply: %q", quoted)
	}

	inView := fmt.Sprintf(`(() => { const o = document.querySelector('[data-message-id="%d"]').getBoundingClientRect(), v = document.querySelector('[data-feed]').getBoundingClientRect();
		return o.bottom > v.top && o.top < v.bottom })()`, original.ID)
	b.until("the feed at the last message, the original out of view", `document.querySelectorAll('[data-message="master"]').length === 6 && !`+inView)
	b.eval(`(` + sent + `.click(), '')`)
	b.until("the original scrolled to and marked", fmt.Sprintf(`document.querySelector('[data-message-id="%d"]').hasAttribute('data-marked') && `, original.ID)+inView)
	b.shot("quote-original")
	b.until("the mark gone once its animation ends", fmt.Sprintf(`!document.querySelector('[data-message-id="%d"]').hasAttribute('data-marked')`, original.ID))

	// With the look's motion off the press scrolls the feed at once, no glide. spec: QUA-018
	b.eval(`(localStorage.setItem('deck-look', JSON.stringify({ ...JSON.parse(localStorage.getItem('deck-look') ?? '{}'), motion: false })), location.reload(), '')`)
	b.until("the cockpit held still", `document.documentElement.dataset.deckMotion === 'off' && document.querySelector('[data-chat-toggle]')`)
	if b.eval(`String(!!document.querySelector('[data-feed]'))`) != "true" {
		b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	}
	b.until("the feed at the last message again", `document.querySelectorAll('[data-message="master"]').length === 6 && !`+inView+` && `+sent)
	jumped := fmt.Sprintf(`(() => { let f = document.querySelector('[data-message-id="%d"]').parentElement;
		while (f && !(f.scrollHeight > f.clientHeight && /auto|scroll/.test(getComputedStyle(f).overflowY))) f = f.parentElement;
		const before = f.scrollTop; %s.click(); return String(f.scrollTop !== before) })()`, original.ID, sent)
	if got := b.eval(jumped); got != "true" {
		t.Fatalf("with the look's motion off a quote's press scrolls at once: %s", got)
	}
	b.until("the original in view", inView)
}

// TestRealBrowserTheTurnSaysWhatItDoes: the running turn shows the server's words of what it does now, Deki in the
// pose of its kind, and a broken one's retry names the other provider as the main button.
func TestRealBrowserTheTurnSaysWhatItDoes(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	next := make(chan struct{})
	main := &harness.Fake{Script: func(ctx context.Context, c *harness.Call) provider.Result {
		calls := []struct{ id, title string }{{"t1", "document_get"}, {"t2", "web_search"}, {"t3", "Write"}}
		for i, call := range calls {
			if i > 0 {
				c.Req.OnEvent(provider.Event{Kind: provider.EventToolUpdate, ID: calls[i-1].id, Status: "completed"})
			}
			c.Req.OnEvent(provider.Event{Kind: provider.EventTool, ID: call.id, Title: call.title, Text: "{}"})
			select {
			case <-next:
			case <-ctx.Done():
				return provider.Fail(fault.TaskFailed, "stopped")
			}
		}
		return provider.Fail(fault.TaskFailed, "it broke")
	}}
	other := &harness.Fake{ProviderName: "other", Script: func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Result{Text: "Done on other."}
	}}
	e := harness.New(t, harness.WithProvider(main, other))
	e.Must("deck.assignment_set", map[string]any{"role": "agent", "project": "master", "command": "reply", "models": []string{"fake", "other"}}, nil)

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/deck/cockpit")
	b.until("the cockpit or its chat", `document.querySelector('[data-chat-toggle], [data-chat-input]')`)
	b.eval(`(document.querySelector('[data-chat-input]')?.offsetParent || document.querySelector('[data-chat-toggle]').click(), '')`)
	b.until("the chat input", `document.querySelector('[data-chat-input]')?.offsetParent`)
	b.type_(`document.querySelector('[data-chat-input]')`, "find and write it down")
	b.eval(`(document.querySelector('[data-chat-send]').click(), '')`)
	for _, want := range []struct{ act, text, pose string }{
		{"read", "calls «Get document»", "working"}, {"search", "searches the web", "working"}, {"write", "writes a file", "working"},
	} {
		b.until("the turn says it "+want.act+"s, Deki in its pose", fmt.Sprintf(`(() => { const h = document.querySelector('[data-turn="running"] [data-turn-head]');
			const n = h?.querySelector('[data-turn-now]'); return n?.dataset.act === %q && n.innerText === %q && h.querySelector('[data-pose]')?.dataset.pose === %q })()`,
			want.act, want.text, want.pose))
		b.shot("turn-" + want.act)
		next <- struct{}{}
	}
	b.until("the broken turn's retry names the other provider, the main button", `[...document.querySelectorAll('[data-reply-cut] [data-verb="retry"]')].some((x) => x.innerText.trim() === 'Answer on other' && x.dataset.variant === 'filled')`)
	b.shot("turn-broken")
}

// TestRealBrowserTheChatSlidesSmoothly: the chat slides in and out by transform, the column taking its width once, with
// no animation frame over 50 ms; a whole-width chat shows the screen under its slide out. spec: QUA-018
func TestRealBrowserTheChatSlidesSmoothly(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	for _, name := range []string{"alpha", "beta", "gamma", "delta", "omega"} {
		e.Project(name, harness.PlainManifest)
	}
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/")
	b.until("the cards and Deki in the dock", `document.querySelector('[data-dock-deki]') && document.querySelectorAll('[data-apps] [data-cell]').length === 5`)
	idle := `[...document.querySelectorAll('aside, [data-dock]')].every((a) => a.getAnimations({ subtree: true }).length === 0)`
	b.eval(`(document.querySelector('[data-chat-close]')?.click(), '')`)
	b.until("the chat closed", `!document.querySelector('[data-chat-panel]') && `+idle)
	// The first open mounts the chat; the sampled slides are those of a chat drawn once.
	b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	b.until("the chat open once", `document.querySelector('[data-chat-panel] [data-composer]') && `+idle)
	b.eval(`(document.querySelector('[data-chat-close]').click(), '')`)
	b.until("the chat closed again", `!document.querySelector('[data-chat-panel]') && `+idle)

	// sample presses the button and gives, for every frame of the slide, the panel's left edge and the column's width,
	// the properties its moves animate and the longest animation frame.
	sample := func(press string) (s struct {
		Lefts, Mains   []int
		Props          []string
		Longest, Work  float64
		Frames, Moving int
		Why            []string
	}) {
		t.Helper()
		out := b.eval(`(async () => {
			const frame = () => new Promise((r) => requestAnimationFrame(() => r()));
			const long = [];
			const o = new PerformanceObserver((l) => { for (const x of l.getEntries()) long.push(x); });
			// work is what the page did in a frame, its scripts and its rendering, not the time it waited on the host.
			const work = (x) => x.scripts.reduce((n, c) => n + c.duration, 0) + (x.renderStart ? x.startTime + x.duration - x.renderStart : 0);
			o.observe({ type: 'long-animation-frame' });
			const lefts = [], mains = [], props = new Set();
			let moving = 0, frames = 0;
			mains.push(Math.round(document.querySelector('[data-main]').getBoundingClientRect().width));
			document.querySelector('` + press + `').click();
			const end = performance.now() + 1500;
			while (performance.now() < end) {
				await frame();
				frames++;
				const p = document.querySelector('aside[data-panel]'), m = document.querySelector('[data-main]');
				const moves = [...(p?.getAnimations() ?? []), ...document.querySelector('[data-dock]').getAnimations()];
				for (const a of moves) for (const k of a.effect.getKeyframes()) for (const n of Object.keys(k)) if (!['offset', 'computedOffset', 'easing', 'composite'].includes(n)) props.add(n);
				if (moves.some((a) => a.playState === 'running')) moving++;
				lefts.push(p?.offsetParent ? Math.round(p.getBoundingClientRect().left) : -1);
				mains.push(Math.round(m.getBoundingClientRect().width));
			}
			await frame();
			o.disconnect();
			return JSON.stringify({ lefts, mains, props: [...props], longest: Math.max(0, ...long.map((x) => x.duration)), work: Math.max(0, ...long.map(work)), frames, moving,
				why: long.filter((x) => x.duration > 50).map((x) => Math.round(x.duration) + ' ms, page ' + Math.round(work(x)) + ': ' + x.scripts.map((c) => c.invoker + ' ' + Math.round(c.duration)).join(', ')) });
		})()`)
		if err := json.Unmarshal([]byte(out), &s); err != nil {
			t.Fatalf("the frames of the slide: %v %s", err, out)
		}
		return s
	}
	// A host that gave the page fewer than 80 of its 90 frames starved it: such a slide is told and sampled again.
	for try := 1; ; try++ {
		starved := false
		for _, step := range []struct{ what, press string }{{"in", "[data-chat-toggle]"}, {"out", "[data-chat-close]"}} {
			s := sample(step.press)
			widths := slices.Compact(slices.Clone(s.Mains))
			lefts := slices.Compact(slices.Clone(s.Lefts))
			t.Logf("slide %s: %d frames, %d moving, longest frame %.0f ms (the page's work %.0f), animated %v, column widths %v, %d panel edges", step.what, s.Frames, s.Moving, s.Longest, s.Work, s.Props, widths, len(lefts))
			if len(widths) != 2 {
				t.Fatalf("the column takes its width once as the chat slides %s: %v", step.what, widths)
			}
			for _, p := range s.Props {
				if p != "transform" && p != "opacity" && p != "clipPath" {
					t.Fatalf("the chat and the dock move %s by transform and clip-path alone: %v", step.what, s.Props)
				}
			}
			if (s.Work > 50 || s.Moving < 8 || len(lefts) < 8) && s.Frames < 80 && try < 3 {
				starved = true
				break
			}
			if s.Work > 50 {
				t.Fatalf("the chat slides %s with no animation frame of the page's work over 50 ms: %.0f ms, %v", step.what, s.Work, s.Why)
			}
			if s.Moving < 8 || len(lefts) < 8 {
				t.Fatalf("the chat slides %s over many frames: %d moving, panel edges %v", step.what, s.Moving, lefts)
			}
		}
		if !starved {
			break
		}
		b.eval(`(document.querySelector('[data-chat-close]')?.click(), '')`)
		b.until("the chat closed for another sample", `!document.querySelector('[data-chat-panel]') && `+idle)
	}
	b.until("the chat closed after its slide", `!document.querySelector('[data-chat-panel]') && `+idle)

	// A chat on the whole width leaves it at once: the screen shows under the slide's first frame.
	b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	b.until("the chat open", `document.querySelector('[data-chat-panel] [data-chat-full]') && `+idle)
	b.eval(`(document.querySelector('[data-chat-panel] [data-chat-full]').click(), '')`)
	b.until("the chat on the whole width", `!document.querySelector('[data-main]').offsetParent`)
	under := b.eval(`(async () => {
		document.querySelector('[data-chat-close]').click();
		await new Promise((r) => requestAnimationFrame(() => r()));
		const p = document.querySelector('aside[data-panel]');
		return [!!document.querySelector('[data-main]').offsetParent, (p?.getAnimations() ?? []).some((a) => a.playState === 'running'), Math.round(p?.getBoundingClientRect().width ?? 0) > 1000].join(' ');
	})()`)
	if under != "true true true" {
		t.Fatalf("a whole-width chat slides out whole over the screen, shown at once (screen, slide, width): %s", under)
	}
	b.until("the whole-width chat closed", `!document.querySelector('[data-chat-panel]') && `+idle)
}
