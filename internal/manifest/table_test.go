package manifest

import (
	"encoding/json"
	"testing"

	"deck2/internal/registry"
)

func TestToolRight(t *testing.T) {
	for _, row := range []struct {
		method, url, headers, auth, named string
		right, subject                    string
		what                              string
	}{
		{"GET", "https://api.example/x?q={q}", "", "", "", Network, "api.example", "a GET without a key: the network of its host"},
		{"HEAD", "https://API.Example:8443/x", "", "", "", Network, "api.example", "a HEAD without a key, its host lower case without the port"},
		{"GET", "https://api.example/x", `{"X-Key": "$secret.k"}`, "", "", Data, "t", "a GET with a key in a header: the data of the service"},
		{"GET", "https://api.example/x?key=$secret.k", "", "", "", Data, "t", "a GET with a key in the URL"},
		{"GET", "$secret.link", "", "", "", Data, "t", "a GET of a private link"},
		{"GET", "https://api.example/x", "", `{"type": "secret", "secret": "k"}`, "", Data, "t", "a GET with auth"},
		{"POST", "https://api.example/x", "", "", "", Send, "t", "a POST: sending in the owner's name"},
		{"PUT", "https://api.example/x", `{"X-Key": "$secret.k"}`, "", "", Send, "t", "a PUT with a key"},
		{"DELETE", "https://api.example/x", "", "", "", Send, "t", "a DELETE"},
		{"POST", "https://api.example/search", `{"X-Key": "$secret.k"}`, "", Data, Data, "t", "a POST its author names a read of the service"},
		{"POST", "https://api.example/search", "", "", Network, Network, "api.example", "a POST without a key its author names a read of the network"},
		{"POST", "https://api.example/search", `{"X-Key": "$secret.k"}`, "", Network, Data, "t", "a keyed one named network is still the data of the service"},
		{"GET", "https://api.example/x", "", "", Send, Send, "t", "a GET its author names sending"},
		{"GET", "https://api.example/x", `{"X-Key": "$secret.k"}`, "", Send, Send, "t", "a keyed GET named sending"},
	} {
		tool := HTTPTool{Name: "t", Method: row.method, URL: row.url, Right: row.named}
		if row.headers != "" {
			_ = json.Unmarshal([]byte(row.headers), &tool.Headers)
		}
		if row.auth != "" {
			tool.Auth = json.RawMessage(row.auth)
		}
		if right, subject := ToolRight(tool, nil); right != row.right || subject != row.subject {
			t.Errorf("%s: ToolRight = %s %q, want %s %q", row.what, right, subject, row.right, row.subject)
		}
	}
	signed := HTTPTool{Name: "t", Method: "GET", URL: "https://api.example/x", Auth: json.RawMessage(`{"type": "login", "tool": "in", "token": "token"}`)}
	for _, row := range []struct {
		login          HTTPTool
		right, subject string
		what           string
	}{
		{HTTPTool{Name: "in", Method: "POST", URL: "https://auth.example/in"}, Send, "t", "a GET signed by a POST login sends on itself"},
		{HTTPTool{Name: "in", Method: "GET", URL: "https://auth.example/in"}, Data, "t", "a GET signed by a GET login reads the data of the service"},
		{HTTPTool{Name: "in", Method: "POST", URL: "https://auth.example/in", Right: Data}, Data, "t", "a login its author names a read"},
	} {
		if right, subject := ToolRight(signed, &row.login); right != row.right || subject != row.subject {
			t.Errorf("%s: ToolRight = %s %q, want %s %q", row.what, right, subject, row.right, row.subject)
		}
	}
	keyed := HTTPTool{Name: "t", Method: "GET", URL: "https://api.example/x", Right: Money}
	if right, _ := ToolRight(keyed, &HTTPTool{Name: "in", Method: "POST", URL: "https://auth.example/in"}); right != Money {
		t.Errorf("a right its author names stays above a login's send: %s", right)
	}
}

