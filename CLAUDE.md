# deck2

Personal control panel for AI agents: one Go binary, SQLite, web client. Spec: `spec/SPEC.md` (generated), its method
`spec/README.md`; `spec/docs/spec.md` is history, not truth. Gate: `spec/tools/gate.sh`. Rules: `.claude/rules/`, copies
made by `spec/tools/sync_rules.py`.
Protocol facts: Claude Code — `spec/docs/spikes/claude-code.md`, Codex app-server — `spec/docs/spikes/codex.md`.
`spec/` is the private repository `teaarte/deck-spec` cloned in place (kept out of this one by `.git/info/exclude`):
the spec, plans, reviews and session journals; `docs/` keeps only what README links to. A worktree has no `spec/`.

## Commands

- Build: `go generate ./web` (the web client: type check + `web/dist`, which git does not keep), then
  `go build -o deck ./cmd/deck`; without the client the binary serves a page that says it is not built
- Run: `./deck key` once (the key of secrets, `~/.config/deck/secrets.key` or `DECK_SECRETS_KEY_FILE`, outside
  `DECK_HOME`), then `DECK_HOME=/tmp/deckhome ./deck` (prints http://deck.localhost:7700 and, until a device pairs, the link that
  pairs one; `./deck pair` makes the next; the next port is the second origin of `custom` blocks); as the owner and
  everyone else installs it: Docker + `compose.yaml` (README, "Get started"; docs/install.md)
- Tests: `go test -race -timeout 30m ./...` (one wait, `Until`, two minutes, ×4 under race or `DECK_TEST_SLOW`)
- Real Claude Code end-to-end test: `DECK_REAL_CLI=1 go test ./tests/scenarios/real -run TestRealClaudeCode -v`
- Real Codex end-to-end test (skipped without `codex`): `DECK_REAL_CODEX=1 go test ./tests/scenarios/real -run TestRealCodex -v`
- The ACP agent Goose on a local Ollama: `DECK_REAL_ACP=1 go test ./tests/scenarios/real -run TestRealACPAgents -v`
  (`DECK_OLLAMA_MODEL`, default `laguna-xs-2.1:nvfp4`; a cloud model: `DECK_ACP_URL`, `DECK_ACP_MODEL`, `DECK_ACP_KEY`)
- Script packages from PyPI and npm through deck's proxy: `DECK_REAL_PACKAGES=1 go test ./tests/scenarios/real -run TestRealScriptPackages -v`
- Web client in a real browser (Playwright MCP; builds `web/dist` when its sources are newer):
  `DECK_REAL_BROWSER=1 go test ./tests/scenarios/browser -run TestRealBrowser -v` (`DECK_SCREENSHOTS=<dir>` keeps screenshots); the golden flows CI runs on
  every push: `.github/golden.sh` (the list of their tests, one retry)
