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
	Type  string `json:"by" enum:"cli|acp|key"`
	Agent string `json:"agent,omitempty"`
	Logo  string `json:"logo"`
	// Status is its last check; Line says it in one line, Error in full.
	Status string `json:"status"`
	Line   string `json:"line"`
	Error  string `json:"error,omitempty"`
	// Roles are the kinds of work of the workspace assigned to it, Serves them in words with the modules it works in.
	Roles  []string `json:"roles"`
	Serves string   `json:"serves"`
	// Can are the kinds of work it may take still, in the words of CanLabels; Model is the model they go to.
	Can       []string `json:"can"`
	CanLabels []string `json:"can_labels"`
	Model     string   `json:"model,omitempty"`
	Limit     string   `json:"limit,omitempty"`
	Builtin   bool     `json:"builtin"`
	Removable bool     `json:"removable"`
	// Connection is the connection of an account of type key, as its form edits it.
	Connection *Connection `json:"connection,omitempty"`
}

// AccountAdd is a kind of account the owner may add now, with the name the next one of it takes; Taken are the
// names accounts and models have already.
type AccountAdd struct {
	Kind  string   `json:"kind"`
	Type  string   `json:"by" enum:"cli|acp|key"`
	Taken []string `json:"taken"`
	Title string   `json:"title"`
	Text  string   `json:"text"`
	Logo  string   `json:"logo"`
	Name  string   `json:"name,omitempty"`
}

// Seat is a model of a workspace as an account reads it: what it works through, its last check, the kinds of work
// it fits, those of the workspace's defaults it serves and the modules its work is in.
type Seat struct {
	Name, Login, Connection, Agent string
	Status, Error                  string
	Can, Serves, Modules           []string
}

// RoleWord names a kind of work so that agent work and one answer of a text model read apart.
func RoleWord(role string) string {
	switch role {
	case "agent":
		return "agent, with tools"
	case "text":
		return "text, one answer"
	}
	return role
}
