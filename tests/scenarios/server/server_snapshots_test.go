package server

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"deck2/internal/app"
	deckhome "deck2/internal/home"
	"deck2/internal/release"
	"deck2/internal/store"
	"deck2/tests/harness"
)

func TestDailySnapshotKeepsTheNewestSeven(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	backups := func() int {
		m, _ := filepath.Glob(filepath.Join(deckhome.Layout(e.App.Cfg.Home).State(), "backups", "deck-*.tar.gz"))
		return len(m)
	}
	e.Tick()
	if n := backups(); n != 1 {
		t.Fatalf("the first sweep takes a snapshot: %d", n)
	}
	e.Clock.Add(23 * time.Hour)
	e.Tick()
	if n := backups(); n != 1 {
		t.Fatalf("one snapshot a day: %d", n)
	}
	for range 9 {
		e.Clock.Add(24 * time.Hour)
		e.Tick()
	}
	if n := backups(); n != 7 {
		t.Fatalf("the newest seven stay: %d", n)
	}
	if h := e.WaitHealth("disk", ""); h.Error+h.Text == "" {
		t.Fatalf("the disk health shows files and free space: %+v", h)
	}
}

func TestFilesOfDeletedRecordsGoInTheDailyCleanup(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	e.Project("files", harness.ScriptManifest("make", "", ""))
	e.SaveScript("files", "scripts/main.py", harness.PythonLib+`
st, out = deck("deck.record_upsert", {"collection": "items", "records": json.dumps({"name": "a"})})
open(os.path.join(os.environ["DECK_RESULTS"], "f.txt"), "w").write("f")
print(json.dumps({"files": [{"path": "f.txt", "record": out["ids"][0]}]}))
`)
	if p := e.WaitState(e.Start("files", "make", nil), "done", "error"); p.State != "done" {
		t.Fatalf("the script binds a file: %+v", p)
	}
	path := filepath.Join(deckhome.Layout(e.App.Cfg.Home).State(), "files", "1")
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	e.Must("deck.collection_delete", map[string]any{"project": "files", "collection": "items"}, nil)
	e.Tick()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the file of a deleted record is removed: %v", err)
	}
}

func TestAHandSnapshotDoesNotPutOffTheDailyCleanup(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	e.Project("docs", harness.FilesManifest())
	e.Tick()
	e.Upload("docs", "left.txt", "text/plain", "left")
	e.Clock.Add(24*time.Hour + 30*time.Minute)
	e.Must("deck.snapshot_create", nil, nil)
	e.Clock.Add(time.Hour)
	e.Tick()
	var uploads int
	var listed []struct {
		OwnerKind string `json:"owner_kind"`
	}
	e.Must("deck.files_list", nil, &listed)
	for _, f := range listed {
		if f.OwnerKind == "upload" {
			uploads++
		}
	}
	if uploads != 0 {
		t.Fatalf("the cleanup runs a day after the last one, whatever snapshot came between: %d uploads left", uploads)
	}
}

const manyFilesScript = harness.PythonLib + `
files = []
for i in range(40):
    st, out = deck("deck.record_upsert", {"collection": "items", "records": json.dumps({"name": "r%d" % i})})
    with open(os.path.join(os.environ["DECK_RESULTS"], "f%d.bin" % i), "wb") as f:
        f.write(os.urandom(256 << 10))
    files.append({"path": "f%d.bin" % i, "record": out["ids"][0]})
print(json.dumps({"files": files}))
`

func TestASnapshotHoldsEveryFileItsBaseNames(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("many", harness.ScriptManifest("make", "", ""))
	e.SaveScript("many", "scripts/main.py", manyFilesScript)
	if p := e.WaitState(e.Start("many", "make", nil), "done", "error"); p.State != "done" {
		t.Fatalf("seed: %+v", p)
	}
	var recs []struct{ ID int64 }
	e.Must("deck.records_list", map[string]any{"project": "many", "collection": "items", "limit": 100}, &recs)
	for round := range 5 {
		var path struct{ Path string }
		done := make(chan string, 1)
		go func() {
			code, out := e.Call("deck.snapshot_create", nil)
			_ = json.Unmarshal(out, &path)
			done <- fmt.Sprint(code, " ", string(out))
		}()
		for _, r := range recs[round*8 : round*8+8] {
			e.Must("deck.record_delete", map[string]any{"record": r.ID}, nil)
		}
		if got := <-done; path.Path == "" {
			t.Fatalf("round %d: the snapshot is taken while records go: %s", round, got)
		}
		named, stored := snapshotFiles(t, path.Path)
		for _, id := range named {
			if !stored["state/files/"+id] {
				t.Fatalf("round %d: the base of the snapshot names file %s, the archive lacks it", round, id)
			}
		}
	}
}