func TestCovers(t *testing.T) {
	for _, row := range []struct {
		right, has, want string
		covers           bool
		what             string
	}{
		{Network, "api.example", "api.example", true, "a host itself"},
		{Network, "example.com", "api.example.com", true, "a domain its subdomain"},
		{Network, "api.example.com", "example.com", false, "a subdomain not its parent"},
		{Network, "example.com", "badexample.com", false, "a name that ends the same"},
		{Network, "*", "api.example", true, "* any name"},
		{Network, "*", "127.0.0.1", false, "* no address"},
		{Network, "*", "10.0.0.5:8080", false, "* no address with a port"},
		{Network, "127.0.0.1", "127.0.0.1", true, "an address named"},
		{Network, "0.0.1", "127.0.0.1", false, "an address is no domain"},
		{Data, "notes", "notes.items", true, "a module its collection"},
		{Data, "notes", "notes/plan.md", true, "a module its document"},
		{Data, "notes", "notes:models", false, "a module not which models do its work"},
		{Data, "notes", "notesx.items", false, "a module not another that starts the same"},
		{Data, "notes.items", "notes.other", false, "a collection not another"},
		{Data, "*:models", "notes:models", true, "the models of every module"},
		{Data, "*:models", "notes:runs", false, "models not runs"},
		{Data, "*:runs", "notes", false, "runs not data"},
		{Data, "*", "notes/plan.md", true, "everything"},
		{Files, "*", "photos", true, "* any folder"},
		{Files, "*", GPU, false, "* no graphics card"},
		{Files, "photos", "videos", false, "a folder not another"},
		{Modules, "*", "dec.add", true, "* any module"},
		{Modules, "dec", "dec.add", true, "a module its commands"},
		{Modules, "dec.add", "dec.status", false, "a command not another"},
		{Send, "post", "post", true, "a command itself"},
		{Send, "post", "srv.post", false, "a command not a tool of a server named the same"},
		{Send, "*", "post", false, "no * of sending"},
		{Send, "example.com", "shop.example.com", false, "a site not its subdomain"},
		{Money, "openrouter", "openrouter/model", false, "a connection by name only"},
		{Login, "claude-code", "codex", false, "one login not another"},
	} {
		if got := Covers(row.right, row.has, row.want); got != row.covers {
			t.Errorf("%s: Covers(%s, %q, %q) = %v, want %v", row.what, row.right, row.has, row.want, got, row.covers)
		}
	}
}

func TestLoginNeed(t *testing.T) {
	both := []string{"claude-code", "claude-code-2"}
	say := func(login, answer string) Grant { return Grant{Right: Login, Subject: login, Answer: answer} }
	for _, row := range []struct {
		declared   []string
		cli, login string
		subject    string
		ok         bool
		what       string
		grants     Grants
	}{
		{[]string{"claude-code"}, "claude-code", "claude-code", "claude-code", true, "the built-in login of a declared CLI", nil},
		{[]string{"claude-code"}, "claude-code", "claude-code-2", "claude-code", true, "an added login of a declared CLI, by the CLI's right", nil},
		{[]string{"claude-code", "codex"}, "codex", "work-codex", "codex", true, "an added login of the other CLI declared", nil},
		{[]string{"claude-code"}, "codex", "codex-2", "codex-2", false, "a login of a CLI not declared", nil},
		{[]string{"claude-code-2"}, "claude-code", "claude-code-2", "claude-code-2", true, "a login declared by its own name", nil},
		{[]string{"claude-code-2"}, "claude-code", "claude-code-3", "claude-code-3", false, "a declared login not another of its CLI", nil},
		{[]string{"claude-code-2"}, "claude-code", "claude-code", "claude-code", false, "a declared login not the CLI's built-in one", nil},
		{nil, "claude-code", "claude-code", "claude-code", false, "no login right", nil},
		{[]string{"claude-code"}, "", "claude-code-2", "claude-code-2", false, "a login of no known CLI by its name only", nil},
		{[]string{"*"}, "claude-code", "claude-code-2", "claude-code-2", false, "no * of logins", nil},
		{both, "claude-code", "claude-code-2", "claude-code", true, "both declared, no answer on the login: the CLI's", nil},
		{both, "claude-code", "claude-code-2", "claude-code-2", true, "both declared, a no on the login wins over the CLI's always",
			Grants{say("claude-code", Always), say("claude-code-2", No)}},
		{both, "claude-code", "claude-code-2", "claude-code-2", true, "both declared, an always on the login holds with the CLI unanswered",
			Grants{say("claude-code-2", Always)}},
		{[]string{"claude-code"}, "claude-code", "claude-code-2", "claude-code", true, "a no on an undeclared login is no need of its own",
			Grants{say("claude-code-2", No)}},
	} {
		m := &Manifest{}
		if row.declared != nil {
			m.Rights = []Declared{{Right: Login, What: row.declared, Why: "w"}}
		}
		n, ok := m.LoginNeed(row.grants, row.cli, row.login)
		if ok != row.ok || n.Right != Login || n.Subject != row.subject {
			t.Errorf("%s: LoginNeed(%q, %q) = %+v %v, want %s %v", row.what, row.cli, row.login, n, ok, row.subject, row.ok)
		}
	}
	other := &Manifest{Rights: []Declared{{Right: Network, What: []string{"claude-code"}, Why: "w"}}}
	if _, ok := other.LoginNeed(nil, "claude-code", "claude-code"); ok {
		t.Error("a right of another kind on the name does not declare the login")
	}
}

