package server

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.yaml.in/yaml/v3"

	"deck2/internal/app"
	"deck2/internal/app/updates"
	"deck2/internal/health"
	"deck2/internal/provider"
	"deck2/internal/release"
	"deck2/tests/harness"
)

// fakeRelease is the latest release of deck on an https server of its own, signed with a key of the test.
type fakeRelease struct {
	srv   *httptest.Server
	key   ed25519.PrivateKey
	mu    sync.Mutex
	files map[string][]byte
}

func newRelease(t *testing.T) *fakeRelease {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	r := &fakeRelease{key: key, files: map[string][]byte{}}
	r.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		b, ok := r.files[strings.TrimPrefix(req.URL.Path, "/latest/")]
		r.mu.Unlock()
		if !ok {
			http.NotFound(w, req)
			return
		}
		_, _ = w.Write(b)
	}))
	t.Cleanup(r.srv.Close)
	return r
}

// publish makes version the latest release with its files; lie changes the list after it is signed.
func (r *fakeRelease) publish(t *testing.T, version string, files map[string][]byte, lie func(*release.Files)) {
	fs := release.Files{Version: version}
	for name, b := range files {
		sum := sha256.Sum256(b)
		fs.Files = append(fs.Files, release.File{Name: name, Size: int64(len(b)), SHA256: hex.EncodeToString(sum[:])})
	}
	list, sig, err := release.Sign(r.key, fs)
	if err != nil {
		t.Fatal(err)
	}
	if lie != nil {
		lie(&fs)
		list, _ = json.MarshalIndent(fs, "", "  ")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.files = map[string][]byte{release.List: list, release.Signature: sig}
	for name, b := range files {
		r.files[name] = b
	}
}

// source is where the deck of a test finds the fake release.
func (r *fakeRelease) source() updates.Source {
	return updates.Source{URL: r.srv.URL + "/latest/", Domains: []string{strings.TrimPrefix(r.srv.URL, "https://")},
		Key: r.key.Public().(ed25519.PublicKey)}
}

// newBinary is a binary of deck of a version, as -version answers.
func newBinary(version string) []byte {
	return []byte("#!/bin/sh\necho " + version + " abc deck-test\n")
}

// updateEnv is a deck of v0.1.0 whose binary is a file of the test, updated from the fake release.
func updateEnv(t *testing.T, r *fakeRelease, script harness.Script) (*harness.Env, string, chan release.Restart) {
	exe := filepath.Join(t.TempDir(), "deck")
	if err := harness.WriteProgram(exe, newBinary("v0.1.0")); err != nil {
		t.Fatal(err)
	}
	restarts := make(chan release.Restart, 1)
	e := harness.New(t, harness.WithAgent(script), harness.WithConfig(func(c *app.Config) {
		c.Releases, c.Version, c.Variant = r.source(), "v0.1.0", "deck-test"
		c.Exe = func() (string, error) { return exe, nil }
		c.Restart = func(rs release.Restart) { restarts <- rs }
	}))

	return e, exe, restarts
}

// A deck finds a newer release, tells the owner once with a button, and the button puts the binary of its build in
// place and restarts deck in it, the old one kept until the new one runs.
func TestDeckUpdatesItselfFromASignedRelease(t *testing.T) {
	t.Parallel()
	r := newRelease(t)
	r.publish(t, "v0.2.0", map[string][]byte{"deck-test": newBinary("v0.2.0"), "deck-other": []byte("other")}, nil)
	e, exe, restarts := updateEnv(t, r, nil)
	var v struct {
		Version, Latest string
		Newer           bool
	}
	e.Must("deck.update_check", nil, &v)
	e.Must("deck.update_check", nil, &v)
	if v.Version != "v0.1.0" || v.Latest != "v0.2.0" || !v.Newer {
		t.Fatalf("the deck sees the newer release: %+v", v)
	}
	if h := e.WaitHealth(health.Update, "warning"); !strings.Contains(h.Error, "v0.2.0") {
		t.Fatalf("the health of the update names the new version: %+v", h)
	}
	n := 0
	for _, f := range e.Notes() {
		if strings.Contains(f.Text, "v0.2.0") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("one note of the new version, however often deck looks: %d", n)
	}
	var feed []struct {
		Text    string
		Buttons []struct{ Label, Command string }
	}
	e.Must("deck.feed_list", map[string]any{"kind": "note", "lang": "ru"}, &feed)
	var button struct{ Label, Command string }
	for _, f := range feed {
		if strings.Contains(f.Text, "v0.2.0") && len(f.Buttons) == 1 {
			button = f.Buttons[0]
		}
	}
	if button.Command != "deck.update_install" || button.Label != "Обновить" {
		t.Fatalf("the note's button is deck's update in the owner's words: %+v %+v", button, feed)
	}
	e.Must(button.Command, nil, nil)
	rs := <-restarts
	exe, _ = filepath.EvalSymlinks(exe)
	got, _ := os.ReadFile(exe)
	old, _ := os.ReadFile(rs.Old)
	p, pending := release.ReadPending(filepath.Join(e.App.Cfg.Home, "state", "update.json"))
	if !pending || p.Version != "v0.2.0" || p.Old != rs.Old {
		t.Fatalf("the update waits to be served, the old binary named: %+v", p)
	}
	if rs.Exe != exe || string(got) != string(newBinary("v0.2.0")) || string(old) != string(newBinary("v0.1.0")) {
		t.Fatalf("the new binary stands in place of the old, which is kept: %+v %q %q", rs, got, old)
	}
}

// A release whose signature does not hold, or whose file is not the one of the signed list, leaves deck as it is.
func TestDeckRefusesAReleaseThatIsNotSigned(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		lie    func(*release.Files)
		served []byte
	}{
		"signature": {lie: func(fs *release.Files) { fs.Files[0].Size++ }},
		"sha256":    {served: []byte("#!/bin/sh\necho v0.2.0 evil\n")},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRelease(t)
			r.publish(t, "v0.2.0", map[string][]byte{"deck-test": newBinary("v0.2.0")}, tc.lie)
			if tc.served != nil {
				r.mu.Lock()
				r.files["deck-test"] = tc.served
				r.mu.Unlock()
			}
			e, exe, restarts := updateEnv(t, r, nil)
			if status, body := e.Call("deck.update_install", nil); status < 400 {
				t.Fatalf("the update is refused: %d %s", status, body)
			}
			got, _ := os.ReadFile(exe)
			left, _ := filepath.Glob(exe + ".*")
			if string(got) != string(newBinary("v0.1.0")) || len(left) > 0 || len(restarts) > 0 {
				t.Fatalf("deck stays as it was, nothing left beside it: %q %v", got, left)
			}
		})
	}
}

