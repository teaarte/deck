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
			[]string{"network programs a.example +", "network programs b.example +", "network programs shop.example +", "send  shop.example +"},
			"domains read and act: the network of the programs, the sites of act also sending"},
		{`"commands": [` + agent("claude-code") + `], "domains": {"read": ["x.example"]}`,
			[]string{"network programs x.example +", "login  claude-code +"}, "an agent on a login: the login, no network in its shell"},
		{`"commands": [` + agent("") + `]`, []string{"login  claude-code +", "login  codex +"}, "an agent on the main provider may run on either login"},
		{`"commands": [` + agent("free") + `]`, []string{"login  claude-code +", "login  codex +"}, "free models first may fall back to a login"},
		{`"commands": [` + agent("codex@Mac") + `]`, []string{"login  codex +"}, "a login on a node"},
		{`"commands": [` + agent("openrouter-x") + `], "domains": {"read": ["x.example"]}`,
			[]string{"network programs x.example +", "network agent x.example +", "network agent pypi.org +", "network agent files.pythonhosted.org +",
				"network agent registry.npmjs.org +", "network agent proxy.golang.org +", "network agent sum.golang.org +", "network agent github.com +",
				"network agent codeload.github.com +", "network agent objects.githubusercontent.com +", "network agent huggingface.co +", "network agent hf.co +"},
			"an agent off a login keeps the network of its shell, with the hosts it reached by default"},
		{`"commands": [` + agent("openrouter-x") + `]`, nil, "an agent off a login without domains reaches nothing"},
		{`"reads": [{"project": "*", "models": true, "runs": true}, {"project": "notes", "collections": ["items"], "documents": ["plan.md"]}, {"project": "dec"}, {"project": "tasks", "runs": true}]`,
			[]string{"data  *:models +", "data  *:runs +", "data  notes.items +", "data  notes/plan.md +", "data  dec +", "data  tasks:runs +"}, "reads: the data of modules"},
		{`"gpu": true, "models": ["openrouter", "@image"], "commands": [{"name": "m", "title": "M", "description": "d", "class": "internal", "executor": {"type": "model", "kind": "tts"}},
			{"name": "a", "title": "A", "description": "d", "class": "internal", "provider": "openrouter-x", "executor": {"type": "agent", "prompt": "p", "folder": "photos"}},
			{"name": "b", "title": "B", "description": "d", "class": "internal", "provider": "openrouter-x", "executor": {"type": "agent", "prompt": "p", "folder": true}}]`,
			[]string{"files  gpu +", "files  photos +", "files  * +", "money  openrouter +", "money  @image +", "money  @tts +"}, "gpu, folders and models"},
		{`"allowed_external": ["post", "deck.model_set"], "commands": [{"name": "post", "title": "P", "description": "d", "class": "external", "executor": {"type": "script", "script": "s"}},
			{"name": "mail", "title": "M", "description": "d", "class": "external", "executor": {"type": "tool", "tool": "t"}},
			{"name": "undo", "title": "U", "description": "d", "class": "reversible", "executor": {"type": "script", "script": "s"}}]`,
			[]string{"send  post +", "send  mail -", "send  undo +", "send  deck.model_set +"}, "classes: external asks unless allowed, reversible ran"},
		{`"allowed_external": ["put"], "tools": {"http": [` + tool("get", "GET", "internal", "") + `, ` + tool("key", "GET", "external", `, "headers": {"K": "$secret.k"}`) + `, ` +
			tool("put", "PUT", "external", "") + `, ` + tool("post", "POST", "internal", "") + `, ` + tool("del", "DELETE", "external", "") + `]}`,
			[]string{"network programs api.example +", "data  key -", "send  put +", "send  post +", "send  del -"}, "HTTP tools by method, key and class"},
		{`"allowed_external": ["srv.go"], "tools": {"mcp": {"servers": {"srv": {"command": "x", "classes": {"look": "internal", "go": "external", "hop": "reversible", "no": "external"}}}}}`,
			[]string{"send  srv.go +", "send  srv.hop +", "send  srv.no -"}, "MCP tools by class and the prints the owner approved"},
	} {
		text := `{"version": 16, ` + row.manifest + `}`
		got, ok := rights16(text, map[string]string{"srv.go": "p1", "srv.hop": "p2"})
		if !ok {
			t.Errorf("%s: not read as format 16", row.what)
			continue
		}
		var lines []string
		for _, d := range got {
			mark := "-"
			if d.works {
				mark = "+"
			}
			lines = append(lines, strings.Join([]string{d.right, d.who, d.subject, mark}, " "))
		}
		slices.Sort(lines)
		want := slices.Clone(row.want)
		slices.Sort(want)
		if !slices.Equal(lines, want) {
			t.Errorf("%s:\n got %q\nwant %q", row.what, lines, want)
		}
	}
	if _, ok := rights16(`{"version": 17}`, nil); ok {
		t.Errorf("a manifest of format 17 is no format 16")
	}
}

