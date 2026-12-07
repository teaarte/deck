package real

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"deck2/internal/app/secrets"
	"deck2/internal/home"
	"deck2/internal/manifest"
	"deck2/internal/release"
	"deck2/internal/upgrade"
	"deck2/tests/harness"
)

// releases are the released versions of deck from the floor of updates, v0.2.0, oldest first; an owner updates from
// any of them.
var releases = []string{"v0.2.0", "v0.2.1", "v0.2.2", "v0.3.0", "v0.3.1", "v0.3.2"}

// candidateVersion is the version the binary of this tree is released as in the test, newer than every release.
const candidateVersion = "v0.4.0"

// format17 says release v reads manifests of format 17, as v0.3.2 does; the releases before it read format 16.
func format17(v string) bool { return v >= "v0.3.2" }

// keptManifest is a module of the format release v reads with records, its domain, an internal HTTP tool that names a
// secret and an external one the owner never allowed; in format 17 as this tree raises the one of format 16.
func keptManifest(v string) string {
	if format17(v) {
		// The module has no views, so format 18 changed only its number.
		current := fmt.Sprintf(`"version": %d`, manifest.FormatVersion)
		return strings.Replace(upgrade.Manifest(keptManifest16()), current, `"version": 17`, 1)
	}
	return keptManifest16()
}

// keptManifest16 is the module of keptManifest in format 16.
func keptManifest16() string {
	tool := func(name, method, class string) string {
		return fmt.Sprintf(`{"name": %q, "description": "Item.", "method": %q, "url": "https://example.com/item", "class": %q,
      "headers": {"X-Key": "$secret.key"}}`, name, method, class)
	}
	return fmt.Sprintf(`{"version": %s, "domains": {"read": ["example.com"]},
  "collections": [{"name": "items", "description": "An item.", "key": "name",
    "schema": {"type": "object", "properties": {"name": {"type": "string"}, "size": {"type": "integer"}}, "required": ["name"]}}],
  "tools": {"http": [%s, %s]}}`, "16", tool("get", "GET", "internal"), tool("put", "POST", "external"))
}

// What an owner keeps in deck across an update.
const (
	keptSecret  = "sk-kept-across-updates"
	keptText    = "What the owner wrote before the update."
	claudeLogin = `{"claudeAiOauth":{"accessToken":"sk-ant-oat01-old","refreshToken":"sk-ant-ort01-old","expiresAt":4102444800000}}`
	codexLogin  = `{"OPENAI_API_KEY":"sk-old"}`
)

// releaseIP is the address of github.com in the test: a public one, bound on the loopback of the test's docker.
const releaseIP = "1.2.3.4"

// TestServerUpdatesFromEveryRelease: a deck of each release with a module, its records, a secret, a document, the
// logins of the CLIs and a paired device takes the image of this tree, or its binary over the air, and keeps them.
func TestServerUpdatesFromEveryRelease(t *testing.T) {
	harness.Needs(t, "DECK_SERVER")
	var images []string
	for _, v := range releases {
		images = append(images, "ghcr.io/teaarte/deck:"+v)
	}
	b := newBare(t, images...)
	for _, v := range releases {
		t.Run(v, func(t *testing.T) { b.as(t).fromImage(v) })
	}
	last := releases[len(releases)-1]
	t.Run("binary "+last, func(t *testing.T) { b.as(t).fromBinary(last) })
}

// fresh leaves the bare docker with no deck, no volume, no key of secrets and latest the image of this tree.
func (b *bare) fresh() {
	b.t.Helper()
	b.in("sh", "-c", `docker ps -aq | xargs -r docker rm -f -v >/dev/null && docker volume prune -af >/dev/null &&
rm -rf /srv/deck/compose.yaml /srv/deck/seccomp.json /srv/deck/deck-box.apparmor /srv/deck/move-to-docker.sh /srv/deck/deck.key &&
docker tag ghcr.io/teaarte/deck:candidate ghcr.io/teaarte/deck:latest`)
}

