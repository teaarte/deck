package server

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"deck2/internal/app"
	deckhome "deck2/internal/home"
	"deck2/internal/release"
	"deck2/tests/harness"
)

// keyManifest has a tool that sends $secret.svc and one that signs in with the secret auth names.
func keyManifest(url, auth string) string {
	return harness.Manifest(fmt.Sprintf(`{"tools": {"http": [
    {"name": "post", "description": "Posts", "method": "POST", "url": "%[1]s/post", "headers": {"X-Key": "$secret.svc"}, "input": {"type": "object"}},
    {"name": "signed", "description": "Signs", "method": "GET", "url": "%[1]s/signed", "auth": {"type": "secret", "secret": %[2]q}}]}}`, url, auth))
}

// TestTheSecretsOfBeforeMoveToTheirModulesOnce: an old secret goes to each module naming it, a key of a connection
// to keys, one nobody names to keys by its name or apart; all wait while a manifest does not read.
func TestTheSecretsOfBeforeMoveToTheirModulesOnce(t *testing.T) {
	t.Parallel()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{}`) })
	home := t.TempDir()
	e := harness.New(t, harness.WithHome(home))
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": svc.URL + "/v1"}, nil)
	e.Project("films", harness.Declared(keyManifest(svc.URL, "own")))
	e.Project("notes", harness.Declared(keyManifest(svc.URL, "openrouter")))
	e.Project("broken", harness.Declared(harness.PlainManifest))
	// A manifest a deck before left that no longer reads.
	e.PlantRevision("broken", "manifest.json", harness.Manifest(`{"commands": [{"name": 1}]}`))
	h := deckhome.Layout(home)
	old := h.Secrets(1)
	for name, value := range map[string]string{"svc": "shared-value", "own": "films-own", "openrouter": "sk-or-old", "left": "no-one's", "mail_key": "kept"} {
		if err := os.MkdirAll(old, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(old, name), []byte(value+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// A base before the move: the connection names the secret of its key.
	e.SQL(`UPDATE connection SET key_secret = 'openrouter' WHERE name = 'openrouter'`)
	// And the move is not done yet.
	e.SQL(`DELETE FROM mark WHERE name = 'secrets:moved'`)
	e = e.Restart()
	read := func(path string) string {
		b, err := os.ReadFile(path)
		if err != nil {
			return "-"
		}
		return strings.TrimSpace(string(b))
	}
	if read(filepath.Join(old, "~before", "left")) != "no-one's" || read(filepath.Join(old, "~before", "svc")) != "shared-value" {
		t.Fatal("while a manifest does not read, no old secret goes")
	}
	e.Must("deck.manifest_save", map[string]any{"project": "broken", "manifest": harness.PlainManifest}, nil)
	e = e.Restart()

	for path, want := range map[string]string{
		filepath.Join(old, "films", "svc"): "shared-value", filepath.Join(old, "notes", "svc"): "shared-value",
		filepath.Join(old, "films", "own"): "films-own", filepath.Join(old, "notes", "openrouter"): "-",
		filepath.Join(h.Keys(1), "openrouter"): "sk-or-old", filepath.Join(h.Keys(1), "left"): "no-one's",
		filepath.Join(old, "~before", "left"): "-", filepath.Join(old, "~before", "mail_key"): "kept",
		filepath.Join(old, "svc"): "-", filepath.Join(old, "own"): "-", filepath.Join(old, "openrouter"): "-",
	} {
		if got := read(path); got != want {
			t.Fatalf("%s holds %q after the move, want %q", path, got, want)
		}
	}
	e.Must("films.post", map[string]any{}, nil)
	e.Must("notes.post", map[string]any{}, nil)
	e.Must("films.signed", map[string]any{}, nil)
	if code, out := e.Call("notes.signed", map[string]any{}); code == 200 || !strings.Contains(string(out), `secret "openrouter" of notes is not set`) {
		t.Fatalf("a module that named the key of a connection does not get it in the move: %d %s", code, out)
	}
	got := map[string]string{}
	for _, r := range svc.Requests() {
		got[r.Path] += r.Header.Get("X-Key") + r.Header.Get("Authorization") + ";"
	}
	if got["/post"] != "shared-value;shared-value;" || got["/signed"] != "Bearer films-own;" {
		t.Fatalf("both modules send their secrets after the move: %v", got)
	}

	e.Secret("films", "svc", "films-new")
	e = e.Restart()
	if v, err := e.App.Secrets.Read(1, "films", "svc"); err != nil || v != "films-new" {
		t.Fatalf("a second start moves nothing again: %q %v", v, err)
	}
}

// TestADeletedModuleTakesItsSecretsAlong: deleting a module deletes its secrets and no other module's.
func TestADeletedModuleTakesItsSecretsAlong(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("films", harness.Declared(keyManifest("https://api.example", "own")))
	e.Project("notes", harness.Declared(keyManifest("https://api.example", "own")))
	e.Secret("films", "svc", "a")
	e.Secret("notes", "svc", "b")
	e.Must("deck.project_delete", map[string]any{"project": "films"}, nil)
	dir := deckhome.Layout(e.App.Cfg.Home).Secrets(1)
	if _, err := os.Stat(filepath.Join(dir, "films")); !os.IsNotExist(err) {
		t.Fatalf("the secrets of a deleted module are gone: %v", err)
	}
	if v, err := e.App.Secrets.Read(1, "notes", "svc"); err != nil || v != "b" {
		t.Fatalf("the secrets of another module stay: %q %v", v, err)
	}
}

// TestASnapshotHoldsNoSecretInPlainText: a snapshot has the base and files but no secret of a module, no key of a
// connection and no key of secrets in plain text.
func TestASnapshotHoldsNoSecretInPlainText(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": "https://api.example/v1", "key": "sk-key-in-no-snapshot"}, nil)
	e.Project("films", harness.Declared(keyManifest("https://api.example", "own")))
	e.Secret("films", "svc", "secret-in-no-snapshot")
	var snap struct{ Path string }
	e.Must("deck.snapshot_create", nil, &snap)
	f, err := os.Open(snap.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	key, err := os.ReadFile(harness.KeyFile)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	var names []string
	for {
		hd, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(tr)
		names = append(names, hd.Name)
		if strings.Contains(string(b), "secret-in-no-snapshot") || strings.Contains(string(b), "sk-key-in-no-snapshot") ||
			strings.Contains(string(b), strings.TrimSpace(string(key))) {
			t.Fatalf("a snapshot holds no secret, key or the key of secrets in plain text: %s", hd.Name)
		}
	}
	if len(names) == 0 || !strings.HasSuffix(names[0], "deck.db") {
		t.Fatalf("the snapshot holds the base: %v", names)
	}
}

// TestAKeyOutlivesItsConnection: a connection removed and made again by its name has its key back, so a key of a
// provider is never lost with the connection; a model call through it sends it.
func TestAKeyOutlivesItsConnection(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "groq", "api": "openai", "url": "https://api.example/v1", "key": "gsk-kept"}, nil)
	e.Must("deck.connection_delete", map[string]any{"name": "groq"}, nil)
	e.Must("deck.connection_set", map[string]any{"name": "groq", "api": "openai", "url": "https://api.example/v1"}, nil)
	var out harness.ModelsOut
	e.Must("deck.models_list", nil, &out)
	i := slices.IndexFunc(out.Connections, func(c harness.ModelsOutConnection) bool { return c.Name == "groq" })
	if i < 0 || out.Connections[i].Key != "set" {
		t.Fatalf("the connection made again has its key: %+v", out.Connections)
	}
}

// TestASecretSetBeforeItsManifestNamesItIsSeen: a secret of a module its manifest does not name yet is listed with
// its mark and time, shown in the Secrets table of its Access tab and deleted there; Settings → Modules shows no value.
func TestASecretSetBeforeItsManifestNamesItIsSeen(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("mail", harness.Declared(harness.PostManifest("https://api.example", "")))
	e.Project("notes", harness.Declared(harness.PlainManifest))
	if id, _ := e.FindBlock("notes", "settings", "Secrets"); id != "" {
		t.Fatal("a module without secrets has no Secrets table")
	}
	e.Secret("mail", "svc", "named-value")
	e.Secret("mail", "early", "early-value")
	var listed []struct {
		Project   string
		Name      string
		Set       bool
		Named     bool
		ChangedAt string `json:"changed_at"`
	}
	e.Must("deck.secrets_list", map[string]any{"project": "mail"}, &listed)
	if len(listed) != 2 || listed[1].Name != "early" || !listed[1].Set || listed[1].Named || listed[1].ChangedAt == "" ||
		listed[0].Name != "svc" || !listed[0].Named || strings.Contains(fmt.Sprint(listed), "value") {
		t.Fatalf("secrets_list gives the named secret and the one set before its manifest names it, no value: %+v", listed)
	}
	rows := secretRows(e, "mail")
	i := slices.IndexFunc(rows, func(r harness.ScreenRow) bool { return len(r.Cells) > 0 && fmt.Sprint(r.Cells[0]) == "early" })
	if i < 0 || !strings.Contains(fmt.Sprint(rows[i].Cells), "not named by the manifest") || strings.Contains(fmt.Sprint(rows), "early-value") {
		t.Fatalf("the Access tab shows the secret its manifest does not name: %+v", rows)
	}
	if !slices.ContainsFunc(rows[i].Actions, func(a map[string]any) bool { return a["command"] == "deck.secret_delete" }) {
		t.Fatalf("a secret set has a delete button: %+v", rows[i].Actions)
	}
	// Settings → Modules has no table of secrets, a badge on the module's card instead. spec: SCR-025
	if raw := string(e.SettingsBlock("Modules", nil)["items"]); !strings.Contains(raw, `"icon":"key"`) ||
		strings.Contains(raw, "early-value") || strings.Contains(raw, "named-value") {
		t.Fatalf("the card of a module with secrets wears a badge and no value: %s", raw)
	}
	e.Must("deck.secret_delete", map[string]any{"project": "mail", "name": "early"}, nil)
	e.Must("deck.secrets_list", map[string]any{"project": "mail"}, &listed)
	if len(listed) != 1 || listed[0].Name != "svc" {
		t.Fatalf("a deleted secret is gone from the list: %+v", listed)
	}
}

// secretRows are the rows of the Secrets table on the Access tab of a module's settings.
func secretRows(e *harness.Env, project string) []harness.ScreenRow {
	e.T.Helper()
	in := map[string]any{"tab": "Access"}
	data := e.Screen(project, "settings", in)
	for _, m := range e.ScreenMessages(project, "settings", in) {
		var uc struct{ Components []map[string]any }
		_ = json.Unmarshal(m["updateComponents"], &uc)
		for _, c := range uc.Components {
			if id, _ := c["id"].(string); c["component"] == "table" && c["title"] == "Secrets" && data[id] != nil {
				return harness.BlockData[[]harness.ScreenRow](e.T, data[id]["rows"])
			}
		}
	}
	e.T.Fatal("the Access tab has a Secrets table")
	return nil
}

const readsTheKeyScript = `import json, sys
inp = json.load(sys.stdin)
try:
    with open(inp["key"]) as f:
        got = f.read()
except OSError as e:
    got = ""
print(json.dumps({"read": got != ""}))
`

// TestSecretsAreSealedAtRest: a module secret and a connection key lie sealed in DECK_HOME, yet both calls get them
// after a restart; a boxed script does not read the key of secrets. spec: DATA-011
func TestSecretsAreSealedAtRest(t *testing.T) {
	t.Parallel()
	const moduleValue, connValue = "module-value-sealed-at-rest", "sk-connection-value-sealed-at-rest"
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{}`) })
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/api/v1/models": func(int, map[string]any) (int, string, string) {
			return 200, "application/json", `{"data": [{"id": "qwen/qwen3.8-27b", "architecture": {"output_modalities": ["text"]}}]}`
		},
	})
	home := t.TempDir()
	e := harness.New(t, harness.WithHome(home))
	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": api.URL + "/api/v1", "key": connValue}, nil)
	e.Project("films", harness.Declared(keyManifest(svc.URL, "own")))
	e.Secret("films", "svc", moduleValue)
	h := deckhome.Layout(home)
	for _, path := range []string{filepath.Join(h.Keys(1), "router"), filepath.Join(h.Secrets(1), "films", "svc")} {
		if b, err := os.ReadFile(path); err != nil || !strings.HasPrefix(string(b), "deck-sealed 1 ") {
			t.Fatalf("%s is sealed: %v %q", path, err, b)
		}
	}
	e = e.Restart()
	e.Must("films.post", map[string]any{}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "router", "model": "qwen/qwen3.8-27b"}, nil)
	if r := svc.Requests(); len(r) != 1 || r[0].Header.Get("X-Key") != moduleValue {
		t.Fatalf("the module's call gets its secret: %+v", r)
	}
	if c := api.Calls(); len(c) == 0 || !strings.HasSuffix(c[0].Auth, " "+connValue) {
		t.Fatalf("the model call gets the key of its connection: %+v", c)
	}
	e.Project("tools", harness.ScriptManifest("collect", "", ""))
	e.SaveScript("tools", "scripts/main.py", readsTheKeyScript)
	p := e.WaitState(e.Start("tools", "collect", map[string]any{"key": harness.KeyFile}), "done", "error")
	var got struct{ Read *bool }
	if _ = json.Unmarshal(p.Result, &got); p.State != "done" || got.Read == nil || *got.Read {
		t.Fatalf("a boxed script does not read the key of secrets: %s %s %s", p.State, p.Result, p.Error)
	}
	e.Stop()
	err := filepath.WalkDir(home, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(b), moduleValue) || strings.Contains(string(b), connValue) {
			t.Errorf("%s holds a secret in plain text", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestNoBoxReadsTheKeyInAFolderItReads: the key lies in a folder every box reads; a boxed script reads the file
// beside it, not the key. spec: DATA-011
func TestNoBoxReadsTheKeyInAFolderItReads(t *testing.T) {
	t.Parallel()
	shared := t.TempDir()
	keyFile, beside := filepath.Join(shared, "secrets.key"), filepath.Join(shared, "beside.txt")
	if err := deckhome.WriteFile(keyFile, []byte(app.NewSecretsKey())); err != nil {
		t.Fatal(err)
	}
	if err := deckhome.WriteFile(beside, []byte("open")); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	e := harness.New(t, harness.WithHome(home), harness.WithConfig(func(c *app.Config) {
		key, err := app.SecretsKey(keyFile, home)
		if err != nil {
			t.Fatal(err)
		}
		c.SecretsKey, c.Sandbox.Also.Read = key, append(c.Sandbox.Also.Read, shared)
	}))
	e.Project("tools", harness.ScriptManifest("collect", "", ""))
	e.SaveScript("tools", "scripts/main.py", readsTheKeyScript)
	for path, want := range map[string]bool{beside: true, keyFile: false} {
		p := e.WaitState(e.Start("tools", "collect", map[string]any{"key": path}), "done", "error")
		var got struct{ Read *bool }
		if _ = json.Unmarshal(p.Result, &got); p.State != "done" || got.Read == nil || *got.Read != want {
			t.Fatalf("a boxed script reads %s: want %v, got %s %s %s", path, want, p.State, p.Result, p.Error)
		}
	}
}

// TestDeckRefusesToStartWithoutTheKey:a key missing, inside DECK_HOME or a folder stops deck before its base, saying
// why and how to make one; deck key makes one it starts on. spec: DATA-011
func TestDeckRefusesToStartWithoutTheKey(t *testing.T) {
	t.Parallel()
	bin := buildDeck(t)
	home := t.TempDir()
	inside := filepath.Join(home, "secrets.key")
	if err := deckhome.WriteFile(inside, []byte("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\n")); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(t.TempDir(), "deck.key")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "deck.key")
	for path, want := range map[string]string{missing: "deck key " + missing, inside: "inside deck's folder", folder: "is a folder"} {
		cmd := exec.Command(bin, "-addr", "127.0.0.1:0")
		cmd.Env = append(os.Environ(), "DECK_HOME="+home, "DECK_SECRETS_KEY_FILE="+path)
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), want) {
			t.Fatalf("deck with the key %s refuses to start and says %q: %v %s", path, want, err, out)
		}
		if _, err := os.Stat(deckhome.Layout(home).DB()); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("deck refused before it opened its base: %v", err)
		}
	}
	if out, err := keyCmd(bin, home, missing).CombinedOutput(); err != nil || !strings.Contains(string(out), "a lost key loses the secrets") {
		t.Fatalf("deck key makes the key: %v %s", err, out)
	}
	if fi, err := os.Stat(missing); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("the key is a file only its owner reads: %v", err)
	}
	if out, err := keyCmd(bin, home, missing).CombinedOutput(); err == nil || !strings.Contains(string(out), "is there already") {
		t.Fatalf("deck key never replaces a key: %v %s", err, out)
	}
	if out, err := keyCmd(bin, home, filepath.Join(home, "other.key")).CombinedOutput(); err == nil || !strings.Contains(string(out), "inside deck's folder") {
		t.Fatalf("deck key makes no key inside deck's folder: %v %s", err, out)
	}
	runDeck(t, bin, home, nil, "DECK_SECRETS_KEY_FILE="+missing)
}

