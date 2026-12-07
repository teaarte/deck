package browser

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"testing"

	"deck2/tests/harness"
)

// dekiDeck is a deck with a module that asks the owner a decision when its script calls, and another module.
func dekiDeck(t *testing.T) *harness.Env {
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.01}, nil)
	e.Project("films", harness.PlainManifest)
	e.Project("picker", harness.ScriptManifest("main", "", `, "screens": [{"name": "main", "title": "Picker", "blocks": [
    {"type": "actions", "title": "Run", "actions": [{"label": "Run", "command": "main", "params": {"method": "deck.models_list", "form": "{}"}}]}]}], "menu": ["main"]`))
	e.SaveScript("picker", "scripts/main.py", harness.DeckCallScript)
	return e
}

// TestRealBrowserDekiAndMotion: Deki rests, waits for what the owner decides, moves a few times, rests and wakes; a
// card grows into its module's screen and back, still with the motion off: DECK_REAL_BROWSER=1, -run this test.
func TestRealBrowserDekiAndMotion(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := dekiDeck(t)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/")
	deki := `document.querySelector('[data-dock-deki] [data-pose]:not([data-leaving])')`
	b.until("no button of the master at the top, Deki in the dock of the desktop", `!document.querySelector('[data-toolbar] [data-chat-toggle]') && document.querySelector('[data-dock] [data-dock-deki]')`)
	b.until("Deki at rest", deki+`?.dataset.pose === 'idle' && `+deki+`.querySelector('img').src.endsWith('/deki/chill.webp')`)

	e.ScriptCall("picker", "deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/qwen"}})
	b.until("Deki pointing at the decision", deki+`?.dataset.pose === 'waiting' && `+deki+`.querySelector('img').src.endsWith('/deki/point.webp')`)
	b.shot("deki-waiting")
	b.until("the motion of the pose playing", deki+`.getAnimations().some((a) => a.playState === 'running')`)
	b.until("the motion of the pose played a few times and rests", deki+`.getAnimations().length === 0`)
	b.eval(`(window.img = ` + deki + `.querySelector('img'), document.querySelector('[data-dock-deki]').dispatchEvent(new PointerEvent('pointerover', { bubbles: true, pointerType: 'mouse' })), '')`)
	b.until("Deki wakes as the pointer comes, the picture staying as it was", deki+`.getAnimations().some((a) => a.playState === 'running') && `+deki+`.querySelector('img') === window.img`)

	b.eval(`(() => { window.moves = []; const go = document.startViewTransition.bind(document);
		document.startViewTransition = (f) => { window.moves.push(document.querySelector('[data-module=picker]')?.style.viewTransitionName
			|| document.querySelector('[data-module-view]')?.style.viewTransitionName || ''); return go(f) }; return '' })()`)
	b.eval(`(document.querySelector('[data-app=picker]').click(), '')`)
	b.until("the module open, Deki in the dock under its screen", `location.hash.startsWith('#/p/picker/') && document.querySelector('[data-module-view]') && document.querySelector('[data-dock-deki] [data-pose]')`)
	b.until("the move over, the screen no longer named for it", `!document.querySelector('[data-module-view]').style.viewTransitionName`)
	b.eval(`(history.back(), '')`)
	b.until("the tiles again", `document.querySelector('[data-app=picker]')`)
	if got := b.eval(`window.moves.join(' ')`); got != "module module" {
		t.Fatalf("the card grows into the screen of its module and back: %q", got)
	}

	b.eval(`(localStorage.setItem('deck-look', JSON.stringify({ motion: false })), '')`)
	b.open(b.base + "/?still=1#/")
	b.until("the tiles without motion", `document.documentElement.dataset.deckMotion === 'off' && document.querySelector('[data-app=picker]')`)
	b.eval(`(() => { window.moves = []; const go = document.startViewTransition.bind(document);
		document.startViewTransition = (f) => { window.moves.push('move'); return go(f) }; return '' })()`)
	b.eval(`(document.querySelector('[data-app=picker]').click(), '')`)
	b.until("the module open", `location.hash.startsWith('#/p/picker/') && document.querySelector('[data-module-view]')`)
	if got := b.eval(`String(window.moves.length) + ' ' + String(!!document.querySelector('[data-dock-deki] [data-still]'))`); got != "0 true" {
		t.Fatalf("no move once the owner turned the motion off: %s", got)
	}
}

// frame is a square PNG of one color.
func frame(c color.RGBA) string {
	img := image.NewRGBA(image.Rect(0, 0, 96, 96))
	draw.Draw(img, img.Bounds(), &image.Uniform{c}, image.Point{}, draw.Src)
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.String()
}

// TestRealBrowserMascotPlaysItsStates: the client plays the frames and the name of the mascot's setting: at rest, then
// waiting for the owner's decision, its face the frame of idle: DECK_REAL_BROWSER=1, -run this test.
func TestRealBrowserMascotPlaysItsStates(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := dekiDeck(t)
	in := map[string]any{"name": "Bat"}
	for i, st := range []string{"idle", "thinking", "working", "waiting", "done", "error"} {
		in[st] = fmt.Sprint(e.Upload("master", st+".png", "image/png", frame(color.RGBA{uint8(40 * i), 90, 160, 255})))
	}
	var m struct{ Frames map[string]string }
	e.Must("deck.mascot_set", in, &m)

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/")
	deki := `document.querySelector('[data-dock-deki] [data-pose]:not([data-leaving])')`
	b.until("the mascot at rest in its own frame, by its name", fmt.Sprintf(deki+`?.dataset.pose === 'idle' && `+deki+`.querySelector('img').src.endsWith(%q)
		&& document.querySelector('[data-dock-deki]').getAttribute('aria-label').includes('Bat')`, m.Frames["idle"]))
	b.shot("mascot-idle")
	e.ScriptCall("picker", "deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/qwen"}})
	b.until("the mascot waiting for the decision in its frame", fmt.Sprintf(deki+`?.dataset.pose === 'waiting' && `+deki+`.querySelector('img').src.endsWith(%q)`, m.Frames["waiting"]))
	b.shot("mascot-waiting")
	b.eval(`(document.querySelector('[data-dock-deki]').click(), '')`)
	b.until("the chat names the master by the mascot's name, its face the frame of idle", fmt.Sprintf(`document.querySelector('[data-chat-panel]')?.innerText.includes('Bat')
		&& document.querySelector('[data-chat-panel] [data-deki=head][data-own] img')?.src.endsWith(%q)`, m.Frames["idle"]))
}