// snapshotFiles reads a snapshot: the file ids its base names and the entries of the archive.
func snapshotFiles(t *testing.T, path string) ([]string, map[string]bool) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	stored := map[string]bool{}
	dbPath := filepath.Join(t.TempDir(), "deck.db")
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		stored[h.Name] = true
		if h.Name == "state/deck.db" {
			out, _ := os.Create(dbPath)
			_, _ = io.Copy(out, tr)
			_ = out.Close()
		}
	}
	conn, err := sql.Open("sqlite", "file:"+dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	rows, err := conn.Query(`SELECT id FROM file WHERE owner_kind = 'record'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var named []string
	for rows.Next() {
		var id int64
		_ = rows.Scan(&id)
		named = append(named, fmt.Sprint(id))
	}
	return named, stored
}

// TestSnapshotsBeforeDeletesKeepTheirOwnTurn: snapshots taken before deleting projects rotate among themselves
// and never push out the daily ones.
func TestSnapshotsBeforeDeletesKeepTheirOwnTurn(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	backups := func(pattern string) int {
		m, _ := filepath.Glob(filepath.Join(deckhome.Layout(e.App.Cfg.Home).State(), "backups", pattern))
		return len(m)
	}
	e.Tick()
	for i := range 9 {
		e.Clock.Add(time.Minute)
		name := fmt.Sprintf("p%d", i)
		e.Project(name, harness.PlainManifest)
		e.Must("deck.project_delete", map[string]any{"project": name}, nil)
	}
	if n := backups("deck-*.tar.gz"); n != 1 {
		t.Fatalf("the daily snapshot stays after nine deletes: %d", n)
	}
	if n := backups("*.tar.gz"); n != 8 {
		t.Fatalf("the newest seven snapshots before a delete stay beside it: %d", n)
	}
	var list []struct {
		Name    string
		TakenAt string `json:"taken_at"`
	}
	e.Must("deck.snapshots_list", nil, &list)
	if len(list) != 8 || list[0].TakenAt == "" {
		t.Fatalf("the journal lists both kinds with their time: %+v", list)
	}
}

// TestASnapshotBeforeADeleteHoldsOnlyThatProject: the snapshot before a delete keeps the base, the stored files and
// the data folder of the deleted project, and nothing of the other projects.
func TestASnapshotBeforeADeleteHoldsOnlyThatProject(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	h := deckhome.Layout(e.App.Cfg.Home)
	stored := map[string]string{}
	for _, name := range []string{"keep", "gone"} {
		id := e.Project(name, harness.PlainManifest)
		if err := os.MkdirAll(h.Data(id), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(h.Data(id), name+".txt"), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
		stored[name] = fmt.Sprint(e.Upload(name, name+".bin", "application/octet-stream", name))
	}
	var out struct{ Snapshot string }
	e.Must("deck.project_delete", map[string]any{"project": "gone"}, &out)
	_, entries := snapshotFiles(t, out.Snapshot)
	var data []string
	for name := range entries {
		if strings.HasSuffix(name, ".txt") {
			data = append(data, filepath.Base(name))
		}
	}
	if !entries["state/deck.db"] || !entries["state/files/"+stored["gone"]] || entries["state/files/"+stored["keep"]] ||
		len(data) != 1 || data[0] != "gone.txt" {
		t.Fatalf("the snapshot holds the base and the files of the deleted project only: %v", entries)
	}
}

// TestADailySnapshotSkipsAFileItCannotReadAndSaysSo: a file of a data folder the snapshot cannot read is left out
// with a warning in health, the rest is kept; a snapshot that fails is an error in health, not only in the log.
func TestADailySnapshotSkipsAFileItCannotReadAndSaysSo(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	e.Project("notes", harness.IdeasManifest)
	h := deckhome.Layout(e.App.Cfg.Home)
	data, _ := filepath.Glob(filepath.Join(h.Projects(), "*", "data"))
	if len(data) == 0 {
		data = []string{filepath.Join(h.Projects(), "1", "data")}
	}
	if err := os.MkdirAll(data[0], 0o700); err != nil {
		t.Fatal(err)
	}
	locked := filepath.Join(data[0], "locked.bin")
	if err := os.WriteFile(locked, []byte("x"), 0o000); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() == 0 {
		t.Skip("root reads a file of mode 000")
	}
	if err := os.WriteFile(filepath.Join(data[0], "kept.txt"), []byte("kept"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.Tick()
	snaps, _ := filepath.Glob(filepath.Join(h.Backups(), "deck-*.tar.gz"))
	if len(snaps) != 1 {
		t.Fatalf("one unreadable file does not stop the daily snapshot: %v", snaps)
	}
	_, stored := snapshotFiles(t, snaps[0])
	kept := false
	for name := range stored {
		kept = kept || filepath.Base(name) == "kept.txt"
	}
	if !kept {
		t.Fatalf("the rest of the data folder is in the snapshot: %v", stored)
	}
	if row := e.WaitHealth("snapshot", "warning"); !strings.Contains(row.Error, "locked.bin") {
		t.Fatalf("the health of snapshots names the file left out: %+v", row)
	}
	_ = os.Chmod(locked, 0o600)

	if err := os.RemoveAll(h.Backups()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.Backups(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e.Clock.Add(25 * time.Hour)
	e.Tick()
	if row := e.WaitHealth("snapshot", "error"); row.Error == "" {
		t.Fatalf("a snapshot that fails says why in health: %+v", row)
	}
	_ = os.Remove(h.Backups())
	left := filepath.Join(h.Backups(), ".files-crashed")
	if err := os.MkdirAll(left, 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(left, "7"), []byte("a file the owner deleted"), 0o600)
	e.Clock.Add(time.Hour)
	e.Tick()
	e.WaitHealth("snapshot", "ok")
	if _, err := os.Stat(left); err == nil {
		t.Fatal("the links a snapshot cut short by a crash left go with the next snapshot")
	}
}

// TestSnapshotsKeepToTheirBudget: a snapshot leaves out caches and big data files past half the budget, saying how
// much in health, and the oldest go until all fit the budget; a budget that keeps one daily snapshot is a warning.
func TestSnapshotsKeepToTheirBudget(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithConfig(func(c *app.Config) { c.SnapshotBudget = 4 << 20 }))
	h := deckhome.Layout(e.App.Cfg.Home)
	id := e.Project("notes", harness.PlainManifest)
	data := h.Data(id)
	random := make([]byte, 3<<20)
	_, _ = rand.Read(random)
	for name, body := range map[string][]byte{"keep.txt": []byte("kept"), ".cache/x.bin": random, "uv-cache/y": []byte("y"), "big.bin": random} {
		_ = os.MkdirAll(filepath.Dir(filepath.Join(data, name)), 0o700)
		if err := os.WriteFile(filepath.Join(data, name), body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.MkdirAll(h.Backups(), 0o700)
	old := filepath.Join(h.Backups(), "deck-20200101T000000.tar.gz")
	if err := os.WriteFile(old, make([]byte, 4<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(old, time.Now().Add(-time.Hour), time.Now().Add(-time.Hour))
	var out struct{ Path string }
	e.Must("deck.snapshot_create", nil, &out)
	paths := []string{out.Path}
	_, entries := snapshotFiles(t, paths[0])
	var kept []string
	for name := range entries {
		if strings.Contains(name, "/data/") {
			kept = append(kept, filepath.Base(name))
		}
	}
	if len(kept) != 1 || kept[0] != "keep.txt" {
		t.Fatalf("the snapshot keeps the data but caches and big files: %v", kept)
	}
	if row := e.WaitHealth("snapshot", "warning"); !strings.Contains(row.Error, "without 3 MB") || !strings.Contains(row.Error, "keeps fewer than two daily snapshots") {
		t.Fatalf("health says how much was left out and that the budget keeps one daily snapshot: %+v", row)
	}
	left, _ := filepath.Glob(filepath.Join(h.Backups(), "*.tar.gz"))
	total := int64(0)
	for _, p := range left {
		fi, _ := os.Stat(p)
		total += fi.Size()
	}
	if total > 4<<20 || !slices.Contains(left, paths[0]) || slices.Contains(left, old) {
		t.Fatalf("the snapshots fit the budget and the newest stays: %v %d", left, total)
	}
}

// TestTheBudgetOfSnapshotsKeepsTheSnapshotBeforeADelete: daily snapshots that outgrow the budget push out older daily
// ones, never the snapshot before a delete, the one way back to a deleted project; health says the budget is tight.
func TestTheBudgetOfSnapshotsKeepsTheSnapshotBeforeADelete(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock(), harness.WithConfig(func(c *app.Config) { c.SnapshotBudget = 4 << 20 }))
	h := deckhome.Layout(e.App.Cfg.Home)
	e.Tick()
	e.Project("gone", harness.PlainManifest)
	e.Clock.Add(time.Minute)
	e.Must("deck.project_delete", map[string]any{"project": "gone"}, nil)
	before, _ := filepath.Glob(filepath.Join(h.Backups(), "deleted-*.tar.gz"))
	if len(before) != 1 {
		t.Fatalf("a snapshot before the delete: %v", before)
	}
	id := e.Project("notes", harness.PlainManifest)
	random := make([]byte, 1900<<10)
	_, _ = rand.Read(random)
	if err := errors.Join(os.MkdirAll(h.Data(id), 0o700), os.WriteFile(filepath.Join(h.Data(id), "a.bin"), random, 0o600)); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		e.Clock.Add(25 * time.Hour)
		e.Tick()
		if m, _ := filepath.Glob(filepath.Join(h.Backups(), "deck-"+e.Clock.Now().UTC().Format("20060102")+"*.tar.gz")); len(m) != 1 {
			t.Fatalf("the daily snapshot of the day: %v", m)
		}
	}
	after, _ := filepath.Glob(filepath.Join(h.Backups(), "deleted-*.tar.gz"))
	all, _ := filepath.Glob(filepath.Join(h.Backups(), "*.tar.gz"))
	if !slices.Equal(after, before) {
		t.Fatalf("the snapshot before the delete stays after two days: %v", all)
	}
	if row := e.WaitHealth("snapshot", "warning"); !strings.Contains(row.Error, "keeps fewer than two daily snapshots") {
		t.Fatalf("health says the budget keeps one daily snapshot: %+v", row)
	}
}

// TestTheDiskRowNamesTheBaseItsLargestTablesAndTheSnapshots: the row of the disk says what grows besides files: the
// base with its largest tables and the snapshots.
func TestTheDiskRowNamesTheBaseItsLargestTablesAndTheSnapshots(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	e.Tick()
	e.App.Snapshots.CheckDisk(context.Background(), e.Clock.Now().Add(time.Hour))
	row := e.WaitHealth("disk", "ok")
	m := regexp.MustCompile(`^base: (\d+) MB, the largest tables in MB: (\w+ \d+, \w+ \d+, \w+ \d+); snapshots: (\d+) MB, files: \d+ MB, free: \d+ MB; modules: \d+ MB, caches of them: \d+ MB, by module in MB: master 0; runs: \d+ MB$`).FindStringSubmatch(row.Text)
	if m == nil || m[1] == "0" && m[3] == "0" {
		t.Fatalf("the disk row names the base, its three largest tables and the snapshots: %q", row.Text)
	}
}

// TestARunPastHalfAYearKeepsTheStartOfItsInputAndResult: the daily cleanup cuts the input and result of a run that
// ended more than 180 days ago to their start; a newer run and the revisions of documents stay whole.
func TestARunPastHalfAYearKeepsTheStartOfItsInputAndResult(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	p := e.Project("notes", harness.PlainManifest)
	long := strings.Repeat("a", 3000)
	big, _ := json.Marshal(map[string]string{"text": long})
	e.Must("deck.document_save", map[string]any{"project": "notes", "name": "notes.md", "kind": "doc", "text": long}, nil)
	for _, at := range []time.Time{e.Clock.Now().Add(-200 * 24 * time.Hour), e.Clock.Now().Add(-100 * 24 * time.Hour)} {
		// Runs that ended long ago, as months of a schedule leave them.
		e.SQL(`INSERT INTO process (project_id, command, kind, state, input, result, started_at, finished_at) VALUES (?, 'work', 'agent', 'done', ?, ?, ?, ?)`,
			p, string(big), string(big), store.Time(at), store.Time(at))
	}
	// The revision of the document, as old as the old run.
	e.SQL(`UPDATE document_revision SET created_at = ?`, store.Time(e.Clock.Now().Add(-200*24*time.Hour)))
	// The first pass after the update only lists; the next day's pass cuts.
	e.Tick()
	e.Clock.Add(25 * time.Hour)
	e.Tick()
	var ps []harness.Proc
	e.Must("deck.processes_list", map[string]any{"project": "notes"}, &ps)
	runs := map[int64]struct{ Input, Result map[string]string }{}
	for _, pr := range ps {
		var r struct{ Input, Result map[string]string }
		e.Must("deck.process_get", map[string]any{"process": pr.ID}, &r)
		runs[pr.ID] = r
	}
	if old := runs[1]; len(runs) != 2 || len(old.Input["cut"]) != 500 || len(old.Result["cut"]) != 500 || old.Input["text"] != "" {
		t.Fatalf("the old run keeps the start of its input and result: %+v", runs)
	}
	if newer := runs[2]; newer.Input["text"] != long || newer.Result["text"] != long {
		t.Fatal("a run of a hundred days ago stays whole")
	}
	var doc struct{ Text string }
	if e.Must("deck.document_get", map[string]any{"project": "notes", "name": "notes.md"}, &doc); doc.Text != long {
		t.Fatal("the revisions of documents stay whole")
	}
}

// TestASnapshotCarriesTheSecretsSealed: a snapshot holds the secrets sealed; put back with the same key the calls get
// them, with another key deck does not start, says the key does not match and reveals none. spec: DATA-014, DDATA-012
func TestASnapshotCarriesTheSecretsSealed(t *testing.T) {
	t.Parallel()
	const moduleValue, connValue = "module-value-in-a-snapshot", "sk-connection-value-in-a-snapshot"
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{}`) })
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": "https://api.example/v1", "key": connValue}, nil)
	e.Project("films", harness.Declared(keyManifest(svc.URL, "own")))
	e.Secret("films", "svc", moduleValue)
	var snap struct{ Path string }
	e.Must("deck.snapshot_create", nil, &snap)
	e.Stop()
	held := snapshotEntries(t, snap.Path)
	key, err := os.ReadFile(harness.KeyFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"state/secrets/1/films/svc", "state/keys/1/router"} {
		if !strings.HasPrefix(held[name], "deck-sealed 1 ") {
			t.Fatalf("the snapshot holds %s sealed: %q", name, held[name])
		}
	}
	for name, b := range held {
		if strings.Contains(b, moduleValue) || strings.Contains(b, connValue) || strings.Contains(b, strings.TrimSpace(string(key))) {
			t.Fatalf("no file of the snapshot holds a secret plain or the key of secrets: %s", name)
		}
	}

	// docs/install.md: the snapshot unpacked into deck's folder on another machine, the same key beside it.
	moved := t.TempDir()
	unpack(t, snap.Path, moved)
	e = harness.New(t, harness.WithHome(moved))
	e.Must("films.post", map[string]any{}, nil)
	if r := svc.Requests(); len(r) != 1 || r[0].Header.Get("X-Key") != moduleValue {
		t.Fatalf("the module's call on the new machine gets its secret: %+v", r)
	}
	if got := e.App.Secrets.Key(1, "router"); got != connValue {
		t.Fatalf("the connection on the new machine gets its key: %q", got)
	}
	e.Stop()

	other := t.TempDir()
	unpack(t, snap.Path, other)
	path := filepath.Join(t.TempDir(), "other.key")
	if err := deckhome.WriteFile(path, []byte(app.NewSecretsKey())); err != nil {
		t.Fatal(err)
	}
	wrong, err := app.SecretsKey(path, other)
	if err != nil {
		t.Fatal(err)
	}
	a, err := app.New(app.Config{Home: other, SecretsKey: wrong}, &harness.Fake{})
	if err == nil {
		a.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "the key of secrets does not match") {
		t.Fatalf("deck with another key does not start and says the key does not match: %v", err)
	}
	h := deckhome.Layout(other)
	for name, path := range map[string]string{"state/secrets/1/films/svc": filepath.Join(h.Secrets(1), "films", "svc"), "state/keys/1/router": filepath.Join(h.Keys(1), "router")} {
		if b, err := os.ReadFile(path); err != nil || string(b) != held[name] {
			t.Fatalf("another key reveals no secret and leaves %s sealed: %v", path, err)
		}
	}
}

