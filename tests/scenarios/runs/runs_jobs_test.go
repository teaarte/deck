package runs

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"deck2/tests/harness"
)

func jobManifest(url string) string {
	return harness.Manifest(fmt.Sprintf(`{"collections": [{"name": "jobs", "description": "A generation job.", "key": "topic",
    "schema": {"type": "object", "properties": {"topic": {"type": "string"}, "job": {"type": "string"}, "status": {"type": "string"}},
      "required": ["topic"]}}],
  "commands": [
    {"name": "start", "title": "Start", "description": "Starts a job and keeps its id.",
     "input": {"type": "object", "properties": {"topic": {"type": "string"}}}, "result": {"type": "object"},
     "executor": {"type": "script", "script": "start"}},
    {"name": "check", "title": "Check", "description": "Checks waiting jobs and downloads what is ready.",
     "result": {"type": "object"}, "executor": {"type": "script", "script": "check"}}],
  "scripts": [{"name": "start", "file": "scripts/start.py", "runtime": "python"},
    {"name": "check", "file": "scripts/check.py", "runtime": "python"}],
  "triggers": [{"command": "check", "cron": "*/5 * * * *"}],
  "tools": {"http": [
    {"name": "create_job", "description": "Starts a job", "method": "POST", "url": "%[1]s/jobs",
     "auth": {"type": "secret", "secret": "svc"}, "input": {"type": "object", "properties": {"topic": {"type": "string"}}}},
    {"name": "job_status", "description": "Job status", "method": "GET", "url": "%[1]s/jobs/{job}",
     "auth": {"type": "secret", "secret": "svc"}, "input": {"type": "object", "properties": {"job": {"type": "string"}}, "required": ["job"]},
     "result": {"type": "object", "properties": {"status": {"type": "string"}}, "required": ["status"]}},
    {"name": "job_file", "description": "Job file", "method": "GET", "url": "%[1]s/jobs/{job}/file",
     "auth": {"type": "secret", "secret": "svc"}, "input": {"type": "object", "properties": {"job": {"type": "string"}}, "required": ["job"]}}]},
  "rights": [{"right": "send", "what": ["create_job"], "why": "starts the jobs you ask for"},
    {"right": "data", "what": ["job_status", "job_file"], "why": "reads its jobs"}]}`, url))
}

const startScript = harness.PythonLib + `
inp = json.load(sys.stdin)
st, job = deck("clips.create_job", {"topic": inp["topic"]})
if st != 200:
    raise SystemExit("create_job: %s %s" % (st, job))
deck("deck.record_upsert", {"collection": "jobs", "records": json.dumps({"topic": inp["topic"], "job": job["id"], "status": "waiting"})})
print(json.dumps({"job": job["id"], "secret_seen": any("tok-123" in v for v in os.environ.values())}))
`

const checkScript = harness.PythonLib + `
st, recs = deck("deck.records_list", {"collection": "jobs", "fields": ["id", "data"]})
files = []
for r in recs:
    d = r["data"]
    if d.get("status") != "waiting":
        continue
    st, s = deck("clips.job_status", {"job": d["job"]})
    if st != 200 or s["status"] != "done":
        continue
    st, f = deck("clips.job_file", {"job": d["job"]})
    d["status"] = "done"
    deck("deck.record_upsert", {"collection": "jobs", "records": json.dumps(d)})
    files.append({"path": f["file"], "record": r["id"]})
print(json.dumps({"files": files}))
`

func TestExternalJobSurvivesARestartAndDownloadsTheFile(t *testing.T) {
	t.Parallel()
	var creates, polls atomic.Int32
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) {
		if r.Header.Get("Authorization") != "Bearer tok-123" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == "POST" && r.URL.Path == "/jobs":
			creates.Add(1)
			harness.JsonReply(w, `{"id": "j1"}`)
		case r.URL.Path == "/jobs/j1":
			if polls.Add(1) == 1 {
				harness.JsonReply(w, `{"status": "running"}`)
			} else {
				harness.JsonReply(w, `{"status": "done"}`)
			}
		case r.URL.Path == "/jobs/j1/file":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("MP4DATA"))
		default:
			http.NotFound(w, r)
		}
	})
	home := t.TempDir()
	clock := &harness.Clock{At: time.Date(2026, 9, 25, 8, 1, 0, 0, time.Local)}
	e := harness.New(t, harness.WithHome(home), harness.WithProvider(&harness.Fake{}), harness.WithClock(clock))
	e.Project("clips", jobManifest(svc.URL))
	e.Grant("clips", "send", "create_job")
	e.Secret("clips", "svc", "tok-123")
	e.SaveScript("clips", "scripts/start.py", startScript)
	e.SaveScript("clips", "scripts/check.py", checkScript)

	started := e.WaitState(e.Start("clips", "start", map[string]any{"topic": "cats"}), "done", "error")
	if started.State != "done" || !strings.Contains(string(started.Result), `"job":"j1"`) || strings.Contains(string(started.Result), `"secret_seen":true`) {
		t.Fatalf("the start script keeps the job id without seeing the secret: %+v", started)
	}
	if got := e.WaitState(e.Start("clips", "check", nil), "done", "error"); got.State != "done" || !strings.Contains(string(got.Result), `"files":[]`) {
		t.Fatalf("a job still running gives no file: %+v", got)
	}
	_ = e.App.Close()

	e2 := harness.New(t, harness.WithHome(home), harness.WithProvider(&harness.Fake{}), harness.WithClock(clock))
	clock.Add(5 * time.Minute)
	e2.App.Scheduler.Tick(context.Background())
	var check harness.Proc
	e2.Until("the scheduled check after the restart", func() bool {
		for _, p := range e2.Procs() {
			if p.Command == "check" && p.Trigger != 0 && (p.State == "done" || p.State == "error") {
				check = p
				return true
			}
		}
		return false
	})
	var recs []struct {
		ID   int64
		Data map[string]any
	}
	e2.Must("deck.records_list", map[string]any{"project": "clips", "collection": "jobs"}, &recs)
	var files []struct {
		Type string
		Size int64
	}
	e2.Must("deck.files_list", map[string]any{"record": recs[0].ID}, &files)
	if check.State != "done" || recs[0].Data["status"] != "done" || len(files) != 1 || files[0].Type != "video/mp4" || files[0].Size != 7 {
		t.Fatalf("after the restart the check downloads the file to the record: %+v %+v %+v", check, recs, files)
	}
	if creates.Load() != 1 {
		t.Fatalf("the job is started once: %d", creates.Load())
	}
	var calls []struct {
		Tool, Outcome, Params, Error string
		ExternalID                   string `json:"external_id"`
	}
	e2.Must("deck.calls_list", map[string]any{"limit": 500}, &calls)
	leaked, n := 0, 0
	for _, c := range calls {
		if strings.Contains(c.Params, "tok-123") || strings.Contains(c.Error, "tok-123") {
			leaked++
		}
		if c.Tool == "clips.create_job" && c.Outcome == "done" && c.ExternalID == "j1" {
			n++
		}
	}
	if leaked != 0 || n != 1 {
		t.Fatalf("the journal has the external call with its outside id and never the secret: leaked %d, done %d", leaked, n)
	}
}
