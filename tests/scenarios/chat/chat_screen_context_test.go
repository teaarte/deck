package chat

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// A message the owner sends on a module's tab gives the master's brief that screen with its address, and the master
// takes its picture by that address (SCR-037).
func TestAMessageFromAModulesScreenCarriesIt(t *testing.T) {
	t.Parallel()
	type turn struct{ prompt, address, shot string }
	got := make(chan turn, 1)
	where := regexp.MustCompile(`its address for screen_capture (\S+)`)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		tn := turn{prompt: c.Req.Prompt}
		if m := where.FindStringSubmatch(c.Req.Prompt); m != nil {
			tn.address = m[1]
			out, bad := c.Tool(ctx, "screen_capture", map[string]any{"address": m[1]})
			if bad {
				out = "refused: " + out
			}
			tn.shot = out
		}
		got <- tn
		return provider.Result{Text: "Looked."}
	}))
	e.Project("notes", harness.WebManifest("http://notes.example"))

	e.Say(0, "what is wrong on this tab?", map[string]any{"screen": `{"project":"notes","screen":"main","tab":"Top"}`})
	tn := <-got
	if !strings.Contains(tn.prompt, `(written on project "notes", screen "main", tab "Top", its address for screen_capture #/p/notes/main?tab=Top)`) {
		t.Fatalf("the brief names the module's screen, its tab and its address: %s", tn.prompt)
	}
	var shot struct{ File, Path string }
	if err := json.Unmarshal([]byte(tn.shot), &shot); err != nil {
		t.Fatalf("the master takes the picture of %q: %s", tn.address, tn.shot)
	}
	if b, err := os.ReadFile(shot.Path); !strings.HasPrefix(shot.File, "results/screen-") || err != nil || string(b) != "PNG" {
		t.Fatalf("the picture is a file of the master's process: %+v %q %v", shot, b, err)
	}
}