func Test_theme18(t *testing.T) {
	type doc struct {
		Tokens, Light, Dark map[string]string
		Parts               map[string]map[string]string
		CSS                 string
	}
	head := `"version": 1, "title": {"en": "T"}, "mood": "m"`
	for _, row := range []struct {
		theme string
		want  doc
		what  string
	}{
		{`{` + head + `, "tokens": {"ring": "none"}, "light": {"island": "#ffffff"}, "parts": {"island": {"radius": "24px"}, "card": {"radius": "20px"}, "button": {"radius": "xl"}}}`,
			doc{Tokens: map[string]string{"ring": "none", "panel-radius": "24px", "block-radius": "20px"}, Light: map[string]string{"panel": "#ffffff"},
				Parts: map[string]map[string]string{"button": {"radius": "xl"}}},
			"the token island is panel, the corners of the parts island and card their materials, a control stays a part"},
		{`{` + head + `, "parts": {"card": {"border": "1px solid #dddddd", "shadow": "0 1px 2px black", "transform": "uppercase"}, "tile": {"background": "#fff"},
			"widget": {"background": "#eee", "radius": "4px"}, "tabs": {"radius": "0", "weight": "600"}, "dialog": {"shadow": "none"}}}`,
			doc{Tokens: map[string]string{"block-shadow": "inset 0 0 0 1px #dddddd, 0 1px 2px black", "tile": "#fff", "widget-card": "#eee", "tabs-radius": "0",
				"dialog-shadow": "none"}, Parts: map[string]map[string]string{"tabs": {"weight": "600"}}, CSS: ".block { text-transform: uppercase; }\n"},
			"a border of a surface is a ring of its shadow, its text a rule of its class, the text of the tabs stays their part"},
		{`{` + head + `, "css": ".root {\n  --theme-bg: rgb(255 255 255 / 0.7);\n  --theme-blur: 18px;\n  --theme-sheen: linear-gradient(160deg, white, transparent);\n}\n` +
			`.dark { --theme-bg: rgb(34 34 40 / 0.6); }\n` +
			`.dialog, .popover, .tabs {\n  --dimmed: var(--text);\n  background: var(--theme-sheen), var(--theme-bg);\n  -webkit-backdrop-filter: blur(var(--theme-blur)) saturate(200%);\n  backdrop-filter: blur(var(--theme-blur)) saturate(200%);\n  box-shadow: inset 0 1px 0 white;\n}\n` +
			`.dark .tabs { border-radius: 12px !important; }\n.chat-phone .dialog { background: var(--body); }\n` +
			`@media (prefers-reduced-transparency: reduce) {\n  .dialog { backdrop-filter: none; }\n  .root { --theme-bg: white; }\n}"}`,
			doc{Light: map[string]string{"dialog": "rgb(255 255 255 / 0.7)", "tabs": "rgb(255 255 255 / 0.7)"},
				Dark:   map[string]string{"dialog": "rgb(34 34 40 / 0.6)", "tabs": "rgb(34 34 40 / 0.6)", "tabs-radius": "12px"},
				Tokens: map[string]string{"dialog-shadow": "inset 0 1px 0 white", "tabs-blur": "18px", "tabs-shadow": "inset 0 1px 0 white"},
				CSS: ".root {\n  --theme-bg: rgb(255 255 255 / 0.7);\n  --theme-blur: 18px;\n}\n.dark {\n  --theme-bg: rgb(34 34 40 / 0.6);\n}\n" +
					".popover {\n  --dimmed: var(--text);\n  box-shadow: inset 0 1px 0 white;\n}\n" +
					".dialog, .tabs {\n  --dimmed: var(--text);\n}\n@media (prefers-reduced-transparency: reduce) {\n.root {\n  --theme-bg: white;\n}\n}\n"},
			"glass on the dialog and the tabs: their material by scheme with the theme's variables put in, the last layer the fill, the blur its length; no blur or gradient left in the CSS, nor what reads one"},
		{`{` + head + `, "css": ".backdrop { mask-size: 360px; }\n.island .button { color: var(--island); border-radius: var(--island-radius); padding: var(--card-radius); }\n` +
			`.h2 { background: linear-gradient(90deg, red, blue); -webkit-background-clip: text; background-clip: text; color: transparent; }\n.h1, .tab[data-active]:hover > .h3 { color: red !important; }"}`,
			doc{CSS: ".panel .button {\n  color: var(--panel);\n  border-radius: var(--panel-radius);\n  padding: var(--block-radius);\n}\n.h1, .tab[data-active]:hover > .h3 {\n  color: red !important;\n}\n"},
			"the page behind is no class, island is panel in classes and variables, text painted by a gradient goes with it"},
	} {
		got := theme18(row.theme)
		var d doc
		if err := json.Unmarshal([]byte(got), &d); err != nil {
			t.Errorf("%s: %v in %s", row.what, err, got)
			continue
		}
		if !reflect.DeepEqual(d, row.want) {
			t.Errorf("%s:\n got %+v\nwant %+v", row.what, d, row.want)
		}
	}
	for _, same := range []string{
		`{` + head + `, "tokens": {"panel": "#fff", "panel-radius": "24px"}, "parts": {"button": {"radius": "xl"}}, "css": ".nav .asks { color: red; }"}`,
		`not a theme`,
	} {
		if got := theme18(same); got != same {
			t.Errorf("a theme with nothing of before the engine stays as it is:\n got %s\nwant %s", got, same)
		}
	}
}