- The README's screenshots on demo modules: `DECK_REAL_BROWSER=1 DECK_SCREENSHOTS=<dir> go test ./tests/scenarios/browser
  -run TestRealBrowserShowcase -v`, then `docs/screenshots/<name>.png` from `<dir>/TestRealBrowserShowcase/web-readme-<name>.png`
  (quantized to 256 colours)
- Scenario tests on Linux (bubblewrap sandbox, a user without privileges as in deck's image and WSL2, the three
  `security_opt` lines of `compose.yaml`, needs docker):
  `DECK_LINUX=1 go test ./tests/linux -v`
- deck's image from `compose.yaml` on a bare docker (docker in docker, Codex on a model of the test), and its update
  from every release from the floor v0.3.2 (its image and its binary over the air): `DECK_SERVER=1 go test ./tests/scenarios/real -run TestServer -v`; `compose.yaml` needs
  `seccomp.json` beside it and the AppArmor profile `deck-box.apparmor` loaded on a host with AppArmor
- Regenerate SQL code after editing `internal/store/queries/*.sql` (one file per area) or migrations: `sqlc generate`
- Regenerate the Codex protocol types from the installed CLI: `go generate ./internal/provider/codex`

## Layout

A map of the packages: what each owns and the one place to look for a kind of thing. Files are named by what they
hold; look inside a package for the rest.

- `cmd/deck` — entry point and flags.
- `internal/app` — the wiring only: `New` is `wire` (deck's folder first, the base opened and migrated, every service
  built from the functions of the others — a test checks none is left unset — and deck's commands built once,
  `builtins.go`), `upgrade` (the steps of the start in one table with their error policy, then the stored manifests, themes and
  models settled, `upgrade.go`) and `settle`
  (what deck follows and says of itself); `Start` runs before the loop (the triggers reconciled, `Recover`, what the
  tick redoes), `Loop` and `Tick` after it (the harness starts and
  ticks deck by the same two); it collects the commands of modules (`modules.go`); background work goes through
  `Go(func(ctx)) bool`.
  Each domain is a package `app/<area>` with a `Service` of narrow dependencies and `Commands()`; no domain imports
  `internal/app`. Who may touch what is `internal/access`. Deck's screens are data in `app/screens/shipped/` (a file a
  screen). `app/models` — the assignments and the list of models, the route and the call of a model (they
  import `internal/gateway` and `internal/process`, so they cannot sit by the proxy `internal/modelproxy` in its layer;
  connections and models are set in `app/providers`); `app/web` — `web_search`, `web_fetch`;
  `app/project` — a project, its manifest and save checks, its import as a draft and its readiness; `app/rights` — the
  rights of modules, their rows (`RightRows`, the like folded by `Fold`, the presses of the answers), the owner's
  answers and their report; `app/modules` — a module as a folder, a .zip, a starter, its
  data; `app/frame` — the reads of the frame: the menu with its pulse, Today, the layout of the tiles,
  `commands_list` and `command_describe`; `app/screens` — `screen_get`, the check of screens, forms, the shipped screens.
  `app/use` — how the owner uses each module: the screens and tabs the owner's devices read and the commands the
  owner called, counted a day in memory, written at the tick, kept 13 weeks; `module_use_list`.
- `internal/words` — `ru.json`, the one dictionary of deck's words — of screens, of commands, of the client and of the
  sentences deck writes, phrases with verbs too (`manifest.TrText`); `words.In(lang)`. One phrase a meaning (`lint.Words`).
- `internal/registry` — every input (API, MCP, triggers) calls commands through it; input schemas are limited to
  App Intents types; `Def` takes the schema from a tagged input struct, `Read` declares a read with its result type
  and event topics (screens read only these; a read without topics panics, `registry.Static` for none; the API says them in the header `Deck-Topics`, `Follows` adds those of other reads); a command
  not written in Go is `registry.Loose`, the policy of the gateway `Command.Gate`; deck's commands are named
  `<entity>_<verb>` (`_list`, `_get`, `_delete`, `_revoke`), a name of one only through `registry.Deck`/`IsBuiltin`;
  the reserved fields of an input (`retry_key`, `allows`) only the registry adds and takes out.
- `internal/store` — SQLite: one writer (`Tx`; no network or waiting inside), four readers apart that stay open with their pages; a committed write
  publishes the topic of its table (`changes.go`; a table is in a scope or `silent`); SQL goose migrations from the base
  `00090_base.sql` (the schema of v0.3.2), the Go ones given to `Open` by `internal/upgrade`; sqlc queries one file per area (`db/` is generated); deck's one clock `Store.Now` (`clock.go`:
  `Wall` for the world outside and a deck without a base, `Start` a stopwatch for a wait or a meter in real time).
- `internal/events` — the bus: a topic with the project and workspace it changed in; no event is dropped. deck's own
  observers only `Follow` it: beside the commits, merged by workspace with the projects changed. Topics are its
  constants (`topics.go`); a topic written out elsewhere fails `tests/lint`; the store hands it `Changed` events.
- `internal/manifest` — the manifest of a module (one format, `version.go`): types, parsing, checks of screens by
  part, expressions (`Where`, `Resolve`), the catalog of seven rights (`catalog.go`), what a module declares and
  holds (`rights.go`: `Holds` the one "granted?", `ToolRight`), the structural merge `Ship` uses (`merge.go`), texts
  and their translation (`words.go`); one ordered JSON (`json.go`),
  one reader of an object schema (`ObjectOf`), one reference to a secret (`SecretRef`), defaults in one step of
  `Parse`.
- `internal/docs` — documents with revisions, skill files, the manifest reader and the owner's answers to its rights
  (`Rights`, `Grant`, the table `right_grant`); `Ship` lays out what deck ships (master, skills) with a merge of others' edits and removal.
- `internal/process` — the runner of processes: turns of agents, scripts, tools and models, slots, resume, the
  deadlines (`Due`), the hand-on of a refused or silent turn to the next model (`handon.go`, `watch.go`), what a
  process left (`left.go`); what it needs from deck is `Deps`, the rest of deck as three ports it declares
  (`ports.go`: `Router` who answers, `Brief` what a turn is given, `Places` where the work runs) that app fills by
  embedding the services.
- `internal/provider` — model providers behind one interface and one `Result` of a turn (its failure a `*fault.F`): `claudecode`, `codex`
  (generated protocol), `acp` (an ACP agent in deck's sandbox on a model through deck's proxy), each on
  `sandbox.Run`; a CLI's home per project (`home.Agent`) with its one login (`Homed`), deck's MCP server at the door
  of the box (`MCP`); one self-check (`ShellCheck`); the version CI tests a CLI with is the ARG of `Dockerfile`
  (`provider.CIVersion`, embedded by the root package).
- `internal/gateway` — one work over one call: deck's MCP server of a process (permissions, questions,
  confirmations, commands as tools), the HTTP entry of scripts and automations, `Permit` by the rules of a command.
- `internal/egress` — the one way to the web: a name resolves once, a request dials its addresses (`Pin`,
  `Client`, each redirect checked), a name reaches only public ones (NAT64 and 6to4 by the IPv4 they carry), the host
  of a URL a manifest names only when public (`With`); `Proxy` of the Door, `Fetch` a page — new outbound HTTP goes
  through it. A test binary dials no address on the internet unless a test of real programs runs (`harness.Needs` calls
  `egress.Online`); `AsPublic` lets a test's service on loopback stand for a public one.
- `internal/upgrade` — what an older deck left raised to what this one reads: the Go migrations of the base
  (`Migrations` after v0.3.2), the floor of updates (`Floored`: a base before v0.3.2 is refused),
  a manifest of format 16 or later an import brings raised to the current one, `manifest.FormatVersion` (`Manifest`).
- `internal/modelproxy` — deck's proxy of models: what a call asks (`AskOf`), one `Handler(Policy)` for scripts and
  agent turns, `SendHops` the one loop of fallbacks, the usage of an answer; every connection, a local one too, goes
  through the transport of its `Target` (`app/models` `Service.target`), the place a node's connection takes.
- `internal/money` — how deck writes a sum (`Dollars`, the rule the client's `format.ts` shares) and what the calls of a
  model spent (`Spent`).
- `internal/fault` — the one form of a failure: a type of a closed set, whose it is, text and details; a script
  reports its own as `{"error", "type", "details"}` on stdout with a non-zero exit. One Go type of a failure,
  `*fault.F`: a refusal of a call at its entry is one of a kind `fault.Call…` that only the constructors of `registry`
  make (`registry.Refuse`, `Invalid`, …; they add `deck: `), read by `fault.Refusal`; `fault.Status` is the HTTP status
  of either.
- `internal/theme` — the themes of deck: the schema and catalog (`schemas/theme.json`), the check of tokens, parts,
  limited CSS and contrast, the CSS the client wears; the shipped themes in `shipped/`. `app/themes` its commands.
- `internal/settings` — the settings of a workspace read by the `*db.Queries` given (`app/settings` its commands).
- `internal/health` — health rows: state of what deck runs or reaches; events go to the feed.
- `internal/ask` — the broker of what waits for the owner; `app/asks` its commands.
- `internal/protocol` — deck's UI protocol (ADR-031): its message types generated from `schemas/catalog.json`
  (`go generate`), a whole screen (`Screen`, a tree of nodes) or a `Patch` of one block, and the one encoder `Encode`.
- `internal/screen` — stored screens resolved into the protocol's messages (blocks, data, actions, forms, topics, i18n):
  the containers of a manifest stay deck's `columns`/`tabs`/`dialog` nodes; data goes only by the id of a block;
  `deck.screen_get` with `block` reads one block, the blocks of a closed dialog get no data, a source's `limit` is a page.
- `internal/api` — HTTP API, SSE, files and the second origin of `custom` blocks (`Sandbox`: the guard of
  `sandbox.html` stays its first script — no WebRTC, no frames).
- `internal/sandbox` — the box of every foreign program, `Run(Box)` (bubblewrap on Linux, folders mounted by what it
  opens; on macOS — a node or deck without Docker — `sandbox-exec`, the CLIs of Claude Code and Codex outside it),
  `Door` the one way out (no door, no network), `Env` the one environment, `Find`/`Path` the one search of
  programs (deck's PATH, then the login shell's, then the folders of installers).
- `internal/txguard` — the mark of a context inside an open `Store.Tx` (L0, below `egress`, which checks it and sits by
  `store`); `Check` at the doors (every request of
  `egress`, `sandbox.Run`, `provider.Run`) panics in a test binary and logs in deck; a `context.Background` passes.
- `internal/untrusted` — text deck did not write, shaped (`Cut`, `Line`, `Block`) before a prompt, an ask or a
  journal.
- `internal/files` — the files a command input points to and tools answer with (the files service is `app/files`).
- `internal/home` — the layout of deck's folder, the one check that a path is inside a folder (`Within`, `Real`,
  `Resolve`) and the one way to write a file whole (`WriteFile`, `Create`/`Keep`, `Fresh`).
- `internal/auth` — signing the owner's devices in: codes of `deck pair`, passkeys by origin, a device without a
  passkey by a code the owner approves with a passkey, a device for each browser, the sessions of their cookies; no
  owner token.
- `internal/boxes` — the one place the rights of a module become the box of its program (it imports `manifest`, so it
  cannot fold into `sandbox`, a package of the same layer).
- `internal/node` — a node (`deck -join`): deck's side holds the one connection each node opened, the node's side
  serves deck's calls to its loopback, agents and folders by its own list (`allow.go`).
- `internal/script`, `internal/trigger`, `internal/tools` (+ `internal/mcphost`), `internal/release`,
  `internal/nonce` (random hex and tokens, used from L2 to the domains) — what their names say.
- `internal/lint` — code rules checked by `tests/lint`; `layers.go` is the table of layers L0–L9 (an import goes only
  down, a domain only `internal/app` imports, a package in no layer is an error); the rules of Go (`rules.go`: os/exec
  only in sandbox, HTTP clients only in egress, file writes only in home, the environment only in cmd/deck, the OS only in the
  adapters (`goos`: sandbox, node, cmd/deck, the asset name of release), …) keep
  their current exceptions by symbol (`file#Func`, `file#Type.Method`, a file alone) in `exceptions.go`, a list that only shrinks; an interface has at most six
  methods (`port`); a domain calls another through an interface of the few methods it needs, which it declares.
- `starters` — the modules deck offers on its first run, a folder each as `deck.project_export` makes it; data, no
  code of deck for any of them, roles rather than the connections of their author.
- `master` — the built-in project master (manifest, prompts, skills) and `templates`, deck's texts for agents: the
  rule every agent follows (`agent.md`), the prompt of a command, the words of a chat turn.
- `skills` — the skills deck ships to agents; `schemas` — manifest schema, screen block catalog with the protocol's messages, App Intents rules,
  the rules of names (`names.go`) and the one compile of a JSON Schema; `deck_only` marks what only deck's own screens use (the format a model reads drops it, a module with it warns).
- `web` — the client: Vite + React + Mantine v9, one adapter of deck's protocol: `src/protocol` draws every screen (a
  `Store` of nodes and block data that applies a patch, one `registry` of renderers, the host `ProtocolView`), its
  types generated into `src/lib/protocol.gen.ts` and `catalog.gen.ts` by `scripts/catalog-types.mjs`, no outside renderer;
  folders by owner in `src/` (`app` the frame, its `Backdrop` the theme's background and a screen change a fade, a cut
  under reduced motion, `protocol`, `screen` the host of a screen, `apps` the desktop's cards of modules, `blocks` a folder or file per block,
  `widgets` (`WidgetView` draws a widget node's blocks in order, those that fit the card's height, a chart taking the
  room below, on `data-surface="widget"` in the theme's shell; a skin adds only its glow, a picture layer and a shader),
  `chat`, `ui` (`ui/logo` the marks of models and providers, a subset of `@lobehub/icons-static-svg`, `web/THIRD_PARTY.md`), `hooks`, `lib`, `settings`, `theme`, whose `surfaces.css` draws every surface, a mark `data-surface` (panel, block, card, tabs, widget), by
  the material of the theme's tokens, a blur only on a panel and the tabs); a block `collapsed` is read once opened;
  `custom` blocks are hosted with `@modelcontextprotocol/ext-apps` 2; `web/dist` is the embedded build, never committed:
  the image, CI and `release.yml` build it, `web/dist-missing` stands for it unbuilt. Every button presses through
  `screen/press.ts`: the action of its node, by its block's port, the one handler in `useScreen` acts
  (`screen/act.ts`, `outcome()`) and replies in `/press/<reply>`; a block never calls a command itself, and a button
  the client needs comes from the server in the block's data.
  The client's words are `internal/words/ru.json` by their English text; a button's label and icon come from the server
  (`manifest/verbs.go`); commands are called only by `lib/live.ts`, `useScreen`/`act.ts` and `pressStore` (`lint.Client`).
  `web/foreign` is a test page: a screen drawn by `ProtocolView` and the registry alone, none of deck's shell.
- `tests/harness` — the one harness of the tests: `New` with options and `Restart`, the owner's client
  (`Call`/`Must`/`Refused`, `In`, `As`), the one wait `Until` (and `WaitState`, `WaitAsk`, `WaitEvent`), `Manifest` on
  the current format, `Needs` for tests of real programs, the fakes of agents, CLIs and MCP servers (`fakes`).
- `tests/scenarios/<area>` — scenario tests through the real gateway with a fake provider, a package an area
  (`box`, `browser`, `chat`, `egress`, `modules`, `owner`, `providers`, `real`, `runs`, `server`, `speed`), a file `<area>_<topic>_test.go`;
  `tests/lint` keeps their conventions (`internal/lint/tests.go`).
- `.github` — `ci.yml` on every push and PR (checks, tests, race shards a package of scenarios each by `shard.sh` on Linux, modules, owner and providers in halves, runs in thirds, the golden browser flows by `golden.sh`, `tests/linux`),
  `macos.yml` (race on macos-26 by the same shards, nightly and by hand; it only tells), `image.yml` (the image on its
  changes and nightly), `release.yml` (a tag only of a commit of master that ci made green), `ci-again.yml` (a failed or cancelled run of
  ci or macos runs its failed jobs again, up to the third attempt);
  `renovate.json` keeps the pinned base images, CLIs, modules and actions current.

## Rules

- Comments: short facts only. No comment blocks longer than 2 lines, no references to requirements
  (FR-/R<n>/NFR-), no reasoning narration. A comment may cite the spec as `// spec: MOD-012, DMOD-004` and an ADR
  as `// ADR-014`. Generated code and `//go:` directives are exempt.
- No names of verticals (vacancies, forecasts, mailboxes, Brier, …) in code (Go, the web client, SQL, Python), in
  `schemas/` or `master/`, outside built-in tools and test fixtures. Verticals live in manifests.
- Tests are scenario tests through the registry/API on a real SQLite in a temp dir; no unit tests of internals. Two
  exceptions: contract tests of a provider adapter on recorded streams (`tests/scenarios/providers/contract_<provider>_test.go`),
  and table tests (input → answer rows, `table_test.go` beside the function) of the functions on the trust
  boundary, pure or of a folder the test makes, listed in `lint.Tabled` (`internal/lint/tables.go`); a function joins that list only by an edit of it.
- A doc comment on the trust boundary (`lint.Boundary`) that says only, never or every is a law: it belongs to a
  function of `lint.Tabled`, whose table proves it, or it says what it does without the quantifier (`lint.Laws`).
- Every write runs in `Store.Tx`; inside it use only the `ctx` and `q` it passes (`Store.Q` panics there).
  No network calls, git or waiting on processes inside a transaction: the store has one connection, so a
  waiting transaction freezes all of deck; `txguard` checks the doors (a test panics, deck logs), a provider's turn
  goes through `provider.Run`, network outside `egress` calls `txguard.Check` itself. Write the intent, commit, act, then record the outcome in a new one.
  Helpers that may run inside a transaction take `*db.Queries`. Nothing is hardcoded to workspace 1:
  scope comes from the project or the actor.
- A new restriction of the manifest is a warning on read and an error only on save: `manifest.Parse` runs on every
  read, so a plain new check turns off saved modules. A new format comes with a migration that rewrites every stored
  manifest to it; deck reads only the current one.
- A change modules see — a command, a field of an input or result, a right, a format, a program of deck's image — comes
  with a line in `master/changes.md` in the same commit (the master reads it after an update); a new format without
  its line fails `tests/lint`.
- deck's own screens show the owner what to do or decide; mechanics (code, payloads, diffs, command names, process
  numbers) go under `details`, a collapsed block or a dialog, `lint.Mechanics` (spec: SCR-034).
- New behaviour is a registry command (`deck.<name>` builtin or `<project>.<name>` from a manifest), not a
  new HTTP endpoint.
- An engine lives in `internal/<x>`, the commands deck declares for it (`Commands()`) in its domain in `internal/app/`
  (`theme` and `app/themes`, `ask` and `app/asks`, `modelproxy` and `app/models`). Beside them: `manifest_format_get`
  and the probes of `Config.Commands` in `internal/app`, the loose commands of modules (`app/modules.go`) and of
  external tools, the browser's `deck.*` among them (`internal/tools`).
- Web client (stage 1+): React + Vite + Mantine v9. Mantine v9 is new — check https://mantine.dev before
  writing components; do not use v7/v8 APIs. Known v8→v9 traps (https://mantine.dev/guides/8x-to-9x/):
  `Text`/`Anchor` take `c=` not `color=`; `TypographyStylesProvider` → `Typography`; `Collapse expanded=`;
  `Spoiler defaultExpanded`; `Grid gap=` not `gutter=`; no `positionDependencies`; `@mantine/form` uses
  `schemaResolver` (no `zodResolver`); default radius is `md`; `postcss-preset-mantine` is still required.
- The repository is in English: code, comments, tests, `master/`, `skills/`, `starters/`, docs, commits and releases.
  Russian only in `internal/words/ru.json`, a module's translations into `ru` and the files of `lint.Russian` and
  `lint.RussianTests` (`internal/lint/english.go`, a list that only shrinks).
- Less of our own code is better: if a model can do it with a script or an agent, do not add it to the core.
