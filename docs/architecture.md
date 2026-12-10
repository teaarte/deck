# deck under the hood

How deck is built, what a module looks like, and how to build and test deck. For what deck is, see the
[README](../README.md). The package map and the rules of the code are in [CLAUDE.md](../CLAUDE.md).

## The shape

deck is **one Go binary**. SQLite and the web client are embedded in it, and there are no queues, cloud services
or helper daemons.

```mermaid
flowchart LR
  you([You]) -- desktop · screens · chat --> web[Web client<br/>PWA]
  web -- HTTP · SSE --> registry{{Command registry}}
  triggers[Schedules & triggers] --> registry
  registry --> runner[Process runner]
  runner --> agents[Agents<br/>Claude Code · Codex · ACP]
  runner --> scripts[Scripts · tools<br/>sandboxed]
  agents & scripts -- MCP / HTTP gateway --> registry
  agents & scripts -- model proxy · Egress --> net((Models · web))
  registry --> store[(SQLite)]
  store -- topics --> bus[Event bus] -- SSE --> web
```

**Everything goes through one door.** Buttons, the API, Deki, schedules, scripts, agents and deck's own screens all
call the same commands through one entry of the gateway (`gateway.Call`). A tool of an agent's CLI and a call of a
model through deck's proxy are no commands, but they are decided by the same gathering of facts (`verdict`) and the
same table (`decide`). So rights, confirmations, the journal and the feed are decided in one place. The owner's yes to
a waiting call makes the same call again with the fact of that answer.

- **Commands.** Every action is a command: `deck.<name>` is built into deck, and `<module>.<name>` comes from a
  manifest. A module declares the rights of deck's catalog it may ask for (network, login, data, files, money, send,
  modules); the owner's answers live apart from the manifest. A button the owner presses is the yes to the calls its
  row lists (`allows`), never to money, data, secrets, rights or modules. Changes made without the owner go to Today
  as one "Done without you" line per run, with an undo. A waiting ask closes by itself once it is no longer needed or
  what it acts on has changed.
- **What goes out with and without the owner's yes.** Enabling a module answers always to the rights it declares that
  stay near it: its files and folders, the data of its own tools, deck's records of the runs and models of the modules
  it names, and the hosts its programs' network right names, which they reach and send to without asking. The
  subscription login, money, sending in the owner's name, other modules, other modules' data, a body posted to a tool
  that reads, the network of agents' shells and every host (`*`) wait for the owner's first answer: once, for this
  work (the process and what it starts), always, or no. Always to one of them takes a fresh passkey. A turn is
  **marked** when it read text from outside deck (a page, an outside tool's answer, data that holds such text, or the
  network of its box) and holds something of value (a subscription login, or its module's data in a box without
  network). A marked turn's ways out — sending, money, another module, a host its module holds but does not name, a
  body posted to a tool — and its changes of what an enabled module runs wait for the owner's yes to that very call,
  whatever was answered always. The owner's own start of a work (a press on the module's screen, or Deki's turn on
  the owner's own words that read nothing from outside) is the yes to that work's changes of its own module's prompts,
  skills and scripts, which go to "Done without you" with an undo. The own web search of Claude Code and Codex runs
  outside deck and does not mark a turn; it is off where the CLI runs in deck's box (Linux, deck's image) and on on
  macOS (a deck without Docker or a Mac node).
- **Auto mode.** The owner turns it on with a fresh passkey, for a while or until turned off (`deck.auto_mode_set`).
  While it is on, deck allows by itself only the calls it can undo; a call out of deck, money, a delete without trash,
  a new right, a secret or a sign-in still asks.
- **Store and events.** One writer transaction at a time, with readers apart. Every committed write publishes the
  topic of its table on the bus. A screen read declares its topics, so the client refreshes over SSE only when that
  data changes, without polling.
- **Process runner.** It starts agent turns, scripts, HTTP and MCP tools and model calls, each in its own work
  folder. Agent turns take slots and the rest wait. The runner handles deadlines and resume. When a turn is refused
  or goes silent, it hands the turn to the next model of the assignment.