func TestKeyed(t *testing.T) {
	m := &Manifest{Tools: Tools{HTTP: []HTTPTool{{Name: "mail", Method: "GET", URL: "https://mail.example/x"},
		{Name: "search", Method: "POST", URL: "https://mail.example/s", Right: Data}}}}
	for _, row := range []struct {
		right, who, subject string
		keyed               bool
		what                string
	}{
		{Login, "", "claude-code", true, "a subscription login, keyed on every subject"},
		{Money, "", "@text", true, "money"},
		{Send, "", "post", true, "acting in the owner's name"},
		{Modules, "", "notes.add", true, "another module's command"},
		{Network, "", "api.example.com", false, "the network of programs to a named host"},
		{Network, Programs, "api.example.com", false, "the same, whom named"},
		{Network, "", "*", true, "the whole internet to programs"},
		{Network, Agents, "api.example.com", true, "a named host in the shell of an agent"},
		{Network, Agents, "*", true, "the whole internet in the shell of an agent"},
		{Network, "", "192.168.1.0/24", false, "a named local network"},
		{Data, "", "mail", false, "the module's own service, read with its key"},
		{Data, "", "search", true, "a tool of another method its author names a read: it sends a body"},
		{Data, "", "diary", true, "another module's data"},
		{Data, "", "diary.entries", true, "a collection of another module"},
		{Data, "", "diary/notes", true, "a document of another module"},
		{Data, "", "*", true, "every module's data"},
		{Data, "", "*:models", false, "the records deck keeps of the models of every module"},
		{Data, "", "diary:runs", false, "the records deck keeps of the runs of a module"},
		{Data, "", "diary:memory", true, "a subject after a colon that is no record of deck's"},
		{Files, "", "gpu", false, "the graphics card"},
		{Files, "", "*", false, "every folder of the project"},
		{Files, "", "work", false, "a folder"},
		{"microphone", "", "x", true, "a right outside the catalog"},
	} {
		if got := m.Keyed(registry.Need{Right: row.right, Who: row.who, Subject: row.subject}); got != row.keyed {
			t.Errorf("Keyed(%s %s %s) = %v, want %v: %s", row.right, row.who, row.subject, got, row.keyed, row.what)
		}
	}
	if (*Manifest)(nil).Keyed(registry.Need{Right: Data, Subject: "mail"}) != true {
		t.Errorf("a missing manifest names no service of its own, so data takes the key")
	}
}

func TestUnpressed(t *testing.T) {
	m := &Manifest{Tools: Tools{
		HTTP: []HTTPTool{{Name: "open", Method: "GET", URL: "https://api.example/x"},
			{Name: "keyed", Method: "GET", URL: "https://api.example/x", Headers: map[string]string{"Authorization": "$secret.token"}},
			{Name: "pay", Method: "POST", URL: "https://api.example/p", Right: Money}},
	}}
	m.Tools.MCP.Servers = map[string]MCPServer{
		"plain": {Command: "srv", Right: map[string]string{"read": Data}},
		"env":   {Command: "srv", Env: map[string]string{"TOKEN": "$secret.token"}},
		"url":   {URL: "https://mcp.example/$secret.token"},
	}
	for _, row := range []struct {
		name      string
		unpressed bool
		what      string
	}{
		{"open", false, "an HTTP tool with no key and the right send"},
		{"keyed", true, "an HTTP tool that sends a key"},
		{"pay", true, "an HTTP tool of money"},
		{"plain.post", false, "a tool of an MCP server with no key, send by default"},
		{"plain.read", true, "a tool of an MCP server named data"},
		{"env.post", true, "a tool of an MCP server given a key in its environment"},
		{"url.post", true, "a tool of an MCP server with a key in its address"},
		{"none.post", false, "a server the manifest does not declare"},
		{"missing", false, "no tool of the module"},
	} {
		if got := m.Unpressed(row.name); got != row.unpressed {
			t.Errorf("Unpressed(%s) = %v, want %v: %s", row.name, got, row.unpressed, row.what)
		}
	}
	if (*Manifest)(nil).Unpressed("x.y") {
		t.Errorf("a missing manifest has no tool a press cannot stand for")
	}
}

