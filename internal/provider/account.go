package provider

// Connection is a connection of a workspace as the owner reads it: the address of a model API, or a login of a CLI.
type Connection struct {
	Name string `json:"name"`
	// Title is the name the owner reads it by.
	Title string `json:"title"`
	API   string `json:"api" enum:"openai|google|anthropic|raw|cli"`
	// Agent is the CLI a connection of api cli is a login of.
	Agent string `json:"agent,omitempty"`
	URL   string `json:"url"`
	// Key says whether deck keeps an API key of the connection, apart from the secrets of modules.
	Key    string `json:"key" enum:"set|none"`
	Local  bool   `json:"local"`
	Models int64  `json:"models"`
	// Node is the node whose machine serves the address, Online whether it is connected now.
	Node   string `json:"node,omitempty"`
	Online bool   `json:"online"`
	// Where says in words where its models run: deck's machine, or a node and whether it is away.
	Where string `json:"where"`
}

// Agent is a program models run in: a built-in provider or an ACP agent, with its version and health; an ACP
// agent that is not installed is missing.
type Agent struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Status  string `json:"status" enum:"ok|warning|error|checking|paused|needs_login|missing|off"`
	Error   string `json:"error"`
	// Builtin is a provider deck was started with, which the owner may turn off.
	Builtin bool `json:"builtin"`
	// Own is an ACP agent the owner added, which the owner may remove.
	Own bool `json:"own"`
}

// Account is one sign-in of the owner's: a login of a CLI, an ACP agent or a connection with its key, with what it
// serves and its state. spec: MDL-045
type Account struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	// By is what it signs in by: a login of a CLI, an ACP agent or a connection reached by its key.
	Type string `json:"by" enum:"cli|acp|key"`
	// Group is the heading of its card in the owner's words: the maker of the models it reaches, an aggregator by its
	// own name, Local, Services (no model of text or agent) or Agents (an agent no account's model runs in).
	Group string `json:"group"`
	// Harness says what runs its work: its CLI, or the agents its models run in, with a version or an error each.
	Harness string `json:"harness,omitempty"`
	Agent   string `json:"agent,omitempty"`
	Logo    string `json:"logo"`
	// Logos are the marks of the models it serves, each once; Models counts those models.
	Logos  []string `json:"logos"`
	Models int      `json:"models"`
	// Status is its last check; Line says it in one line, Error in full.
	Status string `json:"status"`
	Line   string `json:"line"`
	Error  string `json:"error,omitempty"`
	// Serves says the modules and commands that work on it, or why none does; Works are all of them, Idle the why.
	Serves string   `json:"serves"`
	Works  []string `json:"works"`
	Idle   string   `json:"idle,omitempty"`
	// Give are the works it may take, by their titles as {value, label} items for deck.assignment_set's assignments,
	// GiveGroups the module of each and GiveNotes the model each has now.
	Give       []Option `json:"give"`
	GiveGroups []string `json:"give_groups"`
	GiveNotes  []string `json:"give_notes"`
	Limit      string   `json:"limit,omitempty"`
	// Quotas are the windows of a subscription's limit, each in words and the percent of it used.
	Quotas  []Quota `json:"quotas,omitempty"`
	Builtin bool    `json:"builtin"`
	// Connection is the connection of an account of type key, as its form edits it.
	Connection *Connection `json:"connection,omitempty"`
}

// Quota is one window of a subscription's limit as the owner reads it: "5 hours: 44 percent used, resets at 16:40".
type Quota struct {
	Text string `json:"text"`
	Used int    `json:"used"`
}

// AccountAdd is a kind of account the owner may add now, with the name the next one of it takes; Taken are the
// names accounts and models have already; Modules says which modules will work on it.
type AccountAdd struct {
	Kind    string   `json:"kind"`
	Type    string   `json:"by" enum:"cli|acp|key"`
	Taken   []string `json:"taken"`
	Title   string   `json:"title"`
	Text    string   `json:"text"`
	Logo    string   `json:"logo"`
	Name    string   `json:"name,omitempty"`
	Modules string   `json:"modules,omitempty"`
	// URL and API are the address and the API a provider of keys is reached by; none for the owner's own server.
	URL string `json:"url,omitempty"`
	API string `json:"api,omitempty"`
	// Back is an account the owner removed that deck keeps itself, which deck.account_switch turns on again.
	Back bool `json:"back,omitempty"`
}

// Ledger is what a read of the models tells the accounts: the models, the works of the modules and who works on a
// login of a CLI.
type Ledger struct {
	Seats []Seat
	Jobs  []Job
	// Holders are the titles of the modules that work on login of the CLI cli by their right on it.
	Holders func(cli, login string) []string
}

// Seat is a model of a workspace as an account reads it: what it works through, its kind and mark, its last check,
// its label, the works that go to it (Places) and why the fit of a work left it out (Left).
type Seat struct {
	Name, Login, Connection, Agent string
	Kind, Logo                     string
	Status, Error, Label           string
	Places, Left                   []string
}

// Job is a work of a module the owner may give a model: its module's title and its own, the assignment that sets it,
// the models that fit it and the one it runs on now.
type Job struct {
	Module, Title          string
	Role, Project, Command string
	Fits                   []string
	Now, NowLabel          string
}

// RoleWord names a kind of work in the owner's words, so that agent work and one answer of a text model read apart.
func RoleWord(role string) string {
	if w, ok := roleWords[role]; ok {
		return w
	}
	return role
}

// roleWords are the English words of the kinds of work.
var roleWords = map[string]string{"agent": "agent, with tools", "text": "text, one answer", "search": "Search the web",
	"stt": "Speech to text", "tts": "Read text aloud", "image": "Draw pictures", "music": "Make music", "video": "Make videos",
	"widget": "The look of cards"}
