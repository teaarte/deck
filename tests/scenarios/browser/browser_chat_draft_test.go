package browser

import (
	"strconv"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserAChatButtonLeavesItsPrompt: a chat button with a draft opens a new topic of the chat with its English
// text in the input and sends nothing, so the owner adds words or a picture first. spec: SCR-007
func TestRealBrowserAChatButtonLeavesItsPrompt(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	const draft = "Make my mascot from the picture I attach: keep its pose."
	m := harness.Manifest(`{"commands": [{"name": "tell", "title": "Tell", "description": "Tells the owner.", "result": {"type": "object"},
      "executor": {"type": "agent", "prompt": "Tell."}}],
  "screens": [{"name": "main", "title": "Studio", "blocks": [
      {"type": "actions", "actions": [{"label": "Remake the mascot", "icon": "sparkles", "chat": true, "draft": ` + strconv.Quote(draft) + `}]}]}]}`)
	// A save takes a button that only opens the chat when it carries a draft, and refuses a draft beside a command.
	e.Project("studio", m)
	bad := strings.Replace(m, `"chat": true,`, `"chat": true, "command": "tell",`, 1)
	if code, out := e.Call("deck.manifest_save", map[string]any{"project": "studio", "manifest": bad}); code != 422 || !strings.Contains(string(out), "draft") {
		t.Fatalf("a draft goes only with chat alone: %d %s", code, out)
	}
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/p/studio/main")
	button := `[...document.querySelectorAll('button')].find((x) => x.innerText.includes('Remake the mascot'))`
	b.until("the button", button)
	b.eval(`(() => { window.sent = 0; const f = window.fetch;
  window.fetch = (u, o) => { if (String(u).includes('chat_send')) window.sent++; return f(u, o); }; return '' })()`)
	b.eval(`(` + button + `.click(), '')`)
	input := `document.querySelector('[data-chat-panel] [data-chat-input]')`
	b.until("the chat open with the draft in its input", input+`?.value === `+strconv.Quote(draft))
	if got := b.eval(`[window.sent, document.querySelectorAll('[data-chat-panel] [data-message-id]').length].join(' ')`); got != "0 0" {
		t.Fatalf("the press sends nothing and the new topic has no message: %s", got)
	}
}
