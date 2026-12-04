package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// movedManifest keeps tasks in a collection and has a tool that sends $secret.svc.
func movedManifest(url string) string {
	return harness.Manifest(fmt.Sprintf(`{"collections": [{"name": "tasks", "description": "A task of the module.", "key": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}}, "required": ["title"]}}],
  "tools": {"http": [{"name": "post", "description": "Posts", "method": "POST", "url": "%s/post", "headers": {"X-Key": "$secret.svc"}, "input": {"type": "object"}}]}}`, url))
}

// TestDeckMovesToAnotherMachine: a snapshot in a new deck's folder, with the same key and address, brings the module,
// its data, its secret, a paired device and its session (docs/install.md). spec: OPS-020, DOPS-013
func TestDeckMovesToAnotherMachine(t *testing.T) {
	t.Parallel()
	const secret = "module-value-that-moves"
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{}`) })
	e := harness.New(t)
	e.Project("films", harness.Declared(movedManifest(svc.URL)))
	e.Must("deck.record_upsert", map[string]any{"project": "films", "collection": "tasks", "records": `{"title": "a task that moves"}`}, nil)
	e.Secret("films", "svc", secret)
	mac, cookie := pairSecond(t, e, "Mac — Safari")
	var snap struct{ Path string }
	e.Must("deck.snapshot_create", nil, &snap)
	e.Stop()

	// The new machine: an empty folder of deck, the snapshot unpacked into it, the same key (harness.KeyFile).
	moved := t.TempDir()
	unpack(t, snap.Path, moved)
	e = harness.New(t, harness.WithHome(moved))

	var rows []map[string]any
	if e.Must("deck.records_list", map[string]any{"project": "films", "collection": "tasks"}, &rows); len(rows) != 1 ||
		!strings.Contains(fmt.Sprint(rows[0]), "a task that moves") {
		t.Fatalf("the module and its data moved: %+v", rows)
	}
	e.Must("films.post", map[string]any{}, nil)
	if r := svc.Requests(); len(r) != 1 || r[0].Header.Get("X-Key") != secret {
		t.Fatalf("the module's call on the new machine gets its secret: %+v", r)
	}
	if d := named(browsers(t, e), "Mac — Safari"); d.ID == 0 || d.Revoked {
		t.Fatalf("the paired device moved: %+v", browsers(t, e))
	}
	if code, out := e.Signed(cookie).Call("deck.menu_get", map[string]any{}); code != 200 {
		t.Fatalf("the device's session stays signed in on the new machine: %d %s", code, out)
	}
	again, err := mac.Login(e.URL, e.Https())
	if err != nil {
		t.Fatalf("the device's passkey signs in on the new machine at the same address: %v", err)
	}
	var on []browserDevice
	if e.Signed(again).Must("deck.devices_list", map[string]any{}, &on); !named(on, "Mac — Safari").This {
		t.Fatalf("the passkey signs in the same device: %+v", on)
	}
}
