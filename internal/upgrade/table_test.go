package upgrade

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func Test_rights16(t *testing.T) {
	agent := func(provider string) string {
		return fmt.Sprintf(`{"name": "a", "title": "A", "description": "d", "class": "internal", "provider": %q, "executor": {"type": "agent", "prompt": "p"}}`, provider)
	}
	tool := func(name, method, class, extra string) string {
		return fmt.Sprintf(`{"name": %q, "description": "d", "method": %q, "url": "https://api.example/x", "class": %q%s}`, name, method, class, extra)
	}
	for _, row := range []struct {
		manifest string
		want     []string
		what     string
	}{
		{`"domains": {"read": ["A.example", "*.b.example"], "act": ["shop.example"]}`,
			[]string{"network programs a.example", "network programs b.example", "network programs shop.example", "send  shop.example"},
			"domains read and act: the network of the programs, the sites of act also sending"},
		{`"commands": [` + agent("claude-code") + `], "domains": {"read": ["x.example"]}`,
			[]string{"network programs x.example", "login  claude-code"}, "an agent on a login: the login, no network in its shell"},
		{`"commands": [` + agent("") + `]`, []string{"login  claude-code", "login  codex"}, "an agent on the main provider may run on either login"},
		{`"commands": [` + agent("free") + `]`, []string{"login  claude-code", "login  codex"}, "free models first may fall back to a login"},
		{`"commands": [` + agent("codex@Mac") + `]`, []string{"login  codex"}, "a login on a node"},
		{`"commands": [` + agent("openrouter-x") + `], "domains": {"read": ["x.example"]}`,
			[]string{"network programs x.example", "network agent x.example", "network agent pypi.org", "network agent files.pythonhosted.org",
				"network agent registry.npmjs.org", "network agent proxy.golang.org", "network agent sum.golang.org", "network agent github.com",
				"network agent codeload.github.com", "network agent objects.githubusercontent.com", "network agent huggingface.co", "network agent hf.co"},
			"an agent off a login keeps the network of its shell, with the hosts it reached by default"},
		{`"commands": [` + agent("openrouter-x") + `]`, nil, "an agent off a login without domains reaches nothing"},
		{`"reads": [{"project": "*", "models": true, "runs": true}, {"project": "notes", "collections": ["items"], "documents": ["plan.md"]}, {"project": "dec"}, {"project": "tasks", "runs": true}]`,
			[]string{"data  *:models", "data  *:runs", "data  notes.items", "data  notes/plan.md", "data  dec", "data  tasks:runs"}, "reads: the data of modules"},
		{`"gpu": true, "models": ["openrouter", "@image"], "commands": [{"name": "m", "title": "M", "description": "d", "class": "internal", "executor": {"type": "model", "kind": "tts"}},
			{"name": "a", "title": "A", "description": "d", "class": "internal", "provider": "openrouter-x", "executor": {"type": "agent", "prompt": "p", "folder": "photos"}},
			{"name": "b", "title": "B", "description": "d", "class": "internal", "provider": "openrouter-x", "executor": {"type": "agent", "prompt": "p", "folder": true}}]`,
			[]string{"files  gpu", "files  photos", "files  *", "money  openrouter", "money  @image", "money  @tts"}, "gpu, folders and models"},
		{`"allowed_external": ["post", "deck.model_set"], "commands": [{"name": "post", "title": "P", "description": "d", "class": "external", "executor": {"type": "script", "script": "s"}},
			{"name": "mail", "title": "M", "description": "d", "class": "external", "executor": {"type": "tool", "tool": "t"}},
			{"name": "undo", "title": "U", "description": "d", "class": "reversible", "executor": {"type": "script", "script": "s"}}]`,
			[]string{"send  post", "send  mail", "send  undo", "send  deck.model_set"}, "commands of classes external and reversible send"},
		{`"allowed_external": ["put"], "tools": {"http": [` + tool("get", "GET", "internal", "") + `, ` + tool("key", "GET", "external", `, "headers": {"K": "$secret.k"}`) + `, ` +
			tool("put", "PUT", "external", "") + `, ` + tool("post", "POST", "internal", "") + `, ` + tool("del", "DELETE", "external", "") + `]}`,
			[]string{"network programs api.example", "data  key", "send  put", "send  post", "send  del"}, "HTTP tools by method and key"},
		{`"allowed_external": ["srv.go"], "tools": {"mcp": {"servers": {"srv": {"command": "x", "classes": {"look": "internal", "go": "external", "hop": "reversible", "no": "external"}}}}}`,
			[]string{"send  srv.go", "send  srv.hop", "send  srv.no"}, "MCP tools of classes external and reversible send"},
	} {
		text := `{"version": 16, ` + row.manifest + `}`
		got, ok := rights16(text)
		if !ok {
			t.Errorf("%s: not read as format 16", row.what)
			continue
		}
		var lines []string
		for _, d := range got {
			lines = append(lines, strings.Join([]string{d.right, d.who, d.subject}, " "))
		}
		slices.Sort(lines)
		want := slices.Clone(row.want)
		slices.Sort(want)
		if !slices.Equal(lines, want) {
			t.Errorf("%s:\n got %q\nwant %q", row.what, lines, want)
		}
	}
	if _, ok := rights16(`{"version": 17}`); ok {
		t.Errorf("a manifest of format 17 is no format 16")
	}
}

