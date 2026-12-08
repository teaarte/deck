package server

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestATailscaleFlagIsAnUnknownFlag: the built-in Tailscale is gone with its flag, so deck started with -tailscale
// refuses to start and names the flag. spec: DOPS-007
func TestATailscaleFlagIsAnUnknownFlag(t *testing.T) {
	t.Parallel()
	cmd := exec.Command(buildDeck(t), "-addr", "127.0.0.1:0", "-tailscale", "deck")
	cmd.Env = append(os.Environ(), "DECK_HOME="+t.TempDir())
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "flag provided but not defined: -tailscale") {
		t.Fatalf("deck started with -tailscale refuses to start and names the flag: %v %s", err, out)
	}
}
