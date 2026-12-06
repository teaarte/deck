package surface

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"deck2/internal/registry"
	"deck2/tests/harness"
)

const frame = "../../schemas/frame.json"

// frameReads are the reads the frame of a client calls, whose results an adapter's types are generated from.
var frameReads = []string{"menu_get", "layout_get", "asks_list", "process_get", "theme_get", "attention_get"}

// TestTheFrameSchemaIsTheReads: schemas/frame.json is the result schemas of the frame's reads as deck declares them;
// go test ./tests/surface -update writes it anew, and web/scripts/catalog-types.mjs makes the client's types of it.
func TestTheFrameSchemaIsTheReads(t *testing.T) {
	e := harness.New(t)
	defs := map[string]json.RawMessage{}
	for _, name := range frameReads {
		rc, ok := e.App.Deck.Read(registry.Deck(name))
		if !ok || len(rc.Result) == 0 {
			t.Fatalf("deck declares no result of the read %s", name)
		}
		defs[name] = rc.Result
	}
	out, err := json.MarshalIndent(map[string]any{
		"$schema":     "https://json-schema.org/draft/2020-12/schema",
		"description": "The results of the reads the frame of a client calls, by read; written by go test ./tests/surface -update.",
		"$defs":       defs,
	}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got := append(ascii(out), '\n')
	if *update {
		if err := os.WriteFile(frame, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(frame)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("schemas/frame.json is not the results of the frame's reads; run go test ./tests/surface -update and rebuild the client:\n%s", diff(want, got))
	}
}