- **Providers.** One interface with one outcome of a turn: `claudecode` (the Claude Code CLI), `codex` (Codex
  app-server, a generated protocol) and `acp` (an ACP agent such as Goose, run in deck's sandbox on a model reached
  through deck's proxy). Each has a self-check; a red one is checked again every 30 minutes. A built-in CLI that is
  not installed is off by itself, and the owner may turn an installed one off (`deck.provider_switch`).
- **Gateway.** Each process gets deck's MCP server. It exposes the module's commands as tools, questions and
  confirmations to the owner, and the deck commands the module may call. Scripts reach deck over an HTTP entry with
  a per-run token. The model proxy holds the keys, so a module does not see one. `egress` is the only way out to the
  web: a name resolves once and reaches only public addresses, and a host a manifest names is added only when public.
- **Tools and secrets.** A module reaches a service through HTTP tools of its manifest (method, URL template, headers,
  body, input and result schemas) and MCP servers deck starts for it. A secret goes into a header or a JSON body as
  `$secret.<name>`, or is the whole URL of a private link limited to exact `hosts` and https. Secrets and API keys lie
  sealed (AES-256-GCM) by a key outside deck's folder ([install.md](install.md#the-key-of-secrets)). deck cuts every
  secret, in any echoed form, out of answers, errors, health and the journal.
- **Files.** What a run leaves in its results folder becomes stored files of its process or record. A process may
  delete the files its own run made and those of its module's records and data folder; each is a line of "Done
  without you" with an undo.
- **Sandbox.** Every foreign program — a script, an MCP server, Claude Code, Codex, an ACP agent — runs through one
  function, `sandbox.Run(Box)`: bubblewrap on Linux and in deck's image; on a Mac (a node, or a deck without Docker)
  scripts, MCP servers and ACP agents run under `sandbox-exec`, while Claude Code, Codex and deck's browser run
  outside it, as the owner. A box's only network path is the `Door` to deck's proxy. A process sees its own folder,
  the folders the owner granted and the environment deck gives it. In the image deck runs as `deck` without
  capabilities, and `compose.yaml` gives the container `seccomp.json`, `systempaths=unconfined` and the AppArmor
  profile `deck-box`; without them deck starts no foreign program and Health names the missing lines.
- **Nodes.** deck in a container reaches the models, agents and folders of another machine through a node: the same
  binary there (`deck -join … --install`) holds one outgoing connection, over which deck speaks HTTP/2 to it. The node
  keeps its own list of what deck may use (ports of its loopback, agents, folders). A turn of `<agent>@<node>` or of a
  folder of the node runs there, with a copy of its run folder and the module's data, which come back to deck at its
  end. More in [node.md](node.md).
- **Screens are data.** The server resolves a stored screen into the messages of deck's UI protocol — a tree of nodes
  with each block's data, or a patch of one block — from a block catalog (`schemas/catalog.json`): tables, lists and
  boards, cards, forms, stats, charts, diagrams, media, a file manager, tabs, columns and dialogs. The client is one
  adapter of the protocol: it only draws them, and a button sends its action back. A button may also open an outside
  link in a new tab on the owner's press. Anything the catalog lacks, a model writes as an MCP App: a `custom` block
  in a sandboxed frame on a second origin. deck's own screens are data as well, in `internal/app/screens/shipped/`:
  Today, Schedule, Spend, Files, Settings (with its tabs Models, Modules, Rights, Health, Memory, Devices, Look and
  Advanced), a module's settings, a process, a draft, the island and the chat. What deck says to people is one
  dictionary, `internal/words/ru.json`.
- **The desktop.** Modules are cards on a desktop, grouped in folders; deck keeps one layout per device and number of
  columns. A module's card is its `widget`: a small screen of the catalog's blocks with the `sizes` it fits, read
  through the same path and topics as a screen. A card lays its blocks in its height: those that fit show in their
  order, a chart grows over the room left, and a module without a widget shows its cover. The **dock** at the foot
  holds the pinned modules; its gear opens Today, deck's screens and the arranging of the desktop. The **island** at
  the top is deck's one attention: what waits for the owner, a module waiting to be enabled, and Today unfolded in
  place. The chat slides in from the right, a sheet on a phone.
- **Models are settings.** Accounts (subscriptions, API keys such as OpenRouter, Google, Anthropic or Groq, any
  OpenAI-compatible or local server, agents), models with kinds and prices, and assignments with fallbacks are
  declared once in deck. Each command of a module, and each role of Deki, has its own model. A usage limit pauses what
  its answer speaks of (a model, every free model of an OpenRouter account, or a subscription's login, whose 5-hour
  and weekly windows the account shows; new turns go to the next model at 98 %), and a call skips a paused model.
  Search is a model of kind search too: SearXNG beside deck, and a search whose engines do not answer hands the query
  to the next search of the role.
- **Deki, the master.** Deki is a built-in project (`master/`): its prompts, skills and commands such as reply, long
  work, daily review and the nightly `sleep` of memory. It works through the same registry with its own rights. It
  builds and changes modules with the skills in `skills/`: `module-builder` (what a manifest can do),
  `module-conventions` (the layout, script contract, checks and review of a module's code), `code-project` and
  `memory`. After an update it reads `master/changes.md` and brings the modules in line. What deck ships (the master
  and the skills) is laid out on start by `docs.Ship`, which merges another's edit into deck's new text.
- **Memory.** Memory is documents: the owner's facts in `memory/` of the project `master`, each project's own in its
  `memory/`, with an index (`MEMORY.md`) that reaches the prompts as data. A fact of `type: lesson` is what an agent
  learned; the lessons of a command reach its next runs. `deck.memory_search` finds words in memory; Settings → Memory
  shows it all as a diagram (`deck.memory_map`).
- **Blocks in the chat.** A reply turn of Deki may show one block of the catalog under its text
  (`deck.chat_block_show`: options, a form, a table, a chart or a card). Options and a form are an ask, as every
  question to the owner: the answer, given in the chat or Today, comes back to the topic as the owner's next message.
- **Failures** have one form (`internal/fault`): a type from a closed set, whose failure it is, a text and details.
  A script reports its own failure as `{"error", "type", "details"}` on stdout with a non-zero exit.

## Rights, requests and trust

What the owner sees of the rules above.

- **The ask card.** What waits for the owner is one card, alike in the island, Today and the chat. It says in plain
  words what the call will do and for which module, and why the caller asks; the mechanics (the input, a diff of a
  prompt or script, where outside text came from) sit under Details. Its buttons are Allow once, For this work,
  Always where always may be given, Deny, "No, and do not ask again", "Deny because…" (the reason goes back to the
  agent) and Later, which sets it aside until a time the owner picks. **Allow all** answers every waiting ask at once.
- **Rights** (Settings → Rights) lists every right of every module in group tiles, with given and unused counts: what
  it lets the module do, why in the module's words, the answer and since when, and when it was last used. Revoke turns
  an always back into an ask; a group's unused rights revoke at once. Deki's rights are deck's own, without buttons.
  **Report** of a module (`deck.project_report`) says what it did in a period by its rights: the hosts reached, the
  calls that needed a right, made or refused, turns on a login, paid model calls and turns that read text from
  outside.
- **«I checked it: trust».** A module whose data holds text from outside deck marks every turn that reads it. Once the
  owner has read the data and found nothing in it that instructs an agent, «Trust the data of a module» on Settings →
  Rights (`deck.project_trust`, with the passkey) takes the mark off for later turns. What an automation token writes
  is text from outside too; «I checked it: trust» on its row in Settings → Advanced (`deck.token_trust`) makes its
  words the owner's. Trust a token when you control what it writes, such as your own shortcut.

## A module

A module is a manifest, documents (prompts, skills), scripts and screens. It contains no Go code.

```json
{
  "version": 19,
  "title": "Reading list",
  "collections": [{"name": "items", "key": "title", "description": "An article.",
    "schema": {"type": "object", "properties": {"title": {"type": "string"},
      "status": {"type": "string", "enum": ["inbox", "reading", "done"]}}}}],
  "commands": [{
    "name": "collect", "title": "Collect",
    "description": "Reads the feeds and adds new articles.",
    "input": {"type": "object"},
    "executor": {"type": "agent", "prompt": "Read my feeds and add today's articles to items."}
  }],
  "triggers": [{"command": "collect", "cron": "0 8 * * *", "skip_missed": true}],
  "screens": [{"name": "board", "title": "Reading list", "blocks": [
    {"type": "list", "title": "Articles", "source": {"collection": "items"}, "item": {"title": "title"}}]}],
  "widget": {"name": "reading", "sizes": ["1x1", "2x1"], "blocks": [
    {"type": "stat", "title": "To read", "source": {"collection": "items", "where": "status == 'inbox'"}}]},
  "menu": ["board"]
}
```

The schema is `schemas/manifest.json`; the format is 19 (`manifest.FormatVersion`), and `master/changes.md` lists
what changed for modules. A command can run an agent, a script, an HTTP or MCP tool, or a model call. A script is
Python, run by `uv run --script` on deck's one Python, which installs the packages of its PEP 723 block through deck's
proxy. A trigger runs a command on a cron schedule, after another command, or on a failure. `rights` lists what the
module may ask the owner for, each with why; a declaration grants nothing by itself. On start, deck rewrites stored
manifests of an older format to the current one.

Deki builds modules from an interview with the `module-builder` skill
([skills/module-builder](../skills/module-builder/SKILL.md)). A module exports to a `.zip` without secrets, records or
data, and imports from one as a draft. The owner reads what the draft may do before enabling it.

## Build and run

You need Go 1.27.1, Node.js 24 for the client and at least one agent CLI on the machine (`claude` or `codex`).
Installing and running deck for use is Docker ([install](install.md)); nodes are in [node.md](node.md).

```bash
go generate ./web                           # type check and build the embedded client (web/dist, not in git)
go build -o deck ./cmd/deck
./deck key                                  # the key of secrets, once (~/.config/deck/secrets.key)
DECK_HOME=/tmp/deckhome ./deck              # prints http://deck.localhost:7700 and the link that pairs (default home ~/.deck2)
sqlc generate                               # after editing internal/store/queries or migrations
```

The SQLite driver is pure Go, so `CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -o deck ./cmd/deck` builds for a Mac
with Apple silicon. On start, deck migrates the database and the stored manifests to the current format; a base older
than v0.3.2 is refused before anything touches it.

**Releases and updates.** A tag `v*` on a commit of master that CI made green runs `.github/workflows/release.yml`. It
builds `deck-darwin-arm64`, `deck-linux-amd64` and `deck-linux-arm64`. `.github/sign-release.sh` writes
`release.json` with the size and sha256 of each file and signs it with the ed25519 key in the secret
`DECK_RELEASE_KEY` of the GitHub environment `release`. The job that signs checks out only that script and deck's public key, from master,
and checks its sha256 against the one the workflow pins, so no Go code of the tag runs with the key. The public key is
`internal/release/release.pub`, built into deck; `deck -version` prints the version and build. A released binary reads
the latest release once a day and shows Update in Settings → Advanced; `deck.update_install` takes a snapshot, puts
the new binary in place and restarts deck. A start that finds that update already tried goes back to the old binary
and its snapshot.

**Server image.** The same workflow builds `Dockerfile` on native amd64 and arm64 runners, pushes
`ghcr.io/teaarte/deck:<version>` and `:latest` with provenance, and signs the image by its digest with cosign, keyless
by the workflow's OIDC identity. `compose.yaml` runs it on 127.0.0.1:7700 and 7701, beside SearXNG; with a domain
(`DECK_DOMAIN` and the profile `domain`) Caddy is in front, HTTPS on 443 and the second origin on 8443, and deck takes
X-Forwarded-For only from Caddy (`-proxy caddy`). A deck in an image does not replace itself: a newer one is a newer
image. Claude Code and Codex sign in from Settings → Models (`deck.agent_login`); their logins live in the volume
`deck`; a second subscription of a CLI is an account of its own with its own sign-in. `move-to-docker.sh` brings the
folder of a deck that ran without Docker into that volume.

## Tests

These are scenario tests through the real registry and gateway, on a real SQLite in a temp dir, with a fake
provider. The two exceptions, the contract tests of a provider adapter on recorded streams and the table tests of
`lint.Tabled`, are in the Rules of [CLAUDE.md](../CLAUDE.md).

```bash
go test -race -timeout 30m ./...
DECK_REAL_BROWSER=1 go test ./tests/scenarios/browser -run TestRealBrowser -v   # the client in a real browser
DECK_REAL_CLI=1 go test ./tests/scenarios/real -run TestRealClaudeCode -v      # the real Claude Code
DECK_LINUX=1 go test ./tests/linux -v                                          # bubblewrap and deck's image user, in docker
DECK_SERVER=1 go test ./tests/scenarios/real -run TestServer -v                # compose.yaml on a bare docker, updates from v0.3.2
```

The runs against Codex, ACP agents on local models and package installs are listed in [CLAUDE.md](../CLAUDE.md). The
code rules (`internal/lint`) are checked by `go test ./tests/lint`.

## Stack

Go · SQLite (modernc, sqlc, goose) · MCP (go-sdk) · React + Vite + Mantine v9 · MCP Apps
(`@modelcontextprotocol/ext-apps`) · `sandbox-exec` / bubblewrap.