// TestAFailedLookForAnUpdateIsInHealth: a look for an update that fails is the row of the update until one works: a
// release whose signature does not hold red, a release that cannot be read yellow.
func TestAFailedLookForAnUpdateIsInHealth(t *testing.T) {
	t.Parallel()
	r := newRelease(t)
	r.publish(t, "v0.2.0", map[string][]byte{"deck-test": newBinary("v0.2.0")}, func(fs *release.Files) { fs.Files[0].Size++ })
	e, _, _ := updateEnv(t, r, nil)
	var v struct {
		Newer bool
		Error string
	}
	if e.Must("deck.update_check", nil, &v); v.Newer || !strings.Contains(v.Error, "signature") {
		t.Fatalf("a release whose signature does not hold is no update: %+v", v)
	}
	if h := e.WaitHealth(health.Update, "error"); !strings.Contains(h.Error, "could not look for an update: the signature of the release does not hold") {
		t.Fatalf("the row of the update says the signature does not hold: %+v", h)
	}
	r.mu.Lock()
	r.files = map[string][]byte{}
	r.mu.Unlock()
	e.Must("deck.update_check", nil, nil)
	if h := e.WaitHealth(health.Update, "warning"); !strings.Contains(h.Error, "404") {
		t.Fatalf("a release that cannot be read is a warning: %+v", h)
	}
	r.publish(t, "v0.1.0", map[string][]byte{"deck-test": newBinary("v0.1.0")}, nil)
	e.Must("deck.update_check", nil, nil)
	if h := e.WaitHealth(health.Update, "ok"); h.Error != "" || !strings.Contains(h.Text, "is the latest") {
		t.Fatalf("a look that works again clears the row: %+v", h)
	}
}