func TestFreeText(t *testing.T) {
	for _, row := range []struct {
		schema string
		free   bool
		what   string
	}{
		{`{"type": "string"}`, true, "a string"},
		{`{"type": "string", "enum": ["up", "down"]}`, false, "a string of an enumeration"},
		{`{"type": "string", "const": "ok"}`, false, "a constant string"},
		{`{"type": "string", "format": "date-time", "maxLength": 30}`, true, "a string of a format is still text"},
		{`{"type": "number"}`, false, "a number"},
		{`{"type": "integer"}`, false, "an integer"},
		{`{"type": "boolean"}`, false, "a boolean"},
		{`{"type": ["number", "null"]}`, false, "a number or null"},
		{`{"type": ["string", "null"]}`, true, "a string or null"},
		{`{}`, true, "a value of no type"},
		{``, true, "no schema"},
		{`not json`, true, "a schema that does not parse"},
		{`{"$ref": "#/$defs/x"}`, true, "a reference"},
		{`{"type": "object", "properties": {"n": {"type": "number"}}, "additionalProperties": false}`, false, "a closed object of numbers"},
		{`{"type": "object", "properties": {"n": {"type": "number"}}}`, true, "an object open to fields it does not declare"},
		{`{"type": "object", "properties": {"n": {"type": "number"}}, "additionalProperties": {"type": "integer"}}`, true, "an object whose other fields are integers has free names"},
		{`{"type": "object", "additionalProperties": {"type": "integer"}, "propertyNames": {"enum": ["a", "b"]}}`, false, "an object of integers whose names are an enumeration"},
		{`{"type": "object", "additionalProperties": {"type": "integer"}, "propertyNames": {"type": "string", "maxLength": 8}}`, true, "names of a string schema are still text"},
		{`{"type": "object", "patternProperties": {"^x": {"type": "number"}}, "additionalProperties": false}`, true, "numbers by a pattern of names have free names"},
		{`{"type": "object", "patternProperties": {"^x": {"type": "number"}}, "additionalProperties": false, "propertyNames": {"enum": ["xa"]}}`, false, "numbers by a pattern whose names are an enumeration"},
		{`{"type": "object", "properties": {"n": {"type": "number"}, "title": {"type": "string"}}, "additionalProperties": false}`, true, "an object with a string field"},
		{`{"type": "object", "properties": {"in": {"type": "object", "properties": {"s": {"type": "string", "enum": ["a"]}, "t": {"type": "string"}}, "additionalProperties": false}}, "additionalProperties": false}`, true, "a nested object with a string field"},
		{`{"type": "object", "properties": {"in": {"type": "object", "properties": {"s": {"type": "string", "enum": ["a"]}}, "additionalProperties": false}}, "additionalProperties": false}`, false, "a nested object of an enumeration"},
		{`{"type": "object", "patternProperties": {"^x": {"type": "string"}}, "additionalProperties": false}`, true, "a string by a pattern of names"},
		{`{"type": "array", "items": {"type": "number"}}`, false, "an array of numbers"},
		{`{"type": "array", "items": {"type": "string"}}`, true, "an array of strings"},
		{`{"type": "array"}`, true, "an array of anything"},
		{`{"type": "array", "prefixItems": [{"type": "number"}], "items": false}`, false, "a tuple of a number"},
		{`{"type": "array", "prefixItems": [{"type": "number"}]}`, true, "a tuple open past its items"},
		{`{"type": "array", "items": {"type": "object", "properties": {"t": {"type": "string"}}, "additionalProperties": false}}`, true, "an array of objects with a string"},
		{`{"anyOf": [{"type": "number"}, {"type": "boolean"}]}`, false, "a choice of a number or a boolean"},
		{`{"oneOf": [{"type": "number"}, {"type": "string"}]}`, true, "a choice with a string"},
		{`{"enum": [{"note": "free"}, 1]}`, false, "an enumeration of objects is fixed"},
		{`true`, true, "the schema true"},
		{`false`, false, "the schema false"},
	} {
		if got := FreeText(json.RawMessage(row.schema)); got != row.free {
			t.Errorf("FreeText(%s) = %v, want %v: %s", row.schema, got, row.free, row.what)
		}
	}
}