// rollback goes back to the image of v by docs/install.md, "Restoring a snapshot", and puts back the plain secrets the
// seal kept: the older image refuses the migrated base naming those steps, then finds what it kept.
func (b *bare) rollback(cookie, v string) {
	t := b.t
	t.Helper()
	b.compose("stop", "deck")
	b.write("/srv/deck/compose.override.yaml", "services:\n  deck:\n    image: ghcr.io/teaarte/deck:"+v+"\n")
	defer b.in("rm", "-f", "/srv/deck/compose.override.yaml")
	b.compose("up", "-d", "deck")
	harness.UntilWithin(t, 4*time.Minute, "deck of "+v+" to refuse the base a newer deck migrated", func() bool {
		logs := b.compose("logs", "deck")
		return strings.Contains(logs, "a newer deck") && strings.Contains(logs, "Restoring a snapshot")
	})
	b.compose("stop", "deck")
	run := []string{"run", "--rm", "--no-deps", "--user", "deck", "--entrypoint"}
	var snap, plain string
	for _, f := range strings.Fields(b.compose(append(run, "ls", "deck", "/var/lib/deck/state/backups")...)) {
		if strings.HasPrefix(f, "update-") && strings.HasSuffix(f, ".tar.gz") {
			snap = max(snap, f)
		}
		if strings.HasPrefix(f, "secrets-") && strings.HasSuffix(f, ".tar.gz") {
			plain = max(plain, f)
		}
	}
	if snap == "" {
		t.Fatal("the update kept the base before it in backups/update-<time>.tar.gz")
	}
	if plain == "" {
		t.Fatal("the seal kept the plain secrets in backups/secrets-<time>.tar.gz")
	}
	b.compose(append(run, "sh", "deck", "-c", "cd /var/lib/deck && rm -f state/deck.db state/deck.db-wal state/deck.db-shm && tar -xzf state/backups/"+snap+" state/deck.db"+
		" && rm -rf /tmp/plain && mkdir /tmp/plain && tar -xzf state/backups/"+plain+" -C /tmp/plain && rm -rf state/secrets state/keys"+
		" && for d in secrets keys; do [ ! -d /tmp/plain/state/$d ] || mv /tmp/plain/state/$d state/; done")...)
	b.compose("up", "-d")
	var ver struct{ Version string }
	harness.UntilWithin(t, 4*time.Minute, "deck of "+v+" to answer again on the base it had", func() bool {
		out, ok := b.try(cookie, "deck.version_get", map[string]any{})
		return ok && json.Unmarshal(out, &ver) == nil && ver.Version == v
	})
	b.kept(cookie, false)
	b.compose("stop", "deck")
}

// fromImage: a deck of release v, from compose.yaml and its two files of v as its owners downloaded them, takes the
// image of this tree by install.sh, which makes the key of secrets; deck seals the plain secrets. spec: DATA-011
func (b *bare) fromImage(v string) {
	b.t.Logf("update from %s", v)
	b.fresh()
	for _, f := range []string{"compose.yaml", "seccomp.json", "deck-box.apparmor"} {
		b.in("wget", "-q", "-O", "/srv/deck/"+f, "https://raw.githubusercontent.com/teaarte/deck/"+v+"/"+f)
	}
	b.in("docker", "tag", "ghcr.io/teaarte/deck:"+v, "ghcr.io/teaarte/deck:latest")
	b.compose("up", "-d")
	if v == "v0.2.0" {
		// deck pair of v0.2.0 as root wrote a code its deck did not read; its owners ran it as deck.
		b.pairAs = "deck"
	}
	cookie := b.signIn()
	b.pairAs = ""
	b.keep(cookie, v)
	held := b.held(cookie, v)
	b.logins()
	b.codex("deck", home.Layout(b.home).Login("codex"))

	b.in("docker", "tag", "ghcr.io/teaarte/deck:candidate", "ghcr.io/teaarte/deck:latest")
	if out := b.install("DECK_DIR=/srv/deck"); !strings.Contains(out, "made the key of secrets") {
		b.t.Fatalf("install.sh makes the key of secrets on an update from %s:\n%s", v, out)
	}
	b.updated(cookie, v)
	b.kept(cookie, true)
	b.rights(cookie, held)
	b.health(cookie, "sandbox", "ok")
	b.call(cookie, "deck.provider_check", map[string]any{"provider": "codex"})
	b.health(cookie, "provider:codex", "ok")
	if state, errText, out := b.script(cookie); state != "done" || out.State || out.Deck != 200 {
		b.t.Fatalf("the script runs in its box: %s %s %+v", state, errText, out)
	}
	b.devices(cookie)
	b.calm()
	if v == releases[len(releases)-1] {
		b.rollback(cookie, v)
	}
}