// TestAListSignedOutsideTheTagIsTaken: the list .github/sign-release.sh signs with sha256sum, jq and openssl is one
// deck's update takes, and one byte changed in it is refused. spec: OPS-021
func TestAListSignedOutsideTheTagIsTaken(t *testing.T) {
	t.Parallel()
	for _, tool := range []string{"bash", "sha256sum", "jq", "openssl"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("the release runner's %s is not here", tool)
		}
	}
	script, _ := os.ReadFile(filepath.Join(harness.Root, ".github", "sign-release.sh"))
	workflow, _ := os.ReadFile(filepath.Join(harness.Root, ".github", "workflows", "release.yml"))
	pin := sha256.Sum256(script)
	if !strings.Contains(string(workflow), hex.EncodeToString(pin[:])+"  signer/.github/sign-release.sh") ||
		!strings.Contains(string(workflow), "ref: master") {
		t.Fatal("release.yml takes this script from master, pinned by its sha256")
	}
	unpinned := exec.Command("bash", filepath.Join(harness.Root, ".github", "sign-release.sh"), "v0.2.0", "", t.TempDir(),
		filepath.Join(harness.Root, ".github", "sign-release.sh"))
	unpinned.Env = append(slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "DECK_RELEASE_") }),
		"DECK_RELEASE_KEY="+base64.StdEncoding.EncodeToString(newRelease(t).key.Seed()))
	if out, err := unpinned.CombinedOutput(); err == nil || !strings.Contains(string(out), "DECK_RELEASE_PUB") {
		t.Fatalf("the script refuses to sign without deck's public key: %v %s", err, out)
	}
	for name, changed := range map[string]bool{"signed": false, "a byte changed": true} {
		t.Run(name, func(t *testing.T) {
			r := newRelease(t)
			dir := t.TempDir()
			for n, b := range map[string][]byte{"deck-test": newBinary("v0.2.0"), "deck-other": []byte("other")} {
				if err := os.WriteFile(filepath.Join(dir, n), b, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("bash", filepath.Join(harness.Root, ".github", "sign-release.sh"), "v0.2.0", "4a671c8e1234",
				dir, filepath.Join(dir, "deck-test"), filepath.Join(dir, "deck-other"))
			cmd.Env = append(os.Environ(), "DECK_RELEASE_KEY="+base64.StdEncoding.EncodeToString(r.key.Seed()),
				"DECK_RELEASE_PUB="+base64.StdEncoding.EncodeToString(r.key.Public().(ed25519.PublicKey)))
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("the script signs the list: %v %s", err, out)
			}
			list, _ := os.ReadFile(filepath.Join(dir, release.List))
			sig, _ := os.ReadFile(filepath.Join(dir, release.Signature))
			if changed {
				list = []byte(strings.Replace(string(list), "4a671c8e1234", "4a671c8e1235", 1))
			}
			r.mu.Lock()
			r.files = map[string][]byte{release.List: list, release.Signature: sig, "deck-test": newBinary("v0.2.0")}
			r.mu.Unlock()
			e, exe, restarts := updateEnv(t, r, nil)
			if changed {
				if status, body := e.Call("deck.update_install", nil); status < 400 || !strings.Contains(string(body), "signature") {
					t.Fatalf("a list changed after it was signed is refused: %d %s", status, body)
				}
				if got, _ := os.ReadFile(exe); string(got) != string(newBinary("v0.1.0")) || len(restarts) > 0 {
					t.Fatalf("deck stays as it was: %q", got)
				}
				return
			}
			e.Must("deck.update_install", nil, nil)
			rs := <-restarts
			if got, _ := os.ReadFile(rs.Exe); string(got) != string(newBinary("v0.2.0")) {
				t.Fatalf("the binary of the signed list stands in place: %q", got)
			}
		})
	}
}

// Only the owner updates deck: neither the master nor an agent of a module may.
func TestOnlyTheOwnerUpdatesDeck(t *testing.T) {
	t.Parallel()
	r := newRelease(t)
	r.publish(t, "v0.2.0", map[string][]byte{"deck-test": newBinary("v0.2.0")}, nil)
	said := make(chan string, 2)
	e, exe, _ := updateEnv(t, r, func(ctx context.Context, c *harness.Call) provider.Result {
		out, bad := c.Tool(ctx, "update_install", map[string]any{})
		if !bad {
			out = "done: " + out
		}
		said <- out
		return provider.Result{Text: "tried"}
	})
	e.Say(0, "update deck")
	p := e.Project("plain", harness.PlainManifest)
	e.Run(p, "work")
	for range 2 {
		if out := <-said; strings.HasPrefix(out, "done: ") {
			t.Fatalf("an agent may not update deck: %s", out)
		}
	}
	if got, _ := os.ReadFile(exe); string(got) != string(newBinary("v0.1.0")) {
		t.Fatalf("deck stays as it was: %q", got)
	}
}

