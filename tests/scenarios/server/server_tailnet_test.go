package server

import (
	"encoding/json"
	"strings"
	"testing"
)

// tailscaleRow is the row of a deck binary that says the built-in Tailscale is gone, "" without one.
func tailscaleRow(t *testing.T, d *deckBinary) (status, text string) {
	t.Helper()
	code, out, err := d.call("deck.health_list", map[string]any{})
	if err != nil || code != 200 {
		t.Fatalf("health_list: %d %s %v", code, out, err)
	}
	var rows []struct{ Subject, Status, Error string }
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("health_list: %v %s", err, out)
	}
	for _, r := range rows {
		if r.Subject == "tailscale" {
			t.Fatalf("a deck without the built-in Tailscale has no row of its node: %+v", r)
		}
		if r.Subject == "tailscale:builtin" {
			return r.Status, r.Error
		}
	}
	return "", ""
}

// TestATailscaleFlagStartsAndSaysWhereToGo: deck started with -tailscale, or with DECK_TAILSCALE, starts and answers
// on its port, and its health says the built-in Tailscale is gone and where the owner moves it. spec: DOPS-007
func TestATailscaleFlagStartsAndSaysWhereToGo(t *testing.T) {
	t.Parallel()
	bin := buildDeck(t)
	for _, by := range []struct {
		name string
		args []string
		env  []string
	}{
		{"the flag", []string{"-tailscale", "deck"}, nil},
		{"the environment", nil, []string{"DECK_TAILSCALE=deck"}},
	} {
		d := runDeck(t, bin, t.TempDir(), by.args, by.env...)
		status, text := tailscaleRow(t, d)
		if status != "warning" || !strings.Contains(text, "is gone") || !strings.Contains(text, "docs/install.md") ||
			!strings.Contains(text, "Moving off the built-in Tailscale") {
			t.Fatalf("by %s deck says in health that the built-in Tailscale is gone: %q %q", by.name, status, text)
		}
		_ = d.cmd.Process.Kill()
		_ = d.cmd.Wait()
		// Started again without it, the row goes.
		again := runDeck(t, bin, d.home, nil)
		if status, text := tailscaleRow(t, again); status != "" {
			t.Fatalf("a deck started without -tailscale keeps no row of it: %q %q", status, text)
		}
		_ = again.cmd.Process.Kill()
		_ = again.cmd.Wait()
	}
}