// fromBinary: the binary of release v, the key it trusts aside, installs the one of this tree from a signed release at
// github.com; with no key of secrets it refuses to start, says why, and the old one comes back. spec: DATA-011
func (b *bare) fromBinary(v string) {
	t := b.t
	t.Logf("update from %s, its binary over the air", v)
	b.fresh()
	variant := "deck-linux-" + runtime.GOARCH + "-tailnet"
	dir := t.TempDir()
	b.in("mkdir", "-p", "/srv/rel/www/teaarte/deck/releases/latest/download", "/srv/bin", "/srv/home")
	got := map[string][]byte{}
	for _, f := range []string{variant, release.List, release.Signature} {
		b.in("wget", "-q", "-O", "/srv/rel/"+f, "https://github.com/teaarte/deck/releases/download/"+v+"/"+f)
		b.host("docker", "cp", b.name+":/srv/rel/"+f, filepath.Join(dir, f))
		raw, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			t.Fatal(err)
		}
		got[f] = raw
	}
	list, err := release.Read(release.Key(), got[release.List], got[release.Signature])
	if err != nil || list.Version != v {
		t.Fatalf("the signed list of %s: %+v %v", v, list, err)
	}
	if f, ok := list.File(variant); !ok || f.SHA256 != sum(got[variant]) {
		t.Fatalf("%s of %s is the one of its signed list: %+v", variant, v, f)
	}
	// The one change to the released binary: it trusts the key of the test, the key of releases being a secret.
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	theirs, ours := []byte(base64.StdEncoding.EncodeToString(release.Key())), []byte(base64.StdEncoding.EncodeToString(pub))
	if n := bytes.Count(got[variant], theirs); n != 1 {
		t.Fatalf("the binary of %s holds the key of releases once, not %d times", v, n)
	}
	old := bytes.Replace(got[variant], theirs, ours, 1)
	b.put("/srv/bin/deck", old)

	files := release.Files{Version: candidateVersion}
	for _, tags := range []string{"", "tailnet"} {
		name := strings.TrimSuffix("deck-linux-"+runtime.GOARCH+"-"+tags, "-")
		out := filepath.Join(dir, name)
		// As release.yml builds it.
		cmd := exec.Command("go", "build", "-ldflags", "-s -w -X deck2/internal/release.Version="+candidateVersion, "-o", out, "./cmd/deck")
		cmd.Dir = harness.Root
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+runtime.GOARCH)
		if o, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", name, err, o)
		}
		raw, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		files.Files = append(files.Files, release.File{Name: name, Size: int64(len(raw)), SHA256: sum(raw)})
		b.put("/srv/rel/www/teaarte/deck/releases/latest/download/"+name, raw)
	}
	signed, sig, err := release.Sign(key, files)
	if err != nil {
		t.Fatal(err)
	}
	b.put("/srv/rel/www/teaarte/deck/releases/latest/download/"+release.List, signed)
	b.put("/srv/rel/www/teaarte/deck/releases/latest/download/"+release.Signature, sig)

	cert, certKey := selfSigned(t, "github.com")
	b.write("/srv/rel/cert.pem", cert)
	b.write("/srv/rel/key.pem", certKey)
	b.write("/srv/rel/Caddyfile", "{\n\tadmin off\n\tauto_https off\n}\nhttps://github.com:443 {\n\tbind "+releaseIP+
		"\n\ttls /srv/rel/cert.pem /srv/rel/key.pem\n\troot * /srv/rel/www\n\tfile_server\n}\n")
	b.in("ip", "addr", "add", releaseIP+"/32", "dev", "lo")
	b.in("docker", "run", "-d", "--name", "github", "--network", "host", "-v", "/srv/rel:/srv/rel:ro", b.caddy,
		"caddy", "run", "--config", "/srv/rel/Caddyfile", "--adapter", "caddyfile")
	uid := strings.TrimSpace(b.in("docker", "run", "--rm", "--entrypoint", "id", "ghcr.io/teaarte/deck:candidate", "-u", "deck"))
	b.in("chown", "-R", uid, "/srv/bin", "/srv/home")
	b.in("chmod", "755", "/srv/bin/deck")
	// deck as a binary on a machine of its owner: its own folder, loopback, no image; the image only lends its programs.
	// Restarted when it falls, as a service of the machine is.
	b.in("docker", "run", "-d", "--name", "deck-bin", "--restart", "on-failure", "--network", "host", "--add-host", "github.com:"+releaseIP, "-u", "deck",
		"-e", "DECK_HOME=/srv/home", "-e", "DECK_IMAGE=", "-e", "DECK_PUBLIC=", "-e", "DECK_PROXY=", "-e", "DECK_ADDR=127.0.0.1:7700",
		"-v", "/srv/bin:/srv/bin", "-v", "/srv/home:/srv/home", "-v", "/srv/rel/cert.pem:/etc/ssl/certs/ca-certificates.crt:ro",
		"--entrypoint", "/srv/bin/deck", "ghcr.io/teaarte/deck:candidate")
	b.ctr, b.exe, b.home, b.origin = "deck-bin", "/srv/bin/deck", "/srv/home", "http://deck.localhost:7700"
	cookie := b.signIn()
	b.keep(cookie, v)
	held := b.held(cookie, v)
	b.logins()
	var ver struct {
		Version, Variant, Latest string
		Newer                    bool
	}
	_ = json.Unmarshal(b.must(cookie, "deck.version_get", map[string]any{}), &ver)
	if ver.Version != v || ver.Variant != variant {
		t.Fatalf("the binary of %s says it is %+v", v, ver)
	}
	_ = json.Unmarshal(b.must(cookie, "deck.update_check", map[string]any{}), &ver)
	if ver.Latest != candidateVersion || !ver.Newer {
		t.Fatalf("the binary of %s finds the release of this tree: %+v", v, ver)
	}
	b.must(cookie, "deck.update_install", map[string]any{})
	harness.UntilWithin(t, 4*time.Minute, "the binary of this tree to refuse to start without the key of secrets and say why", func() bool {
		return strings.Contains(b.logs(), "no key of secrets at /home/deck/.config/deck/secrets.key")
	})
	back := false
	defer func() {
		if !back {
			logs := b.logs()
			t.Logf("the log of deck:\n%s", logs[max(0, len(logs)-4000):])
		}
	}()
	harness.UntilWithin(t, 4*time.Minute, "deck to go back to the binary of "+v, func() bool {
		out, ok := b.try(cookie, "deck.version_get", map[string]any{})
		back = ok && json.Unmarshal(out, &ver) == nil && ver.Version == v
		return back
	})
	if in := strings.Fields(b.in("sha256sum", "/srv/bin/deck")); len(in) == 0 || in[0] != sum(old) {
		t.Fatalf("the binary in place is the one of %s again: %v", v, in)
	}
	harness.Until(t, "the binary before the update and the mark of the update to go once the old one serves", func() bool {
		return b.deck("deck", "sh", "-c", "test ! -e /srv/bin/deck.old && test ! -e "+home.Layout(b.home).Update()).Run() == nil
	})
	b.kept(cookie, false)
	b.rights(cookie, held)
	b.devices(cookie)
	b.calm()
}

