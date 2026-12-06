package box

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestABoxedProgramGetsTheKeptEnvironmentAndItsDoor: a script keeps deck's locale and time zone, not deck's other
// variables; its HOME and TMPDIR are its box's, and its web goes to its door alone. spec: DGATE-019
func TestABoxedProgramGetsTheKeptEnvironmentAndItsDoor(t *testing.T) {
	t.Setenv("TZ", "Europe/Berlin")
	t.Setenv("LC_TIME", "C")
	t.Setenv("DECK_ENV_LEAK", "deck's own")
	e := harness.New(t)
	e.Project("env", harness.ScriptManifest("show", "", ""))
	e.SaveScript("env", "scripts/main.py", "import json, os\nprint(json.dumps(dict(os.environ)))\n")
	p := e.WaitState(e.Start("env", "show", nil), "done", "error")
	var env map[string]string
	if p.State != "done" || json.Unmarshal(p.Result, &env) != nil {
		t.Fatalf("the script prints its environment: %+v %s", p, p.Result)
	}
	if env["TZ"] != "Europe/Berlin" || env["LC_TIME"] != "C" || env["PATH"] == "" {
		t.Fatalf("deck's time zone, locale and PATH are kept: %v", env)
	}
	if _, ok := env["DECK_ENV_LEAK"]; ok {
		t.Fatalf("deck's other variables stay out: %v", env)
	}
	if owner, _ := os.UserHomeDir(); env["HOME"] == "" || env["HOME"] == owner || env["TMPDIR"] != filepath.Join(env["HOME"], "tmp") {
		t.Fatalf("HOME and TMPDIR are the box's own: %q %q", env["HOME"], env["TMPDIR"])
	}
	door := env["NO_PROXY"]
	if env["HTTP_PROXY"] == "" || env["HTTPS_PROXY"] != env["HTTP_PROXY"] || env["NODE_USE_ENV_PROXY"] != "1" ||
		door == "" || strings.Contains(door, ",") || env["no_proxy"] != door || !strings.Contains(env["DECK_URL"], door) {
		t.Fatalf("the web goes through the door, only the door's address directly: %v", env)
	}
}