// A deck built from source says its commit in version_get and in the row of the update the Settings show; without a
// known commit it says so and how to build one that knows it.
func TestABuildFromSourceSaysItsCommit(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ commit, version, row string }{
		{"4a671c8e1234", "dev+4a671c8e1234", "dev+4a671c8e1234 deck-test"},
		{"", "dev", "dev deck-test"},
	} {
		e := harness.New(t, harness.WithConfig(func(cfg *app.Config) {
			cfg.Version, cfg.Commit, cfg.Variant = "dev", c.commit, "deck-test"
		}))
		var v struct{ Version, Commit, Unknown string }
		e.Must("deck.version_get", nil, &v)
		if v.Version != c.version || v.Commit != c.commit || (v.Unknown != "") != (c.commit == "") ||
			c.commit == "" && !strings.Contains(v.Unknown, "--build-arg COMMIT=") {
			t.Fatalf("version_get of a build from source at %q: %+v", c.commit, v)
		}
		h := e.WaitHealth(health.Update, "ok")
		if h.Version != c.row || h.Error != "" || !strings.Contains(h.Text, "built from source") || strings.Contains(h.Text, "commit is not known") != (c.commit == "") {
			t.Fatalf("the row of the update names the build: %+v", h)
		}
	}
}

// The row of the update and a refusal to update in place say the one way this deck updates: a binary from source by
// git pull and go build, an image from source by install.sh of its checkout, a released image by docker compose pull.
func TestADeckSaysHowItUpdates(t *testing.T) {
	t.Parallel()
	r := newRelease(t)
	r.publish(t, "v0.2.0", map[string][]byte{"deck-test": newBinary("v0.2.0")}, nil)
	for _, c := range []struct{ name, version, image, row, refusal string }{
		{"binary from source", "dev", "", "built from source; it updates with git pull and go build",
			"deck: this deck is built from source; it updates with git pull and go build"},
		{"image from source", "dev", "ghcr.io/teaarte/deck",
			"built from source into the image deck:local; it updates with sh install.sh in its checkout (git pull, docker build -t deck:local, docker compose up -d)",
			"deck: this deck is built from source into the image deck:local; it updates with sh install.sh in its checkout (git pull, docker build -t deck:local, docker compose up -d)"},
		{"released image", "v0.1.0", "ghcr.io/teaarte/deck",
			"runs from the image ghcr.io/teaarte/deck; it updates with docker compose pull && docker compose up -d",
			"deck: this deck runs from the image ghcr.io/teaarte/deck; it updates with docker compose pull && docker compose up -d"},
		{"released image, the latest", "v0.2.0", "ghcr.io/teaarte/deck",
			"runs from the image ghcr.io/teaarte/deck; it updates with docker compose pull && docker compose up -d",
			"deck: this deck runs from the image ghcr.io/teaarte/deck; it updates with docker compose pull && docker compose up -d"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := harness.New(t, harness.WithConfig(func(cfg *app.Config) {
				cfg.Releases, cfg.Version, cfg.Commit, cfg.Variant, cfg.Image = r.source(), c.version, "4a671c8e1234", "deck-test", c.image
			}))
			if h := e.WaitHealth(health.Update, "ok"); h.Error != "" || h.Text != c.row {
				t.Fatalf("the row of the update says how this deck updates: %+v", h)
			}
			e.Refused("deck.update_install", nil, 422, c.refusal)
			if c.version == "dev" {
				e.Refused("deck.update_check", nil, 422, c.refusal)
				return
			}
			e.Must("deck.update_check", nil, nil)
			status, want := "warning", "deck v0.2.0 is out; pull the image ghcr.io/teaarte/deck: docker compose pull && docker compose up -d"
			if c.version == "v0.2.0" {
				status, want = "ok", "deck v0.2.0 is the latest; it runs from the image ghcr.io/teaarte/deck and updates with docker compose pull && docker compose up -d"
			}
			if h := e.WaitHealth(health.Update, status); h.Error+h.Text != want {
				t.Fatalf("the row after a check still says how this deck updates: %+v", h)
			}
		})
	}
}