// put writes a file of the bare docker.
func (b *bare) put(path string, data []byte) {
	b.t.Helper()
	cmd := exec.Command("docker", "exec", "-i", b.name, "sh", "-c", "cat > "+path)
	cmd.Stdin = bytes.NewReader(data)
	if out, err := cmd.CombinedOutput(); err != nil {
		b.t.Fatalf("put %s: %v\n%s", path, err, out)
	}
}

// keep puts in a deck of version v what its owner keeps: a module with records, a secret it names and a document.
func (b *bare) keep(cookie, v string) {
	b.t.Helper()
	b.must(cookie, "deck.project_create", map[string]any{"name": "kept", "manifest": keptManifest(v)})
	b.must(cookie, "deck.record_upsert", map[string]any{"project": "kept", "collection": "items",
		"records": "{\"name\": \"first\", \"size\": 1}\n{\"name\": \"second\", \"size\": 2}"})
	b.must(cookie, "deck.secret_set", map[string]any{"project": "kept", "name": "key", "value": keptSecret})
	b.must(cookie, "deck.document_save", map[string]any{"project": "kept", "name": "notes/plan.md", "kind": "doc", "text": keptText})
}

// logins signs the CLIs in where the sign-in of v0.2 left them, not where this tree looks: a move would show.
func (b *bare) logins() {
	b.t.Helper()
	b.write(b.home+"/agents/claude/login/.credentials.json", claudeLogin, "deck")
	b.write(b.home+"/agents/codex/login/auth.json", codexLogin, "deck")
}