// TestAnUpdateWithoutTheKeyGoesBack: an update installed over the air that finds no key of secrets refuses to start,
// names the key and deck key, and the next start goes back to the binary before it. spec: DATA-011
func TestAnUpdateWithoutTheKeyGoesBack(t *testing.T) {
	t.Parallel()
	bin := buildDeck(t)
	e := harness.New(t)
	e.Stop()
	h := deckhome.Layout(e.Home)
	exe := filepath.Join(t.TempDir(), "deck")
	if err := harness.WriteProgram(exe+".old", []byte("#!/bin/sh\necho the deck before the update\n")); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	if err := harness.WriteProgram(exe, b); err != nil {
		t.Fatal(err)
	}
	// As deck.update_install leaves it: the new binary in place, not yet started.
	pending := release.Pending{Exe: exe, Old: exe + ".old", Version: "v-next"}
	if err := os.WriteFile(h.Update(), pending.JSON(), 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "secrets.key")
	start := func() (string, error) {
		cmd := exec.Command(exe, "-addr", "127.0.0.1:0")
		cmd.Env = append(os.Environ(), "DECK_HOME="+e.Home, "DECK_SECRETS_KEY_FILE="+missing)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := start()
	if err == nil || !strings.Contains(out, "no key of secrets at "+missing) || !strings.Contains(out, "deck key "+missing) {
		t.Fatalf("the update without the key refuses to start, naming the key and deck key: %v\n%s", err, out)
	}
	if p, ok := release.ReadPending(h.Update()); !ok || !p.Tried {
		t.Fatalf("the update that refused is marked tried: %+v %v", p, ok)
	}
	// The service manager starts deck again: it goes back to the binary before the update.
	if out, err := start(); err != nil || !strings.Contains(out, "the deck before the update") {
		t.Fatalf("deck goes back to the binary before the update: %v\n%s", err, out)
	}
	if b, _ := os.ReadFile(exe); string(b) != "#!/bin/sh\necho the deck before the update\n" {
		t.Fatalf("the binary before the update is in place again: %q", b)
	}
	if _, ok := release.ReadPending(h.Update()); ok {
		t.Fatal("the mark of the update is gone after the rollback")
	}
}

// keyCmd runs deck key at path for the deck of home.
func keyCmd(bin, home, path string) *exec.Cmd {
	cmd := exec.Command(bin, "key", path)
	cmd.Env = append(os.Environ(), "DECK_HOME="+home)
	return cmd
}

// TestPlainSecretsAreSealedOnce: plain secrets an older deck left are sealed once, after a snapshot that keeps them
// and stays, named by a health row until the owner deletes it. spec: DATA-011, DDATA-012
func TestPlainSecretsAreSealedOnce(t *testing.T) {
	t.Parallel()
	const moduleValue, connValue = "module-value-left-plain", "sk-connection-value-left-plain"
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{}`) })
	home := t.TempDir()
	e := harness.New(t, harness.WithHome(home))
	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": "https://api.example/v1", "key": "sk-sealed"}, nil)
	e.Project("films", harness.Declared(keyManifest(svc.URL, "own")))
	e.Secret("films", "own", "films-own")
	h := deckhome.Layout(home)
	module, key, sealedOwn := filepath.Join(h.Secrets(1), "films", "svc"), filepath.Join(h.Keys(1), "router"), filepath.Join(h.Secrets(1), "films", "own")
	own, err := os.ReadFile(sealedOwn)
	if err != nil {
		t.Fatal(err)
	}
	// As an older deck kept them: plain files, and no workspace sealed.
	for path, value := range map[string]string{module: moduleValue, key: connValue} {
		if err := os.WriteFile(path, []byte(value+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// A base of an older deck: no workspace is marked sealed.
	e.SQL(`DELETE FROM mark WHERE name = 'secrets:sealed'`)
	e = e.Restart()

	for _, path := range []string{module, key} {
		if b, err := os.ReadFile(path); err != nil || !strings.HasPrefix(string(b), "deck-sealed 1 ") {
			t.Fatalf("%s is sealed at the start: %v %q", path, err, b)
		}
	}
	if b, _ := os.ReadFile(sealedOwn); string(b) != string(own) {
		t.Fatal("a secret sealed already is left as it is")
	}
	e.Must("films.post", map[string]any{}, nil)
	if r := svc.Requests(); len(r) != 1 || r[0].Header.Get("X-Key") != moduleValue {
		t.Fatalf("the module's call gets its secret sealed: %+v", r)
	}
	if got := e.App.Secrets.Key(1, "router"); got != connValue {
		t.Fatalf("the connection gets its key sealed: %q", got)
	}
	snaps, _ := filepath.Glob(filepath.Join(h.Backups(), "secrets-*.tar.gz"))
	if len(snaps) != 1 {
		t.Fatalf("one snapshot keeps the plain secrets: %v", snaps)
	}
	held := map[string]string{}
	f, err := os.Open(snaps[0])
	if err != nil {
		t.Fatal(err)
	}
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	for tr := tar.NewReader(gz); ; {
		hd, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(tr)
		held[hd.Name] = strings.TrimSpace(string(b))
	}
	f.Close()
	if held["state/secrets/1/films/svc"] != moduleValue || held["state/keys/1/router"] != connValue || held["state/deck.db"] == "" {
		t.Fatalf("the snapshot holds the base and the secrets and keys as they lay plain: %v", slices.Sorted(maps.Keys(held)))
	}
	row := e.HealthRowOf("snapshot:plain")
	if row == nil || row["status"] != "warning" || !strings.Contains(fmt.Sprint(row["error"], row["text"]), filepath.Base(snaps[0])) {
		t.Fatalf("a health row names the snapshot that holds plain secrets: %v", row)
	}
	if !strings.Contains(fmt.Sprint(row["error"], row["text"]), "rm "+snaps[0]) {
		t.Fatalf("the row says how the owner deletes the snapshot: %v", row)
	}

	for range 8 {
		e.Must("deck.snapshot_create", nil, nil)
	}
	sealedKey, _ := os.ReadFile(key)
	e = e.Restart()
	if again, _ := filepath.Glob(filepath.Join(h.Backups(), "secrets-*.tar.gz")); !slices.Equal(again, snaps) {
		t.Fatalf("a second start takes no snapshot of plain secrets again and the first stays: %v", again)
	}
	if b, _ := os.ReadFile(key); string(b) != string(sealedKey) {
		t.Fatal("a second start seals nothing again")
	}
	if err := os.Remove(snaps[0]); err != nil {
		t.Fatal(err)
	}
	e.Tick()
	if row := e.HealthRowOf("snapshot:plain"); row != nil {
		t.Fatalf("the row goes once the owner deleted the snapshot: %v", row)
	}
}