// releaseAssets runs the step of release.yml that builds deck's binaries with a go that copies bin for this machine
// and writes a stand-in for each other target, and gives the files it leaves, by name.
func releaseAssets(t *testing.T, bin string) map[string][]byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(harness.Root, ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		Jobs map[string]struct {
			Steps []struct{ Name, Run string }
		}
	}
	if err := yaml.Unmarshal(raw, &wf); err != nil {
		t.Fatal(err)
	}
	script := ""
	for _, s := range wf.Jobs["binaries"].Steps {
		if strings.HasPrefix(s.Name, "Build deck") {
			script = s.Run
		}
	}
	if script == "" {
		t.Fatal("release.yml has a step of the job binaries that builds deck")
	}
	fake := t.TempDir()
	goShim := "#!/bin/sh\nout=\nwhile [ $# -gt 0 ]; do [ \"$1\" = -o ] && out=$2; shift; done\n" +
		"if [ \"$GOOS/$GOARCH\" = \"" + runtime.GOOS + "/" + runtime.GOARCH + "\" ]; then cp \"" + bin + "\" \"$out\"; else echo \"$GOOS/$GOARCH\" > \"$out\"; fi\n"
	if err := harness.WriteProgram(filepath.Join(fake, "go"), []byte(goShim)); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cmd := exec.Command("bash", "-e", "-o", "pipefail", "-c", script)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+fake+string(os.PathListSeparator)+os.Getenv("PATH"), "VERSION=v0.2.0", "COMMIT=abc")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the build step of release.yml: %v\n%s", err, out)
	}
	files := map[string][]byte{}
	entries, _ := os.ReadDir(filepath.Join(dir, "dist"))
	for _, en := range entries {
		b, err := os.ReadFile(filepath.Join(dir, "dist", en.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[en.Name()] = b
	}
	return files
}

// TestAnOldTailnetDeckFindsItsUpdate: a deck of the gone tailnet build finds its update among the files release.yml
// publishes, takes the plain binary, and that binary started with -tailscale starts. spec: DOPS-007
func TestAnOldTailnetDeckFindsItsUpdate(t *testing.T) {
	t.Parallel()
	bin := filepath.Join(t.TempDir(), "deck")
	build := exec.Command("go", "build", "-ldflags", "-X deck2/internal/release.Version=v0.2.0", "-o", bin, "./cmd/deck")
	build.Dir = harness.Root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build deck: %v\n%s", err, out)
	}
	files := releaseAssets(t, bin)
	plain, old := release.Variant(), release.Variant()+"-tailnet"
	if string(files[plain]) == "" || string(files[old]) != string(files[plain]) {
		t.Fatalf("release.yml publishes the plain binary also under the name of the tailnet build: %v", slices.Sorted(maps.Keys(files)))
	}
	r := newRelease(t)
	r.publish(t, "v0.2.0", files, nil)
	exe := filepath.Join(t.TempDir(), "deck")
	if err := harness.WriteProgram(exe, newBinary("v0.1.0")); err != nil {
		t.Fatal(err)
	}
	restarts := make(chan release.Restart, 1)
	e := harness.New(t, harness.WithConfig(func(c *app.Config) {
		c.Releases, c.Version, c.Variant = r.source(), "v0.1.0", old
		c.Exe = func() (string, error) { return exe, nil }
		c.Restart = func(rs release.Restart) { restarts <- rs }
	}))
	e.Must("deck.update_install", nil, nil)
	rs := harness.Receive(t, "the restart into the update", restarts)
	if got, _ := os.ReadFile(rs.Exe); string(got) != string(files[plain]) {
		t.Fatal("the update put the plain binary in place of the tailnet one")
	}
	d := runDeck(t, rs.Exe, t.TempDir(), []string{"-tailscale", "deck"})
	if status, text := tailscaleRow(t, d); status != "warning" || !strings.Contains(text, "docs/install.md") {
		t.Fatalf("the update started with -tailscale says where the built-in Tailscale went: %q %q", status, text)
	}
}