// TestARollbackPastTheSealingPutsThePlainSecretsBack: an update that sealed plain secrets and did not start goes back
// to the binary and base before it, the secrets plain, whether it migrated the base or not. spec: DATA-011, DATA-014
func TestARollbackPastTheSealingPutsThePlainSecretsBack(t *testing.T) {
	t.Parallel()
	bin := buildDeck(t)
	for _, migrated := range []bool{true, false} {
		t.Run(map[bool]string{true: "migrated", false: "not_migrated"}[migrated], func(t *testing.T) {
			t.Parallel()
			rollBackPastTheSealing(t, bin, migrated)
		})
	}
}

func rollBackPastTheSealing(t *testing.T, bin string, migrated bool) {
	const moduleValue, connValue = "module-value-of-the-older-deck", "sk-connection-value-of-the-older-deck"
	e := harness.New(t)
	h := deckhome.Layout(e.Home)
	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": "https://api.example/v1", "key": "sk-sealed"}, nil)
	e.Project("films", harness.Declared(keyManifest("https://api.example", "own")))
	e.Secret("films", "svc", "sealed")
	module, key := filepath.Join(h.Secrets(1), "films", "svc"), filepath.Join(h.Keys(1), "router")
	// As an older deck kept them: plain files, no workspace sealed.
	for path, value := range map[string]string{module: moduleValue, key: connValue} {
		if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// A base of an older deck: no workspace is marked sealed; migrated, one the update migrates too.
	e.SQL(`DELETE FROM mark WHERE name = 'secrets:sealed'`)
	if migrated {
		olderBase(e)
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "deck")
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
	// The update put in place has started once: it seals the secrets, and never serves.
	pending := release.Pending{Exe: exe, Old: exe + ".old", Version: "v-next", Tried: true}
	if err := os.WriteFile(h.Update(), pending.JSON(), 0o600); err != nil {
		t.Fatal(err)
	}
	e = e.Restart()
	e.Stop()
	for _, path := range []string{module, key} {
		if b, _ := os.ReadFile(path); !strings.HasPrefix(string(b), "deck-sealed 1 ") {
			t.Fatalf("the update sealed %s: %q", path, b)
		}
	}
	if p, ok := release.ReadPending(h.Update()); !ok || (p.Base != "") != migrated || p.Plain == "" {
		t.Fatalf("the update names the base it migrated, and the snapshot it kept before it sealed: %+v", p)
	}

	// The service manager starts deck again: it goes back to the binary before the update.
	cmd := exec.Command(exe, "-addr", "127.0.0.1:0")
	cmd.Env = append(os.Environ(), "DECK_HOME="+e.Home)
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "the deck before the update") {
		t.Fatalf("deck goes back to the binary before the update: %v\n%s", err, out)
	}
	for path, value := range map[string]string{module: moduleValue, key: connValue} {
		if b, _ := os.ReadFile(path); string(b) != value {
			t.Fatalf("%s lies plain again, as the deck before the update reads it: %q", path, b)
		}
	}
	base := harness.OpenBase(t, h.DB())
	defer base.Close()
	var sealed int
	if err := base.QueryRow(`SELECT count(*) FROM mark WHERE name = 'secrets:sealed'`).Scan(&sealed); err != nil || sealed != 0 {
		t.Fatalf("the base is the one before the update, no workspace sealed, so the next update seals again: %d %v", sealed, err)
	}
}

// snapshotEntries are the files of the snapshot at path by name.
func snapshotEntries(t *testing.T, path string) map[string]string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	held := map[string]string{}
	for tr := tar.NewReader(gz); ; {
		hd, err := tr.Next()
		if err == io.EOF {
			return held
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(tr)
		held[hd.Name] = string(b)
	}
}

// unpack puts the snapshot at path into the deck's folder home, as docs/install.md, "Restoring a snapshot", does.
func unpack(t *testing.T, path, home string) {
	t.Helper()
	if out, err := exec.Command("tar", "-xzf", path, "-C", home).CombinedOutput(); err != nil {
		t.Fatalf("unpack the snapshot: %v %s", err, out)
	}
}