func Test_raiseTheme20(t *testing.T) {
	const head = `"version": 1, "title": {"en": "T"}, "mood": "m"`
	for _, row := range []struct{ in, want, what string }{
		{`"tokens": {"ring": "0 0 0 1px rgb(20 40 70 / 0.05)", "shadow": "0 10px 40px -20px rgb(20 40 70 / 0.4)", "panel-radius": "24px", "block-radius": "20px"},
		  "dark": {"shadow": "0 10px 40px -20px rgb(0 0 0 / 0.8)", "ring": "0 0 0 1px rgb(255 255 255 / 0.06)"}`,
			`"roundness": 1.3, "tokens": {"edge": "0 0 0 1px rgb(20 40 70 / 0.05)", "shadow-blur": "20px", "shadow-color": "rgb(20 40 70 / 0.4)", "shadow-offset": "0 5px", "shadow-spread": "-10px"},
			 "dark": {"shadow-blur": "20px", "shadow-color": "rgb(0 0 0 / 0.8)", "shadow-offset": "0 5px", "shadow-spread": "-10px", "edge": "0 0 0 1px rgb(255 255 255 / 0.06)"}`,
			"ring is the edge, shadow the recipe at half its lengths, the corners of panel and block one roundness"},
		{`"radius": "0", "tokens": {"ring": "0 0 0 2px var(--text)", "shadow": "6px 6px 0 0 color-mix(in srgb, var(--accent) 85%, #000)", "panel-radius": "0px", "block-radius": "0px", "dialog-radius": "0px"}`,
			`"roundness": 0, "tokens": {"edge": "0 0 0 2px var(--text)", "shadow-blur": "0", "shadow-color": "color-mix(in srgb, var(--accent) 85%, #000)", "shadow-offset": "3px 3px", "shadow-spread": "0"}`,
			"a hard shadow stays hard, square corners roundness 0 where the radius was"},
		{`"light": {"tile-shadow": "0 1px 3px rgb(0 0 0 / 0.05), 0 10px 15px -5px rgb(0 0 0 / 0.05), 0 7px 7px -5px rgb(0 0 0 / 0.04)"}`,
			`"light": {"shadow-blur": "15px", "shadow-color": "rgb(0 0 0 / 0.05)", "shadow-offset": "0 10px", "shadow-spread": "-5px"}`,
			"tile-shadow is the recipe at level 1 by its layer of the widest blur"},
		{`"light": {"dialog-shadow": "inset 0 1px 0 rgb(255 255 255 / 0.95), 0 0 0 0.5px rgb(0 0 0 / 0.08), 0 24px 60px -18px rgb(16 24 40 / 0.32)"}`,
			`"light": {"shadow-blur": "15px", "shadow-color": "rgb(16 24 40 / 0.32)", "shadow-offset": "0 6px", "shadow-spread": "-4.5px"}`,
			"dialog-shadow is level 3, a quarter of its lengths; an inset layer is no recipe"},
		{`"tokens": {"tile-shadow": "0 1px 2px #000", "shadow": "0 4px 8px #111"}`,
			`"tokens": {"shadow-blur": "4px", "shadow-color": "#111", "shadow-offset": "0 2px", "shadow-spread": "0"}`,
			"shadow comes first, tile-shadow beside it goes"},
		{`"tokens": {"shadow-color": "#222", "shadow": "0 4px 8px #111", "dialog-shadow": "none"}`,
			`"tokens": {"shadow-color": "#222"}`, "a recipe set keeps it, the shadows beside it go"},
		{`"tokens": {"shadow": "var(--theme-deep)"}, "dark": {"shadow": "none"}`,
			`"dark": {"shadow-blur": "0", "shadow-color": "transparent", "shadow-offset": "0 0", "shadow-spread": "0"}`,
			"a shadow of no layer goes, none is a recipe of no shadow"},
		{`"tokens": {"panel-shadow": "var(--ring)", "block-shadow": "none", "tabs-shadow": "none", "tile-radius": "24px", "tabs-radius": "8px",
		   "dock": "64px", "chip": "20px", "tile-min": "240px", "tile-height": "200px", "side-width": "260px", "island-calm": "44px", "island-grown": "400px", "stat-icon": "36px",
		   "tile-gap": "24px", "island-radius": "12px", "canvas": "#fff"}`,
			`"tokens": {"tile-gap": "24px", "island-radius": "12px", "canvas": "#fff"}`,
			"the shadows of surfaces, the corners of cards and tabs and the sizes of parts go; the island's corner stays"},
		{`"css": ".a { box-shadow: var(--shadow), var( --tile-shadow ); }\n.b { box-shadow: var(--block-shadow); border-radius: var(--panel-radius) var(--tabs-radius); }\n.c { box-shadow: var(--shadow-2); color: var(--shadow-color, red); }\n"`,
			`"css": ".a { box-shadow: var(--shadow-2), var(--shadow-1); }\n.b { box-shadow: var(--ring), var(--shadow-1); border-radius: var(--corner-panel) var(--corner-control); }\n.c { box-shadow: var(--shadow-2); color: var(--shadow-color, red); }\n"`,
			"the CSS reads the levels and the corner roles"},
		{`"css": ".a { height: var(--dock); width: var(--chip); outline-offset: var(--tile-gap); }\n"`,
			`"css": ".a { height: var(--size-dock); width: var(--size-chip); outline-offset: var(--tile-gap); }\n"`,
			"the CSS reads the derived size of a part; a token of the catalog stays"},
		{`"roundness": 0.5, "tokens": {"block-radius": "28px"}`, `"roundness": 0.5`, "a roundness set stays"},
		{`"radius": "lg", "density": "compact", "tokens": {"block-radius": "1.75rem", "panel-radius": "calc(var(--radius) * 3)"}`,
			`"roundness": 2, "density": "compact"`, "a rem corner and the radius give the roundness, a calc() none"},
		{`"radius": "sm", "density": "compact"`, `"roundness": 0.6, "density": "compact"`, "a radius alone is the roundness of its old corners"},
		{`"radius": "0"`, `"roundness": 0`, "a radius of 0 squares every corner"},
		{`"radius": "md", "roundness": 0.8`, `"roundness": 0.8`, "a radius beside a roundness goes, the roundness stays"},
		{`"radius": "md"`, ``, "the radius of before by default goes"},
		{`"tokens": {"block-radius": "70px"}`, `"roundness": 2`, "the roundness is at most 2"},
		{`"tokens": {"block-radius": "var(--theme-r)"}`, ``, "a corner of no length gives no roundness"},
	} {
		in, want := "{"+head+", "+row.in+"}", "{"+head+", "+row.want+"}"
		if row.want == "" {
			want = "{" + head + "}"
		}
		got := raiseTheme20(in)
		var g, w any
		if err := json.Unmarshal([]byte(got), &g); err != nil {
			t.Errorf("%s: %v: %s", row.what, err, got)
			continue
		}
		if err := json.Unmarshal([]byte(want), &w); err != nil {
			t.Fatalf("%s: the row's want: %v", row.what, err)
		}
		if !reflect.DeepEqual(g, w) {
			t.Errorf("%s:\n got %s\nwant %s", row.what, got, want)
		}
		if again := raiseTheme20(got); again != got {
			t.Errorf("%s: a raised theme is raised once: %s", row.what, again)
		}
	}
	for _, text := range []string{`{"version": 1, "tokens": {"shadow-color": "#000", "edge": "none"}}`, `not json`, `{"version": 1, "tokens": {"ring": 1}}`} {
		if got := raiseTheme20(text); got != text {
			t.Errorf("%s is kept as it is: %s", text, got)
		}
	}
}

func Test_moduleTerm(t *testing.T) {
	for _, row := range []struct {
		key  string
		want bool
		what string
	}{
		{"setting:keep_runs_days@12", true, "a module's term of runs goes"},
		{"setting:keep_trigger_runs@3", true, "a module's term of a trigger's runs goes"},
		{"setting:keep_runs_days", false, "the workspace's term stays"},
		{"setting:budget_usd@12", false, "a module's daily budget stays"},
		{"setting:budget_added@12", false, "a budget added for a day stays"},
		{"setting:keep_@12", false, "no name is no term"},
		{"setting:keep_runs_days@", false, "no module is no module's term"},
		{"setting:keep_runs_days@x", false, "a module is its id"},
		{"setting:keep_runs_days@0", false, "a module's id is positive"},
		{"keep_runs_days@12", false, "a key that is no setting stays"},
	} {
		if got := moduleTerm(row.key); got != row.want {
			t.Errorf("%s: moduleTerm(%q) = %v", row.what, row.key, got)
		}
	}
}