// updated waits for deck of this tree to answer in place of the one of version v.
func (b *bare) updated(cookie, v string) {
	b.t.Helper()
	var ver struct{ Version string }
	harness.UntilWithin(b.t, 4*time.Minute, "deck of this tree to answer in place of "+v, func() bool {
		out, ok := b.try(cookie, "deck.version_get", map[string]any{})
		return ok && json.Unmarshal(out, &ver) == nil && ver.Version != "" && ver.Version != v
	})
	b.t.Logf("updated from %s to %s", v, ver.Version)
}

// kept checks that deck keeps what keep and logins put in, its secret sealed by the key beside compose.yaml or plain.
func (b *bare) kept(cookie string, sealed bool) {
	t := b.t
	t.Helper()
	var items []struct {
		Data struct {
			Name string
			Size int
		}
	}
	_ = json.Unmarshal(b.must(cookie, "deck.records_list", map[string]any{"project": "kept", "collection": "items"}), &items)
	var names []string
	for _, it := range items {
		names = append(names, fmt.Sprint(it.Data.Name, it.Data.Size))
	}
	if slices.Sort(names); !slices.Equal(names, []string{"first1", "second2"}) {
		t.Fatalf("the records of the module are kept: %v", names)
	}
	var secrets []struct {
		Name string
		Set  bool
	}
	_ = json.Unmarshal(b.must(cookie, "deck.secrets_list", map[string]any{"project": "kept"}), &secrets)
	if len(secrets) != 1 || secrets[0].Name != "key" || !secrets[0].Set {
		t.Fatalf("the secret the module names is set: %+v", secrets)
	}
	if v := b.secret(sealed); v != keptSecret {
		t.Fatalf("the secret keeps its value: %q", v)
	}
	if doc := b.must(cookie, "deck.document_get", map[string]any{"project": "kept", "name": "notes/plan.md"}); !strings.Contains(string(doc), keptText) {
		t.Fatalf("the document is kept: %s", doc)
	}
	l := home.Layout(b.home)
	if logins := b.sh("deck", "cat "+filepath.Join(l.Login("claude"), ".credentials.json")+" "+filepath.Join(l.Login("codex"), "auth.json")); !strings.Contains(logins, "sk-ant-ort01-old") ||
		!strings.Contains(logins, "sk-old") {
		t.Fatalf("the logins of the CLIs are kept:\n%s", logins)
	}
}

// secret is the value of the kept secret as it lies in deck's folder, opened by the key beside compose.yaml when sealed.
func (b *bare) secret(sealed bool) string {
	t := b.t
	t.Helper()
	path := strings.TrimSpace(b.sh("deck", "find "+home.Layout(b.home).State()+"/secrets -path '*/kept/key'"))
	raw := b.sh("deck", "cat "+path)
	if got := strings.HasPrefix(raw, "deck-sealed "); got != sealed {
		t.Fatalf("the secret lies sealed %v, want %v: %q", got, sealed, raw)
	}
	if !sealed {
		return strings.TrimSpace(raw)
	}
	keyFile := filepath.Join(t.TempDir(), "deck.key")
	dir := t.TempDir()
	ws, err := strconv.ParseInt(filepath.Base(filepath.Dir(filepath.Dir(path))), 10, 64)
	if err != nil {
		t.Fatalf("the secret lies in the folder of a workspace: %s", path)
	}
	l := home.Layout(dir)
	if err := errors.Join(os.WriteFile(keyFile, []byte(b.in("cat", "/srv/deck/deck.key")), 0o600),
		os.MkdirAll(filepath.Join(l.Secrets(ws), "kept"), 0o700), os.WriteFile(filepath.Join(l.Secrets(ws), "kept", "key"), []byte(raw), 0o600)); err != nil {
		t.Fatal(err)
	}
	key, err := secrets.KeyAt(keyFile, dir)
	if err != nil {
		t.Fatal(err)
	}
	v, err := (&secrets.Service{Home: l, Sealer: key}).Read(ws, "kept", "key")
	if err != nil {
		t.Fatalf("the sealed secret opens by the key beside compose.yaml: %v", err)
	}
	return v
}

// held are the rights the module of a release of format 17 holds before the update, by "right subject"; nil before it.
func (b *bare) held(cookie, v string) map[string]string {
	b.t.Helper()
	if !format17(v) {
		return nil
	}
	return b.rightsOf(cookie)
}

// rightsOf are the answers to the rights of the kept module, by "right subject".
func (b *bare) rightsOf(cookie string) map[string]string {
	var rows []struct{ Right, Who, Subject, Answer string }
	_ = json.Unmarshal(b.must(cookie, "deck.rights_list", map[string]any{"project": "kept"}), &rows)
	got := map[string]string{}
	for _, r := range rows {
		got[r.Right+" "+r.Subject] = r.Answer
	}
	return got
}

// rights checks the manifest is of the current format and the rights its old fields stood for, or from a release of
// format 17 the rights held before: what the owner granted is always, the external tool never allowed asks at first use.
func (b *bare) rights(cookie string, held map[string]string) {
	t := b.t
	t.Helper()
	var doc struct{ Text string }
	_ = json.Unmarshal(b.must(cookie, "deck.document_get", map[string]any{"project": "kept", "name": "manifest.json"}), &doc)
	if !strings.Contains(doc.Text, fmt.Sprintf(`"version": %d`, manifest.FormatVersion)) || strings.Contains(doc.Text, `"domains"`) ||
		strings.Contains(doc.Text, `"class"`) {
		t.Fatalf("the manifest of the module is of format %d: %s", manifest.FormatVersion, doc.Text)
	}
	got := b.rightsOf(cookie)
	want := map[string]string{"network example.com": "always", "data get": "always", "send put": ""}
	if held != nil {
		want = held
	}
	if !maps.Equal(got, want) {
		t.Fatalf("the module holds the rights its old manifest stood for, %v: %v", want, got)
	}
}

// devices checks that the device paired before the update stays signed in and deck pair pairs another.
func (b *bare) devices(cookie string) {
	t := b.t
	t.Helper()
	count := func(c string) int {
		var ds []struct{ Name string }
		_ = json.Unmarshal(b.must(c, "deck.devices_list", map[string]any{}), &ds)
		n := 0
		for _, d := range ds {
			if d.Name == "server test" {
				n++
			}
		}
		return n
	}
	before := count(cookie)
	if before == 0 {
		t.Fatal("the device paired before the update is listed")
	}
	if after := count(b.pair()); after != before+1 {
		t.Fatalf("deck pair pairs another device: %d, then %d", before, after)
	}
}

// calm checks that deck did not panic.
func (b *bare) calm() {
	b.t.Helper()
	if logs := b.logs(); strings.Contains(logs, "panic") {
		b.t.Fatalf("deck panicked:\n%s", logs)
	}
}

func sum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// selfSigned is a certificate of host that is its own authority, and its key, in PEM.
func selfSigned(t *testing.T, host string) (cert, key string) {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: host}, DNSNames: []string{host},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	kb, err := x509.MarshalECPrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}))
}
