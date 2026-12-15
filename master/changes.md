# What changed in deck for modules

Newest last. Remember in your memory the first line of the newest entry you read, whole; after an update of deck read
only the lines after it and bring the modules in line. Since 2026-11-10 each line ends with `Modules:` — what to look for in a manifest, its
scripts and prompts and what to put instead — or `Modules: nothing.`

- 2026-10-31, format 14: deck's commands are named `<entity>_<verb>` — `_get` one, `<plural>_list` many, `_delete`,
  `_revoke`; a plural only before `_list` (`record_upsert`, `setting_set`). There are no aliases: the migration
  rewrote `calls` of every stored manifest and `deck.<old>` in the documents of the master; `deck.command_describe`
  gives the input of any command.
- 2026-11-01: a secret is of its module: `$secret.x` reads only the secrets of the module that names it, the keys of
  connections are apart; `from_block` takes only fields of the input, never the fields deck reserves (allows,
  retry_key).
- 2026-11-01, format 15: every foreign program — script, MCP server, ACP agent, Claude Code, Codex — runs in a box
  of its module; `no_network` and `requires.local_browser` are gone. The network of a module is its rights:
  `domains.read` are the hosts its programs reach (`"*"` every public one, never the local network); without
  domains its agents reach only their provider and deck. A module that needs the web names its hosts in
  `domains.read`.
- 2026-11-01: the master reads the public web: its manifest has `domains.read: ["*"]`; no `act`, so a click or a
  form in the browser still waits for the owner.
- 2026-11-01: pushes are never private by a module any more; the owner's setting `push_text` (`full`, `hidden`)
  hides the text of every push, which then says only the module it is of.
- 2026-11-02: a result an agent hands in with `result_submit` is kept by its process at once, and the steps `after`
  its command start then, not when the session ends. A call for the same record after that starts a run of its own
  instead of joining. A process stopped, failed or left by its model after it handed in its result ends done with it;
  a second result of the same process is refused; `process_get` gives `submitted_at`.
- 2026-11-02: deck tells the master of incidents around a process — `result_running`, `result_not_done`,
  `after_not_started` — by the trigger `on: incident` of the master (`on_incident`, skill `incident-recovery`); deck
  mends none itself.
- 2026-11-02: on a server, in deck's image, every program of a module runs in its box as elsewhere: it reaches only
  the hosts of its `domains.read`, not the network of the container, and sees no folder of another module; Claude
  Code and Codex keep a home per project in deck's folder, with the one login.
- 2026-11-02: `models_list` gives the models that could do each kind of work once, in `choices` (`role`, `models`,
  `groups`); a row of `assignments` holds only `models`, `using` and `why`, no `choices` or `price`.
- 2026-11-02, format 16: a command of a module runs one at a time unless it says `"runs": "many"`: a call while a
  run goes on waits as a run of its own. The migration gave `"runs": "many"` to every command whose real runs went
  side by side before, so nothing slowed; every other command without `runs` is one at a time now. Check each such
  command of the modules (skill module-conventions): `many` only where runs write nothing in common, must answer at
  once while another runs, or call themselves.
- 2026-11-02: `commands_list` is brief: name, title, description, project, files, executor, tool, owner_only, form,
  form_params; the model of a command, its `choices`, price and schedule come from `command_describe` or by `fields`.
  A name in `fields` that no field of the result has is refused with the fields there are, of every tool with
  `fields`.
- 2026-11-02: `domains.read` is network, not only reading: deck's door sees the host, not the method, so a program
  may send to a host it may read. Acting on a site without the owner is only `domains.act` in the browser. A
  service on the owner's machine or network is named by IP:port, never by a name (Codex on a local model too).
- 2026-11-02: a read of deck says its topics in the header `Deck-Topics` of its answer; `menu_get` is a read and has
  no field `topics`. A button that names a `verb` comes with its `label` in the owner's language and, without a label
  of its own, its `icon`: data carries no word for the client to translate. Buttons deck gives in data: `use` of
  `themes_list` rows and of `theme_get` (a theme not in use), `remove` of `push_devices_list` rows, `save` of
  `layout_get`, `draw` of the projects of `menu_get`, `transcribe` of `chat_get`; `process_asks_list` gives the
  `result` of a run once done; `theme_use` answers with the theme's `accent`; `push_key_get` is a read.
- 2026-11-02: `secrets_list` gives `project`, `named` and `changed_at` of each secret, and also the secrets set that
  the manifest does not name (yet), `named: false`; without `project` it lists every module's. Values never.
- 2026-11-02: the thirds of a line a widget is laid in are said once, in the description of `widgets` in
  `deck.manifest_format_get`; the widgets skill names it instead of numbers. A read of deck answers in the language
  of the call (its `lang`, else the client's); nested reads need no `lang` of their own.
- 2026-11-03: the owner signs in by devices: a browser pairs by a one-time link (`deck.pair_link`) and its passkey,
  then calls with a cookie; `devices_list`, `device_rename`, `device_revoke`; there is no owner token. An automation
  token calls only in the header `Authorization` (never in an address; ten wrong ones from an address and it waits);
  the topic of `tokens_list` is `devices`. A page deck opens itself, such as `screen_capture`, reads with a cookie of
  the caller that only reads. `push_subscribe` is of the device the call comes from and takes no `device`.
- 2026-11-03: `push_devices_list` is gone: `devices_list` says `push` of each device and gives its `stop_push` button.
  `pair_link` answers with `qr`, a PNG of the first link (`contentMediaType: image/png`), and pairs a browser only at
  an https address of deck. `layout_get` and `layout_set` take no `device`: the tiles are of the device of the call. A
  page deck opens itself, such as `screen_capture`, reads with a lent token in the header, no cookie.
- 2026-11-04: a passkey and a device are apart: a passkey synced to many browsers signs each in as a device of its
  own, named by its browser. `devices_list` says `passkey` (the name of the passkey a browser signed in with) and
  `passkey_id`; `passkeys_list`, `passkey_rename`, `passkey_revoke` (signs out every device of the passkey). A revoked
  device signs in again by its passkey only as a new device.
- 2026-11-05: a connection may be served by a node, a machine of the owner joined to deck by `deck -join`: its models
  listen on that machine's loopback and deck calls them over the node's connection. `models_list` says `node` (its
  name) and `online` of each connection; while the node is off a call of its model goes to the next model of the
  fallbacks. A module calls such a model as any other, by its name or role: no manifest names a node.
- 2026-11-06: an agent may run on a node: `claude-code@Mac`, `<model of a CLI>@Mac` or `<model in an ACP agent>@Mac`
  is the same agent on the node's machine, on its sign-in, a provider of its own in `models_list` (`node` names the
  node) while the node is online and runs it. Assign it to agent commands as any other, with fallbacks; a manifest
  never names a node. Its turn works in the node's copy of the turn's folders (run, results, data), and the files it
  changed come back to deck at the end of the turn; a project folder of deck's machine stays out of its reach, so
  such a turn goes to the next agent. A node gone in the middle of a turn is waited for a few minutes, then the work
  goes to the next agent of the assignment. A node serves only the ports and agents its owner allows there.
- 2026-11-07: a project folder can be on a node (`folder_add` with `node`; `folders_list` gives `node` and `repo`): an
  agent command in such a folder runs on the agent of that node in the folder itself, a git repository may have a
  clone on each machine under one name; the scripts of a module whose folders are on a node run on that node and read
  them there, the others on deck, without a field of the manifest. Data, records and files stay on deck; what a script
  on a node changed in its run folder and the data of the module comes back at its end. The node allows a folder by
  its path (`--allow ~/lab/data`); a folder off its list is refused with what to add.
- 2026-11-07: a block may stand `"collapsed": true` — folded under its title, read once the owner opens it — for what
  is seldom needed below what the owner acts on. A line of a list takes `logo` (words naming a model, its maker or
  provider: the client draws its mark in place of the icon, else the first letter), a column the format `logo`.
  Buttons of deck's verbs wear an icon each.
- 2026-11-07 (written 2026-11-08; a summary of what modules see now, some of it older): deck runs in Docker on the owner's Mac as on a server — its programs
  are those of deck's image (Claude Code, Codex, Goose, uv, python3, node, git, chromium); a program a module names
  that is not in the image is a failure of its command in health, not something to install with brew. A text model of
  an API runs agent commands only in an ACP agent, Goose in deck's image: `model_set` with `agent: goose`
  (`check_minutes` gives a slow one more time for its self-check, `context` and `tpm` are the limits past which a
  request goes to the next model). `assignment_set` takes `model`, one model that goes first: the models in force there
  before stay after it as fallbacks; `models` still sets the whole list. `deck.model_replace` (the owner's only) puts a
  model in place of another in every work of a kind it does first. A row of a model in `health_list` gives `places`,
  the work it does. `command_try` in an enabled project runs only with `live`; else try the change in a draft copy.
- 2026-11-08: a module exports with its data (`project_export` with `data`: records, memory, the data folder) and an
  import brings it back; `project_reset` empties its data after a snapshot. A widget whose blocks are all empty gives
  way to the cover of its module. An empty block below another of its place stays out of sight — say why a screen is
  empty in its first block. A column of a table takes `icon` (an expression of the row's icon), a chart `details`
  (the text of a point, beside its values). `folder_add` with `replace` changes the path of a folder in place;
  `commands_list` gives `document`, the file of a command's script or prompt, by its fields. The theme token
  `widget-card` colors a card that shows its module's view without a cover; with a cover the view stands on a veil
  over it; `widget-row-gap` (the space between the lines of a widget) and the class `widget-row` (a line of a widget,
  `.widget-row` in the `css` of a theme) shape its lines.
- 2026-11-08: `version_get` of a deck built from source says `dev+<commit>` and `commit`; a release says its tag.
- 2026-11-08: a `file` field takes the name a call answered with as it is (`tts-….mp3` from `deck.model_call`, a
  tool, a screen shot), the same file as `results/<name>` of the calling process.
- 2026-11-08: deck's image carries `ffmpeg` and `unzip` beside `python3`, `node`, `uv`, `bash`, `git`, `curl`,
  `chromium` and Goose (the list is in the skill of modules); a script names them in `programs` all the same. A program
  missing from the image says so in health — the owner updates the image; elsewhere the `install` of the manifest stays,
  a plain `brew install <formula>` read as `apt-get install <formula>` on Linux. The scripts of a module whose folders
  are on a node are checked by the node when they run, not by deck's machine.
- 2026-11-08: `assignment_set` takes `assignments`, a JSON list of `{role, project, command, models or model}`, in
  place of its own fields: several assignments wait for one button of the owner, each checked as its own call. A call
  that waits for the owner answers `link`, and `asks_list` gives each ask its own `link` (Today with that ask first),
  not the screen of all. A process that waits for its model goes on, told what it did, on a model its assignment now
  puts before that one, once it takes turns; behind its own model it waits in its session. `health_list` gives a
  model `fallbacks` beside `places`: the work it stands in while another model does it, after it or while it is down.
- 2026-11-08: a model on a node (`codex@Mac`, a model of a CLI or of an ACP agent `@Mac`) is a model deck has while
  that node is paired and, while it is connected, runs that agent: health no longer says "deck has no such model" of
  it, and an assignment of an agent the node does not run is refused with what to allow on it; work whose first
  model is on a node away says `its node Mac is offline`. The row of a node names its connections
  in quotes, `it serves the connection "media"`, `the connection "local" does not answer on its machine`; the step of
  a self-check after resume is `turn after resume`. `project_readiness_get` with `lang` gives the rights in that
  language. A question to the owner without text is refused to the agent; a process parked on a frozen call shows
  the call as what it waits for.
- 2026-11-08: a picker of models offers only those of its work and says each in short. `models_list` gives each model
  `roles` (the kinds of work it can take: `agent` and `widget` for a model that runs agent turns, else its kind),
  `note` (price, speed of its last self-check, tokens a request holds) and `logo` (words naming its provider, then
  the model). The work of a command gives `choice_notes` and `choice_logos` beside `choices`. A button with `options`
  takes `notes` and `logos` (lists in the order of options) and a choice of a form `note`, `logo` and `icon` (each an
  expression over its item): the client shows the mark, the label and the note of each option, such as
  `"choices": {"model": {"source": {"from": "deck.models_list", "rows": "models", "where": "'tts' in roles"}, "value":
  "name", "note": "note ?? nil", "logo": "logo"}}`. A column of a table takes `logo` (an expression of words naming
  a model or its provider, such as `connection + ' ' + model`): the cell wears that mark before its value; the work of
  a command gives `logo` of its model, provider first.
- 2026-11-08: a topic of `chat_topics_list` gives `tokens` (what its replies and the work they started spent),
  `replied_on` (the model of its last reply) and `logo` (the words of that model's mark); with `module` it gives only
  the topics about that module (`-` for those about none), and `modules` names the modules of all topics (`project`, `-` for none) with `last`, the newest topic of each.
- 2026-11-08: a memory fact may be `type: lesson` — a conclusion of deck's agents, not the owner's words — with
  `source` (required: `process:<id>`, `topic:<id>` or `incident:<process id>.<kind>`, comma-separated), `command` (a
  command of that project) and `expires`; an agent writes lessons in its own project's memory, the master in any.
  Index lines of lessons go under `## Lessons` of `memory/MEMORY.md`: only the first 40 reach a prompt, a save past
  them warns; `document_get` of a memory document that would no longer save answers `warning` with why (memory skill).
- 2026-11-08: the first prompt of a run of an agent command carries, beside the memory index, the lessons of that
  command (`type: lesson`, `command: <it>`, not expired) of the memory of its project, the newest twelve within 4000
  bytes, as data; a run that may save documents is asked to write or update a lesson when it taught something.
  `on_error` and `on_incident` write lessons of the command that failed in its project's memory.
- 2026-11-08: `deck.memory_search` finds words (any of them, in any form: a part of a word
  without its Russian ending, the Russian yo as ye; a word under three letters, such as Go or v2, as a word of its own) in memory,
  the summaries of the master's topics, skills and finished processes (command, error, the start of the result), as
  far as the caller reads them; `kinds`, `project`, `limit`; each hit gives `kind`, `name`, `document` and `revision`
  or `process`, `snippet` and `rank` (lower is better).
- 2026-11-08: `deck.episodes_list` (the owner and the master) gives what happened from `since` until `until` (all so far
  without one), oldest first: `processes` that finished (not trials nor done with nothing: `state`, `error_type`,
  `error` cut, `provider`, `models`, `duration_ms`, `topic`), `incidents` (`process`, `kind`, `at`), the owner's
  `messages` in chat topics and the `summaries` of topics that changed, `limit` a part (200, up to 1000); `more` names
  the parts cut: call again with `since` the last `finished_at` or `at` of that part for the rest (rows of that very
  time may repeat); `project` narrows the processes and incidents. A process stays listed for good, its full log a week.
- 2026-11-08: the master's weekly `memory` is gone; its nightly `sleep` (`30 3 * * *`) keeps memory by the episodes
  since the last one: writes, confirms and retires lessons with their source, proposes changes of the owner's facts
  and of skills (the owner's yes saves them), tidies indexes;
  the migration gives sleep the pause and the models of `memory`. A command's `provider` may be `"free"`: with no
  assignment, the agent models marked free and then the rest are its chain, as an assignment is.
- 2026-11-08: `deck.document_propose` (master, owner) proposes the whole new `text` of a skill file (`name` as
  `document_get` names it) or of a memory fact that is not a lesson (`memory/<fact>.md`; without `project` the owner's),
  or with `delete: true` deleting such a fact; `reason` names the lessons it comes from or quotes the episode with its
  source; `if_revision` is the revision it was written from. The owner sees the reason and the whole diff and makes
  the change with one button; without a yes nothing changes. Refused at once: a document that is not there, a lesson
  (save it with `document_save`), the index, a text that fails the checks of its kind, a document changed since
  `if_revision`, a diff past 2000 bytes (propose a smaller change). A text in force already is done without asking; a
  yes to a document changed since does not apply; a button's `allows` does not stand for it, as for calls that spend
  money.
- 2026-11-08: a lesson may say `confirmed` (how many times its situation came again, a whole number from 1) and
  `last_confirmed` (a date); when the same thing happens again raise them instead of writing a new lesson, and merge
  lessons that contradict each other (memory skill). A turn gets at most ten lessons of its command, the most
  confirmed first, then those confirmed or written last.
- 2026-11-08: the memory a turn loads — the owner's index, the index of its project and the lessons of its command —
  stays within 12 KB in that order, each part present with at least 3 KB; a part cut says after its data that the rest
  is found with `memory_search` or `document_get`.
- 2026-11-08: a memory document counts its reads: a lesson that reached a turn, a fact an agent or the master read
  with `document_get` or found with `memory_search` (not the index, not the owner's reads); `documents_list` and the
  hits of `memory_search` give `reads` and `last_read_at` — a signal of what to raise or drop in the index.
- 2026-11-09: a run no one started by hand — of a schedule or an event, or one such a run started; a reply to the
  owner's message is not — saves and deletes in memory only lessons, the index `memory/MEMORY.md` and facts whose
  `expires` passed; a save or delete of another fact is refused ("propose it with document_propose; the owner
  decides"). `document_propose` stays the master's and the owner's.
- 2026-11-09: `deck.memory_map` (owner and master; it was `memory_overview`) gives the parts of deck's memory:
  `projects` (facts, lessons, index lines of 150, last change, the index document), `lessons` (document, project,
  command, source, confirmed, reads), `nodes` (the owner's memory, modules, summaries of topics, skills, sleep,
  review, on_error, on_incident with models, schedule and last run, the agents' own memory: off, repeated failures), `repeats` (the
  commands that failed the same way more than once in `days`, 30 by default, trials and runs handed on aside) and
  `picture`, a drawing of what feeds what in the master's data folder, in the language of the workspace. Settings has
  a tab Memory of it. A path of a data folder in `item.file` of a media block may end with `?v=<version>`: the file
  is the same, its address changes with the version, so the client reads it again.
- 2026-11-09: a call of a project's command that is not an agent (script, tool, model) from an agent's or the
  master's turn waits up to 15 seconds and gives `{process, state, result}` (or `error`, `error_type`) when it ended,
  `{process, state, ask, question}` when it waits for the owner, else `{process, state}` as before; agent commands
  give `{process}` at once. `process_get` without `wait` of an open process from a turn gives `hint`, how to wait; the
  same look again without `wait` waits up to a minute itself. The third same read in a row with the same answer gets
  one warning after its answer; the turn stops as a loop only if the reads go on.
- 2026-11-09: a turn that calls an agent command while a process of it goes in the same topic (input `topic`) gets
  that process back (`running`, `note`) instead of a second one: the same input as it is, another input given to it
  as a message it takes into its run; a command that runs one at a time gives the one going for the same input. A
  retry key of its own (retry_key) starts another beside it. The owner's and triggers' calls, and a script's, are as
  before.
- 2026-11-09: `document_save` with a whole `text` and `manifest_save` with a whole `manifest`, from a turn, without
  `if_revision`, are refused as a conflict when others saved the document after the revision the turn read: the
  refusal names each revision after it, who saved it and why; read it again and change it on top (old and new parts,
  or the whole text with `if_revision`).
- 2026-11-09: an agent turn that ends without a result (none handed in, none by its schema) while processes it
  started still work (running or waiting for a slot or its turn) fails as `agent.left` (whose: model) instead of
  done; the master's reply, on_error and on_incident are as before. A work of
  a topic handed on to the next model tells the topic `restarted as #N on <model>`.
- 2026-11-09: an agent command that changes records, documents or files declares `changes` in its result schema,
  an array of strings, one short line each: what changed, where and why; a review of a module checks it, and the
  master compares it with the task it gave. deck does not check it.
- 2026-11-09: any module may have one trigger `{"on": "ask", "command": X}`: X starts once when a confirmation a
  process of this module asked the owner for closes, with the input `ask` (id), `answer` (`yes`, `no` or `expired`)
  and `process` (the one that asked), so its input declares those fields; a module never hears the asks of others.
  A module that polled for the owner's answers on a schedule takes this trigger instead. X is not external; an ask
  deck closed itself (what it acts on changed) is `expired`, one closed while the module was paused is not heard.
- 2026-11-09: `deck.model_delete` may stand in `allowed_external`: then a module removes without the owner a model its
  own call of `deck.model_set` added, free and named in no assignment, and the owner sees it among the changes made
  without them with an undo that brings the model back; any other removal by a module waits for the owner. deck no
  longer checks by itself a model in an agent that no assignment names; `deck.provider_check` still does.
- 2026-11-09: an agent of a module calls `deck.data_read` too, on its own project only; `deck.data_read` of a PNG,
  JPEG, GIF or WebP gives the picture to an agent as an image beside its answer (with `fields` too), whose `image`
  is `{type, url, width, height}`; a picture over 3.75 MB or 8000 pixels a side is refused with its size and the
  limit, a PDF is refused (a script gets its text or its pages as pictures into the data folder first).
- 2026-11-09: `deck.file_delete` takes `project` and `path` instead of `file` for a file of the data folder of a
  project (not a folder, not through a link); the master and a process of the project delete the files of its records
  and of its data folder, not only those of their own run, and the owner sees each among the changes made without
  them with an undo for a day (`file_restore` with `owner_kind` `data` and `path`, never over a file there again), a
  file of the data folder in a draft too. The master names `project`; another project is refused.
- 2026-11-09: `deck.models_list` marks a model `spare: true` for a module that may remove it without the owner by
  `deck.model_delete`: its own call added it, it is free and no assignment of any project names it.
- 2026-11-09: the starter module free-models lists `deck.model_delete` in `allowed_external`: its new command `prune`
  (daily) removes a model `spare` for it once it has been broken for 7 days (deck's health is error, or its last
  failed test failed the model itself) and passed no test since; the owner sees it among the changes made without
  them with an undo.
- 2026-11-09: each reply turn of the master gets after the messages, as data, the projects (name, state, the first
  line of the description), the work of its topic still going with the asks it waits on, and the revision of the
  topic summary with the messages after it: `projects_list`, `processes_list` and `document_get` of the summary only
  for more. The skills of an agent's session keep their path from turn to turn while they do not change.
- 2026-11-09: a number field of a command input (`integer` or `number`) with both `minimum` and `maximum` is a slider in
  every form of deck, its exact value typed beside its label; `multipleOf` is its step, numbers of `examples` are
  marks under the track that pull the thumb near them. Give a bounded number, such as a price, a term or a count,
  both bounds and a few examples.
- 2026-11-09: a reply of the master in a chat topic shows one block under its text with `deck.chat_block_show`:
  options to pick, a form (a bounded number slides), a table, a chart or a card, its data in place, by the schema
  `shown` of deck's catalog; a wrong block is refused with why. The owner's answer to options or a form comes as the
  owner's next message of the topic, and the block keeps it.
- 2026-11-09: `logo` of a model in `deck.models_list` (and `choice_logos`, the `logo` of work) names the model itself
  first — its id at the provider, else its name — then its connection and agent, so its mark is the maker's, not the
  provider's, and the provider's only for a maker deck has no mark of; the provider stands in `provider` (and starts
  `choice_groups`), whose words give its mark. A form's `choices` take `group`, the heading a value
  stands under, such as `"group": "provider"` of models: the picker groups the values by it.
- 2026-11-09: the built-in Tailscale (`-tailscale`, `DECK_TAILSCALE`) still runs but goes away in a coming release; a
  deck started with it has the health row `tailscale:builtin` (warning) saying how to move to Tailscale on the host
  (`tailscale serve`, `-public`/`DECK_DOMAIN`, pair the phone again). Off it, the rows `tailscale` and
  `tailscale:builtin` go at the start.
- 2026-11-10: a question to the owner is one ask of deck: options or a form a reply shows with `deck.chat_block_show`
  waits for the owner in the topic and in "waiting for you" (`deck.asks_list`, a question whose `payload.questions[0]`
  has `options` or `form`), answered in either with `deck.ask_answer` (a form's answer is its fields as a JSON
  object); the answer comes as the owner's next message of the topic. The chat's own answer command is gone. The
  owner's own message in the topic closes its open options and forms. A reply asks by these blocks, not by its
  question tool.
  Modules: nothing; the master's own replies ask by these blocks.
- 2026-11-10: `version_get` of a build from source that does not know its commit gives `unknown`, why and how to
  build one that knows it, beside `version` `dev`; the image `deck:local` of `install.sh` knows its commit in a git
  worktree too.
  Modules: nothing.
- 2026-11-10: `manifest_check`, `manifest_save` and an import warn of an agent command that may change records,
  documents or files (it works in a folder, or its `calls` are all commands or name `record_upsert`, `record_update`,
  `record_delete`, `document_save`, `document_delete`, `file_upload` or `file_delete`) whose result schema has no
  `changes`; the save and the import still take it.
  Modules: an agent command that may change records, documents or files gets `changes` in its `result` schema;
  `manifest_check` names each one without.
- 2026-11-10: a model has `tools`, the most tools one request of it takes (`model_set` with `tools`, `models_list`);
  deck learns it from an answer of its API that says so, as Groq does past 128. A request with more tools goes to the
  next model, and agent work whose turns have more is not offered the model: the work of `models_list` gives
  `left_out`, why such models are not among its `choices`.
  Modules: nothing.
- 2026-11-10: `health_list` names the kinds of its rows by what deck writes: `kind` takes `node` and `https`, and no
  longer `browser`; `status` no longer lists `missing`, which no health row has.
  Modules: a screen or script that filters `health_list` by `kind` `browser` or `status` `missing`: drop that filter.
- 2026-11-11: One wait is one question. A question of a process that names one of its own requests still waiting for
  the owner (`ask 315`, the same in Russian, its link) is refused: deck brings the request's outcome itself, end the turn or
  go on. A question asked again with the same text while it is open waits on the open one. A held call that sets every
  place of an earlier held call of the same process and command (`assignment_set`) replaces it: the earlier closes
  answered `replaced:<id>` (its caller hears so, `on: ask` hears `expired`), and the owner sees `Replaces request
  <id>` on the later.
  Modules: a prompt that tells an agent to ask the owner about its own request still waiting, or to ask the same
  question again: drop it; deck brings the outcome.
- 2026-11-11: A reply of the master reads the topic it answers as the owner sees it: `chat_get` and `chat_turn_get`
  with `topic` set to that topic, or without one, give its messages, the work over them and what waits, and
  `screen_capture` of `#/deck/chat` draws it. Any other topic is refused; the list of topics stays the owner's.
  Modules: nothing.
- 2026-11-11: when deck ships a new text of a document you edited (a prompt, a skill), a line you added beside a line
  deck changed stays; only the same lines changed by both are a conflict with a note.
  Modules: nothing.
- 2026-11-11: A turn of any agent that repeats the same call of any tool with the same answer, its input differing at
  most in numbers the answer echoes, is warned at the third call (an agent that takes live input hears it, the journal
  shows it) and stopped as a loop at the sixth (`agent.loop`, in health and the feed). The key of a box's door and a
  script's token are masked (`[secret]`) in everything its programs print.
  Modules: nothing; the line of 2026-11-11 on one guard of loops below is what holds.
- 2026-11-11: files the owner attaches to a chat message or to a message of a process are in the box of the turn at the
  path deck names with the message, in an input folder the turn reads and does not write; the paths named in earlier
  turns of the same session and in the process a turn continues stay readable. A turn on a node gets them as a turn
  starts there: files given while it runs, or with an answer to its question, come with its next turn.
  Modules: nothing.
- 2026-11-11: one language rule. A chat topic has a language (`lang`): the master's reply marks the one the owner's
  latest message is written in with `deck.chat_topic_lang_set` when it differs from the one deck gives, and the last
  message decides. What comes of a topic — the reply, works and commands started from it, their requests and
  questions, deck's words of its work in the chat, the feed and pushes of those processes — is in its language; without
  a topic, in the language of the settings. Every agent's prompt says the language deck gives; prompts and skills keep
  no languages of their own.
  Modules: a prompt or skill that names a language to write in ("answer in Russian"): drop it, deck gives the
  language; a text a script writes is English with its translation in `i18n`.
- 2026-11-11: a request is plain for the owner. A call that may wait for the owner's yes takes `why` (a field every
  command that is not internal now has; any other command takes it and drops it; `reason` of deck's own commands, such
  as document_propose and a manifest_save that widens rights, stands for it): one short sentence in the language deck
  gives; an agent's call without it is refused at once and nothing is asked. The same call asked again with other
  words of why is the request already open. On top of a request deck writes what changes,
  a line a place in the owner's words (`change` of asks_list); JSON, diffs and command names go under the details.
  A call that changes nothing — the same models, a text already in force — makes no request and answers
  `unchanged`. deck's message of a work that waits for a request says its why.
  Modules: a prompt of an agent command whose calls may wait for the owner's yes tells the agent to pass `why`, one
  short sentence; without it the call is refused.
- 2026-11-11: a process paused on a model's usage limit (`rate_limited`) and the model's health wait until the reset
  the model API told: Retry-After, X-RateLimit-Reset (OpenRouter puts it in the metadata of its error, in unix
  milliseconds), a reset as a duration (Groq), Gemini's retryDelay; without one, a limit a minute waits a minute, not an
  hour; a limit a day waits until 00:00 UTC. Work whose assignment has another model still goes on there at once.
  Modules: nothing.
- 2026-11-11: the tools of `records_list`, `record_get`, `record_upsert`, `record_update`, `document_get`,
  `document_save` and `process_get` tell an agent the shape of their answer and an example input where the schema
  leaves it open; the tool of a module's command adds its `result` schema without titles and descriptions (past 500
  bytes only its fields and their types) and an input of the `examples` of its parameters when they fill every
  required one. `manifest_check`, `manifest_save` and an import warn of an agent command whose `calls` name a command of
  the module (`<project>.<name>`) an agent may call without a `result` schema; the save and the import still take it. A prompt of an
  agent command says what each of its calls answers and gives one to three inputs (module-conventions).
  Modules: a command of the module an agent calls gets a `result` schema (`manifest_check` names each one without),
  and the prompt of an agent command says what each call answers with one to three inputs.
- 2026-11-11: the master has no `domains`: in its box its shell reaches only its model and deck (on a Mac without
  Docker Claude Code and Codex still run outside the box); it searches with `web_search` and reads pages with
  `web_fetch`. Both write a line of the gateway journal (`params` of the owner's `calls_list`): `web_fetch` the
  address asked and, after a redirect, the one read (`read`); `web_search` the query, the service and the address of
  each result. A widening of `domains.read` reads "reaches and may send data to: <host>": the door
  sees the host, not the method.
  Modules: nothing.
- 2026-11-11: a process waits in one state, `waiting`, instead of seven (for an answer, a login, a usage limit, a
  provider, a slot, a folder, the run before): `process_get` and
  `processes_list` give its `wait` — `reason` (`answer`, `sign_in`, `limit`, `provider`, `slot`, `folder`, `run`),
  `on` (the ask, provider, folder or run), `until` (its term) and `silence` (what comes at the term: `retry`, `go_on` or
  `fail:<type>`); `paused_until` is gone, its time is `wait.until`. A question an agent asks waits as long as a
  confirmation (`confirm_hours`, a day): then the agent is told the owner did not answer and finishes with what it has.
  A lost login waits a week, a red provider a day, and then the process fails (`model.login`, `model.unavailable`); a
  turn without deck's tools waits for its provider an hour (`deck.tools`) instead of three tries.
  Modules: a screen, script or prompt that reads `paused_until` or a waiting state other than `waiting`: read `state`
  `waiting` and its `wait` (`reason`, `on`, `until`).
- 2026-11-11: one guard of loops: the same call of a tool with the same answer six times in a row stops the turn as
  `agent.loop`, as before, but nothing warns at the third any more — neither the agent nor the answer of a read;
  `process_get` without `wait` answers at once each time instead of waiting a minute on its own after the first look,
  and its `hint` no longer counts the seconds, so six such looks in a row stop the turn as a loop; a script failing
  three times in a row no longer writes a warning of its own (the failed list counts it, the master hears it as
  before).
  Modules: a prompt that waits for a process by calling `process_get` again and again: call it once with `wait`.
- 2026-11-11: `"*"` and any name in `domains` reach only public addresses by the IANA special-purpose registries:
  `0.0.0.0/8` (OrbStack's `host.docker.internal` is 0.250.250.254), `198.18.0.0/15` (OrbStack's machines),
  `192.0.0.0/24`, the documentation ranges, `240.0.0.0/4`, Teredo, IPv6 outside `2000::/3` and the same in NAT64,
  6to4 and mapped forms are refused; a service there is reached only by naming its IP, network or IP:port.
  Modules: a `network` right that names a host of a private or special address by its name: name its IP, network or
  IP:port.
- 2026-11-11: a box on Linux needs bubblewrap 0.8 or later: a program in it makes no user namespace of its own
  (`unshare -U` is refused), so it mounts nothing; an older bubblewrap is a red row `sandbox` in health. Chrome
  there runs without its own sandbox (the box is it): a script that starts Chrome itself passes `--no-sandbox`. A
  host with AppArmor loads `deck-box.apparmor` of this version again (README, "Install").
  Modules: a script that starts Chrome itself passes `--no-sandbox`.
- 2026-11-11: a process that waits for a folder names who holds it: `process_get` and `processes_list` give `held_by`
  (the process that holds the folder), `held_ask` (what that one waits for the owner to answer) and `held_until` (the
  term of its wait); its word says what the holder waits for, and Today and the process screen have an Answer button
  to that question. A caller that may not read the holder's module learns only that another module holds the folder.
  Modules: nothing.
- 2026-11-11: deck keeps its base in `state/backups/update-<time>.tar.gz` before a start migrates it; `snapshots_list`
  lists it beside the others. An older deck refuses to start on a base a newer one migrated. The installer takes the
  files beside `compose.yaml` of the release its image is.
  Modules: nothing.
- 2026-11-11: a button an agent or a script puts in the feed with `owner_notify` whose command is not `internal` asks
  the owner first: `feed_list` gives it `confirm: true` and the title of the command as its label, whatever the
  caller set, and the confirmation shows its params (until a later version makes such a press the call of its
  writer). A confirmation of a tool call in `asks_list` gives `change` as the call's fields a line each, where it
  reaches (`to`, `cc`, `url`, …) first, each value cut on its own.
  Modules: nothing; a button of `owner_notify` whose command is not `internal` asks the owner first.
- 2026-11-11: a model's answer deck cannot read (not JSON by the schema, no picture) fails as the model's,
  `model.unavailable` (HTTP 502), no longer as deck's own `deck.internal` (500), and the next model assigned takes the
  call; `cost_usd` of a file is what all the models of the call cost. A video request a service took without a job id,
  or a job that failed, is `model.unavailable` and goes to no other model; one past its ceiling is `timeout`.
  `web_search` failing at its search service, or answering what is not JSON, is `model.unavailable` (502, was 500); a
  page `web_fetch` reads that answers an error status is `network` (502). A failed `tts` keeps the type of its
  failure (a refusal of the service as before, a bad answer `model.unavailable`) with the hint about a voice in its
  details; it is no longer always `input.invalid` (422).
  Modules: a script or prompt that tells failures apart by `deck.internal` (500) of a model's answer or of
  `web_search`, or by `input.invalid` of `tts`: read `model.unavailable` (502) and `network`.
- 2026-11-11: limits of a program's output: a blank line of stderr is no line of the process log, and past 8 MB of
  the log its stderr is dropped with one line that says so (what the agent says and does stays); a picture of the data
  folder past 25 million pixels gets no light copy, a media block shows it itself; the container of deck's compose runs
  at most 4096 processes.
  Modules: nothing.
- 2026-11-11: `file_delete` and `file_restore` move a file of a data folder only inside that folder: a path that
  goes through a link, or a folder swapped for a link meanwhile, is refused (`conflict`, read the folder again);
  nothing of deck's own folder goes into the trash of a project or comes out of it. On macOS a program in a box
  writes inside the folders it may write, but no longer removes, renames or replaces those folders themselves.
  Modules: nothing.
- 2026-11-11: deck reads a file of a folder a box writes only as a regular file inside that folder and up to a limit:
  `.claude/settings*.json` of a repo (1 MB), a screenshot of the browser (32 MB); a link out of the folder, a pipe or a
  device is not read (a snapshot skips it and names it); `project_import` skips such a file as not a regular one.
  Modules: a module folder with links or devices in it: `project_import` skips them; keep regular files only.
- 2026-11-11: in a retelling of a chat topic (a turn after another provider, the messages after a summary) only the
  owner's text stands as written; what deck told of a work and what the master said is one quoted line each, so a
  line of a work's result never reads as a message of the owner.
  Modules: nothing.
- 2026-11-11: a custom block makes no frame by a node either: inserting or adopting any node with an
  `iframe`/`frame`/`object`/`embed` in it is refused, wherever the node was made (an XML document too), and the guard
  calls only the builtins it took before the block ran. The card of a module before enabling says that its custom
  blocks see the data their screens give them and may carry it out of deck. Files shared to deck go only into the
  forms of the share screen, and a page of another site shares nothing.
  Modules: a custom block that inserts an `iframe`, `frame`, `object` or `embed`: draw it without one.
- 2026-11-11: what a process read of a document is kept in deck's base, so a whole text it saves after deck restarted
  is refused over the owner's edit as before the restart; a button drawn before a restart still allows its calls,
  for a week after deck drew it (then: press it again).
  Modules: nothing.
- 2026-11-12: a field of a card puts the phrases its expression writes through the module's `i18n`, as a column of a
  table does. The starter free-models is written in English with its Russian in `i18n`: its scripts write their
  notes in English, its agents in the language deck gives.
  Modules: a phrase the expression of a card field writes gets its translation in `i18n`; a script that writes its
  notes in a language other than English writes them in English, translated in `i18n`.
- 2026-11-12: a run that ended more than 180 days ago keeps only the start of its input and result: `process_get`
  gives each as `{"cut": "<its first 500 characters>"}` once it was longer than 1000; revisions of documents stay
  whole. An incident the master does not take (paused, no `on_incident`, a start that fails) is a note of deck in the
  owner's feed.
  Modules: a script or screen that reads the input or result of a run that ended over 180 days ago takes `{"cut": …}`
  too.
- 2026-11-12, format 17: a module declares in `rights` what it may ask the owner for, each with `why` — the seven
  rights of deck's catalog: `network` (hosts, `"who": "agent"` for the shells of its agents), `login` (`claude-code`,
  `codex`), `data` (another module, `module.collection`, `module/document`, `module:models`, `*:runs`, its own tool
  that reads with a key), `files` (`gpu`, a folder of the project), `money` (a connection, a model, an `@role`),
  `send` (its command or tool, `server.tool`, a command of deck, a site the browser acts on), `modules`. Gone:
  `domains`, `allowed_external`, `reads`, `models`, `gpu`, `class` of commands and HTTP tools, `classes` of MCP
  servers; new: `undo` of a command or tool, `right` of an HTTP tool and of the tools of an MCP server. deck reads the
  right of a tool: GET or HEAD without a key is `network` on its host, with a key `data` on the tool, another method
  `send`. A declaration grants nothing and a save no longer waits for the owner: their answers live apart (always or
  no), enabling grants every declared right but `send`, which asks the first time, and a right declared later the
  owner grants in the module's settings or when it is used; an answer of always holds to the tool or command as it
  was. An agent on a subscription login, or of a module that reads the data of others, has no network in its shell:
  a script installs and clones. A trial of a draft reaches no host, the package registries neither, until the owner
  grants it. What a draft may do is read with `deck.rights_list`, the old read of it gone; the owner answers with `deck.right_set`;
  `manifest_check` and `manifest_save` list `ungranted` instead of `widens`. Stored manifests moved to format 17 and
  keep as always what the owner had granted; an imported module of an older format is raised to it.
  Modules: a prompt or skill that names `domains`, `allowed_external`, `reads`, `models`, `gpu`, `class` or `classes`:
  name the right of `rights` instead; stored manifests moved already, and `manifest_check` refuses the old fields.
- 2026-11-13: one question at first use. Every call deck decides goes by one table, whose row `deck.call_explain`
  names for a call by whom (`in_deck`, `owner`, `cleared`, `refused`, `draft`, `draft_tool`, `undeclared`, `denied`,
  `always`, `for_work`, `pressed`, `in_force`, `ask`). The owner answers a request once, for the work of its process,
  always or no: `ask_answer` takes `allow`, `allow_work`, `allow_always`, `deny` (a no to a right the module declared
  is kept, so it does not ask again; `deny:<reason>` refuses that call alone). A call made without the owner that acts
  in their name, or that deck can take back, is a line among the changes, with the `undo` its command or tool names.
  A tool of an agent's provider the owner confirms is the same request (`kind: call`); a login of a provider is a
  `sign_in`; the kinds `confirm` and `login` are gone. Enabling a module gives in advance `network` of its programs,
  `data` and `files`; `login`, `money`, `send`, `modules` and the network of its agents are asked when first used: a
  turn waits for the answer before it starts (`waiting`, reason `right`), a script's call through `$DECK_MODELS` is
  refused and the owner is asked once. `command_describe` says `needs_right` instead of `class`, the owner's `calls_list` gives
  `need` (the right a call needed) instead of `class`, a button of a custom block says `stays` for a command that
  needs no right. A button a module's agent writes on a note whose command needs a right calls `deck.feed_press`:
  the call of the module, which asks the owner with what it sends. In deck's box Claude Code runs without its auto
  mode, its tools bounded by the box, and Codex asks no approvals; outside a box both run as before.
  Modules: a screen, script or prompt that reads `class` of `command_describe`, or the kinds `confirm` and `login` of
  an ask: read `needs_right`, `call` and `sign_in`.
- 2026-11-13: deck marks what a turn read. An agent's or the master's turn that read text from outside deck — a page
  (`deck.web_fetch`, `deck.web_search`), an answer of an HTTP tool, an MCP server or the browser, data of a module
  that holds such text, a work's result that did, files given with a message, what an automation token wrote — and
  holds something of value (a subscription login, or its module's data) goes out only by the owner's once: `send`,
  `money`, `modules` and `network` on a host it does not name ask each call, whatever the owner answered always (no
  "always" or "for this work" is offered); a host the module names stays as answered. Such a turn also changes the
  prompt, script, skill, custom block or manifest of an enabled module, or a skill of the workspace, only by the owner's
  yes to the diff; a draft it writes freely. A write of such a turn or of a token marks the data of the module it
  writes. The mark lives as long as the session (a new topic, a new run is clean) and a restart keeps it. A child of a
  marked turn starts marked. `deck.web_fetch` needs the right `network` on its host, the master's by its `*` like any
  module's (the owner side's any host is gone). `command_describe` says `brings` (`deck`, `data`, `outside`),
  `process_get` gives `read` and `valued`, `projects_list` gives `untrusted`, `tokens_list` gives `trusted`; the owner
  clears a module with `deck.project_trust` and vouches for a token with `deck.token_trust`. A reader — an agent
  command whose `calls` are only `deck.web_search` and `deck.web_fetch`, in no folder — holds nothing of its module
  (its data folder is its results), so it reads page after page by its right; a call of it is `network` on the hosts
  its module's programs hold. The master's reader is `master.research`; the setting `master_web` (`ask`, `always`)
  lets the master read pages marked by its right of always.
  Modules: a command whose turn reads pages and then sends, spends or edits the module asks the owner each time: split
  the reading off into a reader (`calls` only `deck.web_search` and `deck.web_fetch`, no folder).
- 2026-11-13: an answer that trusts for long takes the owner's passkey touched within five minutes: always to `login`,
  `money`, `send`, `modules`, the network of agents, `network` on `*` and `data` of other modules (not a module's own
  services, `:models`, `:runs`); enabling a draft (`project_enable`), `token_create`, `pair_link`, `project_trust`,
  `token_trust` with `trusted: true` and the setting `master_web` = `always`. Without one the call is refused with
  status 428 and the owner's client asks for a touch; the master, agents and tokens never have one. Once, for this
  work, no and a revoke take none. Enabling or creating a module gives in advance only what takes no passkey:
  `network` of programs on named hosts, `files`, `data` of its own services and `:models`/`:runs`; `network` on `*`
  and the data of other modules the owner grants in Access → Rights. `rights_list` says `key` (the owner's always to
  the row takes a passkey) instead of `at_use`.
  Modules: nothing.
- 2026-11-13: an automation token reaches modules by rights of the catalog: `token_create` takes `commands` (deck's
  alone, `deck.*` every one), `data` (modules whose data deck's reads give it) and `modules` (a module whole: its
  commands and deck's commands acting in it; `module.command`: that command alone); `*` is every module but the
  master, and lets the token write documents of the workspace (skills); others only read them. A token reads nothing without a module named (`project is required`) and changes only modules named whole;
  `tokens_list` gives `data` and `modules`. Tokens of before keep what they named: the commands of a module move to
  `modules`, and one that called deck's commands reaches the modules it named whole, or every module when it named none.
  Modules: nothing; a token of before keeps what it named.
- 2026-11-13: a right `money` takes `run_usd`, the most one run (a process) spends by the owner's always, in US
  dollars by deck's prices: past it an agent's call waits for the owner's yes to that very call (no always or for
  this work is offered) and a script's call is refused (403); a new run starts from nothing; without `run_usd` always
  has no cap. `run_usd` on another right is refused on save. `call_explain` names the row `over`.
  Modules: a `money` right may take `run_usd`, the cap of one run; without it the owner's always has no cap.
- 2026-11-13: the format of manifests stays 17 and is frozen again: a new field of a module comes only with one taken
  out. The skill module-builder is shorter (about 6,400 words, at most 8,000): the rules of each field and block are
  in the `description` of `manifest_format_get`, which the skill no longer repeats; read it first. An edit of the
  skill that adds words takes as many out.
  Modules: nothing; the rules of each field are in the `description` of `manifest_format_get`.
- 2026-11-13: the mark of a turn is of its process, not only of a call it makes now: a button of a note a marked turn
  wrote (`feed_press`) waits for the owner's yes to that very call when it reaches outside, whatever the module holds
  always; the turn's own calls of models through deck are no way out.
  Modules: nothing.
- 2026-11-13: a marked turn (it read text from outside deck and holds something of value) calls a script or tool
  command of a module that holds a way out always (`network` of programs, `send`, `money`, `modules`), or an agent
  command of one holding the network of its agents' shells, only by the owner's yes to that very call: the program
  would carry the turn's words out. A clean turn calls them as before; a press naming the call stays a yes.
  Modules: nothing.
- 2026-11-13: an HTTP tool or MCP server of a module is its own service and never another module: `data` on
  `<tool>` or `<server>.<tool>` reads nothing of a module of that name, and a manifest whose tool or server with
  such a `data` right is named like another module of the workspace is refused on save (rename it).
  Modules: a tool or MCP server with a `data` right named like another module of the workspace: rename it, a save
  refuses it.
- 2026-11-13: what deck puts into a turn carries the mark of where it came from: a turn whose memory, lessons or
  skills of the workspace come from a module marked as holding text from outside starts marked, and so does a
  continuation of a marked process, a process sent back by a marked turn's remark and the master's turn told a note
  that quotes a marked process. A write that names no module — the owner's memory, a skill or document of the
  workspace — marks project master, which `project_trust` clears.
  Modules: nothing.
- 2026-11-14: under `run_usd` a paid call of a model deck cannot price (the API sent no cost, the model has no price in
  deck's settings) counts as past the cap: the next call of that run waits for the owner (an agent) or is refused (a
  script). A model of the owner's machine, a free one and a subscription are not money.
  Modules: a module that calls a model under `run_usd` asks the owner to give that model a price in deck's settings,
  or the run waits for the owner after its first call.
- 2026-11-14: calls of models of one run under `run_usd` go one at a time, each counted with what the ones before it
  cost: a script's parallel calls wait for each other, and the run spends no more than when it calls in a row.
  Modules: nothing.
- 2026-11-14: the owner's no or revoke to `network` or `files` of a module stops its running MCP servers at once; the
  next call of their tools starts them in the box of what the module holds then.
  Modules: nothing.
- 2026-11-14: where text from outside came from (`untrusted` of `projects_list`, `read` of a process and of a chat
  topic) is said in the owner's language; a module's mark reads "the call <command> of <who>" and the data "the data
  of <module>, written by <who>".
  Modules: nothing.
- 2026-11-14: an HTTP tool of POST, PUT, PATCH or DELETE carries a request body its caller writes, whatever right its
  author names (this line holds the one of 2026-11-13 on such tools): a marked turn calls it only by the owner's
  once; one whose `"right"` names `data` sends the body with the owner's key, so enabling the module does not give it,
  the owner's always to it takes the passkey and `rights_list` says it sends the body by its author's word
  (`exit: true`). A GET stays as it was, free on a named host.
  Modules: an HTTP tool that only reads is a GET, free on a named host.
- 2026-11-14: a script of `"runtime": "python"` runs by `uv run --script` on deck's one python (3.11 in the image), so
  its PEP 723 block gives it its packages; uv downloads no python (`UV_PYTHON_DOWNLOADS=never`), and a script whose
  `requires-python` that python does not meet fails as `program.missing` naming both versions. The file of a script
  stays under `work/projects/<id>/scripts/` by its path in the module (a trial's under `drafts/`), so all runs of it
  share one uv environment.
  Modules: a script of `"runtime": "exec"` whose first line is `#!/usr/bin/env -S uv run --script` gets `"runtime":
  "python"` (`manifest_check` names it); a `requires-python` above 3.11 is lowered to it.
- 2026-11-14: the daily cleanup removes a cache of a module untouched for 30 days: each folder of `$DECK_DATA/.cache`
  and of the `.cache` and `.npm` of its MCP servers' homes whole, uv's by the last run of a script of the module, and
  uv's environments of a script beyond one a file. An export of a module carries no caches, by the rule of snapshots
  (folders starting with a dot or named like a cache, `node_modules`, `hf`, `venv`, `site-packages`). The disk row
  names the folder of every module and its caches.
  Modules: a script that keeps what it must not lose in `$DECK_DATA/.cache` keeps it in its data folder.
- 2026-11-14: `deck.project_report` says what a module did in a period (`days`, 1 is today) by the rights of the catalog,
  a line a subject: the hosts its programs and agents reached with how many requests (a tunnel of HTTPS counts once),
  the calls that needed a right (made and `refused`), turns on a login, paid model calls (`usd`) and turns that read
  text from outside deck (right `outside`). The door writes the hosts a box reached to the journal, the owner's
  `calls_list`: lines of outcome `reached` with `subject` (the host) and `count`, at the end of a run and on the way;
  the master reads them summed up by `project_report`. `rights_list` gives
  `used` (the last use), `module` and `title` (the right in the owner's words); an open process gives `opens` (`hosts`
  of its box, `login` of its CLI).
  Modules: nothing.
- 2026-11-14: one screen of rights: Settings → Rights lists the rights of every module under its module or, with
  `params.by` `right`, under the right, each with its answer (`state` of `rights_list`), when last used and a revoke at
  one tap; `params.project` narrows it to one module; a right of the master is deck's own, without buttons. The rights table of a module's settings and the list of rights on the page
  of a draft are gone: the draft's card says how many rights enabling gives and how many ask first, with a button to
  Rights. A module's report is the screen `rights-report` (`project`, `period`). An open process gives `marks` (its
  hosts and login as labels) and a chat topic `opens`; the head of Today says how many runs hold the network or a login.
  Modules: a button of a module that opened the rights of its settings opens the screen `deck/settings` with `params`
  `tab: Rights` and `project`.
- 2026-11-14: `asks_list` gives `waits`, why a request waits for the owner in the owner's words (by the row of the
  table of decisions), and with `by_work` puts the open requests of one process in one item with `parts`, each with its
  own buttons, and buttons for all (verbs `allow_all`, `deny_all`, `allow_work_all`); `ask_answer` takes `also`, other
  requests of the same process answered the same (allow, allow_work or deny). `process_get` gives `why_waits` and
  `waits_ask` of a process whose request is open. New verbs `rights` and `report`; a list item of deck's screens has `parts`.
  Modules: nothing.
- 2026-11-14: weights of models never live in deck: a model is a connection to a ready open-source server or a cloud
  API. `manifest_get`, `manifest_check`, `manifest_save` and an import warn, and still take the module, of `files: gpu`
  with a package that loads weights (torch, diffusers, transformers, …) in a script's PEP 723 header, of mlx, CUDA or
  onnxruntime-gpu in a header, of a script that downloads from Hugging Face or `network` on huggingface.co, and of a
  script of `runtime: node` (a script is Python; node only starts a ready JS engine). `files: gpu` is for rendering
  and video.
  Modules: a script that loads weights or downloads them from Hugging Face calls a model of a connection instead; a
  script of `runtime: node` is rewritten in Python, node only starting a ready JS engine (`manifest_check` names
  both).
- 2026-11-14: the master has the skills `models` (a model is a ready open-source server or a cloud API: a server by
  kind, its install on a Mac or Linux, its connection through a node or a local address, cloud or own by how often,
  a model tried through the cloud) and `first-setup` (three ways to reach models and the assignments of each kind). A
  `files: gpu` right is for rendering and video on Linux; on a Mac the box lets every program use the graphics card.
  The master reads `spend_list` and `spend_days_list`, to count how often a module calls a paid model.
  Modules: nothing.
- 2026-11-14: a usage limit pauses what its answer speaks of: OpenRouter's `free-models-per-*` pauses every free model
  of that connection (health row `limit:<connection>:free`), a limit of a CLI's subscription every way to it, on a node
  too (`limit:<connection>`), any other the model. A limit without a reset is tried again once in two seconds (a CLI,
  which retried already, pauses at once), then pauses 5, 10, 20, 40 minutes and an hour at most. A call of an `@role`
  through `model_call` or `$DECK_MODELS` skips a paused model until its end and calls a model that did not answer
  last for ten minutes; a 429 makes a model paused, not red. The row `limit:<cli>` shows the windows of the
  subscription (5 hours, week: share used, reset); at 98 % new turns go to the next model until the window resets, a
  limit that resets within a minute is waited out on the same login.
  Modules: nothing.
- 2026-11-14: self-checks spend less and show what they spend: a CLI is not checked as deck starts, only on the button,
  after a broken turn and again while red; a model at a limit is checked once, when its pause ends; the models of one
  connection are checked one at a time; the calls of a self-check are in the journal of model calls as command
  `self-check` without a process (`spend_list`), but for a check run on a node. A limit a self-check meets is a pause, not a failed check.
  Modules: nothing.
- 2026-11-15: a built-in CLI (claude-code, codex) deck never checked is checked as deck starts, so a fresh install
  shows it needs a login (without one the CLI refuses before any model call); one checked before still is not.
  Modules: nothing.
- 2026-11-15: search works out of the box: `compose.yaml` runs SearXNG beside deck, and the first run gives a workspace
  with no search the connection `searxng` (`http://searxng:8080`, api raw, local), its model `searxng` (kind search,
  free) and the assignment of search; a search the owner set up stays. deck without Docker sets SearXNG up by the
  master's models skill (the recipe left deck's text of no search).
  Modules: nothing.
- 2026-11-15: a CLI has more than one subscription login: `deck.connection_set {name, api: "cli", agent: "claude-code"
  | "codex"}` adds another login (such as `claude-code-2`), a connection with its own sign-in (`deck.agent_login` by
  its name), homes, self-check, quota and pause, and a model of its name in the CLI (its default model; more by
  `deck.model_set` on that connection), assigned and a fallback as any model; `deck.connection_delete` removes it with
  its sign-in. The right `login` names the login (`login: claude-code-2`): a module on the first login does not run on
  the second until it declares it too. A login runs on deck's machine, not `@<node>`.
  Modules: a module that runs on another login declares `login` on its name too (`login: claude-code-2`).
- 2026-11-17: `deck.screen_get` takes several topics in `topic`, separated by spaces, and reads the blocks any of them
  changes in one read. An answer to an ask that is answered or expired already (`deck.ask_answer`, a question of the
  chat taken back, or one deck closed itself because what it asked about changed) is refused with HTTP 410, not 409:
  what it acted on is over; read it again rather than tell it.
  Modules: a script that tells an ask answered already by 409: read 410.
- 2026-11-18: A call of a turn that brings text from outside (a tool, an MCP server, a browser, a page) marks the
  turn before it runs, whatever it answers: an error of the other side marks it too. A call that is not a read has its
  line in the journal from its start, `making` (an intent to act outside deck makes it `started`); a deck that stopped
  before its outcome leaves the line `unknown`; it asks the owner about an intent to act outside deck and a call the
  owner allowed, as before.
  Modules: nothing.
- 2026-11-18: The files a process that read text from outside deck keeps (by its result or left in its results
  folder) mark the data of its module as holding text from outside, as its writes of records do.
  Modules: nothing.
- 2026-11-19: A call that waited for the owner's yes is made, once allowed, as its caller is then: a script, tool or
  model process as itself (its journal line names it, not an agent), a trial as a trial, a token with the rights it
  has now (a token revoked meanwhile gets the call refused), an agent with the calls its command lists. `call_explain`
  of a process and a button on a note act as the process that wrote it.
  Modules: nothing.
- 2026-11-20: `commands_list` gives the master the form of `deck.project_trust` (Settings → Rights, a dialog that takes
  `project`), so the master links the owner to it; the `runtime` of a script in `manifest_format_get` says that python
  runs by `uv run --script` with its PEP 723 block; `manifest_check`, `manifest_save`, a read of a manifest and an
  import warn of a script of `runtime` `exec` with `uv run` in its shebang. Each line here since 2026-11-10 now ends with
  what a module does about it: read them again from 2026-11-10. The line of 2026-11-13 on HTTP tools of POST, PUT,
  PATCH or DELETE is now within the one of 2026-11-14, and `calls_list` is named the owner's.
  Modules: a script of `"runtime": "exec"` whose first line is `#!/usr/bin/env -S uv run --script` gets
  `"runtime": "python"`.
- 2026-11-20: `manifest_check`, `manifest_save` and an import warn of the lines not in English of a module's scripts,
  its prompt files and the prompts of its commands, a warning a file with the numbers of its lines (a word of two
  letters or more of a script other than Latin, such as Cyrillic); they still take the module. The `i18n` of a
  manifest is not warned.
  Modules: a script that writes its words in another language writes them in English and puts the owner's words in
  `i18n`; a prompt in another language is rewritten in English, its agent writing in the language deck gives.
- 2026-11-20: deck writes the intent of a call of a tool that sends (an HTTP or MCP tool with the right to send, an
  action in deck's browser) itself, before the tool runs; a call the owner makes of a command or tool that sends keeps
  a line of the journal too. The failure of an MCP or browser call whose answer did not come reads
  `deck: <tool>: <why>; the outcome is unknown and the owner decides whether to repeat it`, as an HTTP tool's does,
  and the line of one that was answered or did not leave deck keeps the error its caller got.
  Modules: nothing to change; a call of unknown outcome is still not repeated until the owner decides.
- 2026-11-20: A call over HTTP may carry its key in the header `Deck-Key`: a call again with the key of one deck made,
  as a press of the web client sent again after its answer was lost, gives what the first gave and acts once; a key is
  kept a day, a call still being made or of unknown outcome is refused, and a call that gave a token is not answered
  twice. `deck.chat_send` loses its own retry key: the press of the chat carries its key. A cron trigger's run is
  keyed by its slot, which starts once.
  Modules: nothing to change.
- 2026-11-20: The owner's time zone is a setting (`time_zone`, Settings → Advanced → Limits, an IANA name such as
  Europe/Oslo): cron triggers run by its wall clock and move to it when it is set, and Today, the journal and the
  report of rights count the owner's day in it; deck's own zone (the `TZ` of its process) while it is not set.
  Modules: a cron of a manifest reads the owner's clock as before.
- 2026-11-21: A call says what it did: the answer of `POST /api/commands/<name>` carries the header `Deck-Effect`
  (`done`, `started`, `waiting` for the owner's answer, `unchanged`), and the answer of a tool of deck's MCP server
  `_meta.effect` beside the process it started (`_meta.process`) or the request it waits on (`_meta.ask`); the data
  of the answer is as before. A cron trigger whose call waits for the owner's answer says so in the health of its
  project (`trigger:<project>.<command>`, a warning naming the request) until a run of it starts, where it said
  nothing; a slot fired again after deck stopped names the run it started then.
  Modules: nothing to change; a master that reads the health sees the trigger waiting for the owner.
- 2026-11-21: A change `deck.document_propose` makes by the owner's yes is the owner's edit: its revision's author is
  `owner` and its reason starts with who proposed it ("proposed by master: …"). So when deck ships a new text of the
  same skill or fact, the owner's edit stands where both changed the same place, and you get a note of what of deck's
  new text it lacks to tell the owner.
  Modules: nothing to change.
- 2026-11-21: A turn of an agent whose last call the model API refused (a 400 such as a tool the model named that
  was not given) has no answer, a result schema or not: the work goes on on the next model of its role, else the run
  fails with `model.unavailable` and the words of the API, where a command without a result schema ended done with the
  agent's text of the error.
  Modules: nothing to change; a script that read such a "done" text as a result now sees the run fail.
- 2026-11-21: `deck.web_search` fails with `model.unavailable` naming the engines when a SearXNG answers no results
  because its engines did not answer (`unresponsive_engines`, such as a suspension by a rate limit), where it gave an
  empty list; that search is red in health and the next search of the role takes the query. deck sends at most two
  searches at once and answers the same query of a workspace within 10 minutes by the results it got, its line of the
  journal marked `cached`. SearXNG of compose.yaml asks Bing, Yahoo and Mojeek too.
  Modules: an agent or script that took an empty list as "nothing on the web" now gets the failure; repeating a query
  does not search again within 10 minutes, so change the query instead.
- 2026-11-21: A run of a script asks at its start for the hosts its module declares under network for its programs
  that the owner has not answered, such as hosts added after the module was enabled, where the proxy refused them
  without a word: the run waits (`waiting:right`) on one request that names them all, and "for this work", "always"
  or "no" answers each. The start of an agent asks its login and its agents' hosts in one request too, where it asked
  one at a time. A host the proxy refused a script that ended well is a line `deck: the proxy refused: …` of its log.
  Modules: nothing to change; declare every host a script reaches under network in rights.
- 2026-11-21: deck's MCP server lists its permission tool `approve` only to Claude Code and Codex, which ask it about
  their own tools; an ACP agent such as Goose no longer sees it, where calling it made a request of the owner that
  meant nothing.
  Modules: nothing to change.
- 2026-11-21: A run of a trigger does not wait for hosts of its scripts the owner has not answered: it runs without
  them, its log says `deck: not granted yet: …`, and one open request of the module asks for them, however many runs
  go. `deck.web_search` fails on no results only when none of the web engines of the SearXNG answered (by its
  `/config`); an empty answer beside an engine that missed is an answer. The cache of a query is per the searches of
  the caller's assignment; two requests at once go to each search connection of a workspace, a search takes at most
  30 seconds. A start asks the subscription login in a request of its own, apart from hosts.
  Modules: a script a trigger runs reads `deck: not granted yet` in its log until the owner answers.
- 2026-11-22: The request of a module for hosts of its scripts, which runs of triggers leave, closes by itself once
  the owner answers each of its hosts in the module's rights; a no to it keeps the yes the owner gave one of its hosts
  since. Runs of triggers at once leave one such request.
  Modules: nothing to change.
- 2026-11-22: `deck.web_search` waits at most 10 seconds for a busy search connection, then goes to the next search
  of the role without blaming the busy one; it counts as engines a SearXNG asks the enabled ones of `general` that
  are `web` too, by its `/config` read once in 5 minutes, and a SearXNG that names none answers no results as an answer.
  Modules: nothing to change.
- 2026-11-22: `deck.web_search` takes no results of a SearXNG whose `/config` it cannot read, while engines did not
  answer, as a search that did not answer; no results while engines did not answer are not kept for the same query.
  Modules: nothing to change.
- 2026-11-22: A request of a module for hosts whose every host the owner answered in its rights, one with a no,
  closes refused, not as done; a run of a trigger asks for no host granted or refused a moment before, and requests
  of a right at first use made at once are one.
  Modules: nothing to change.
- 2026-11-22: A change of what a module runs (a prompt, a skill, a script) that a turn which read text from outside
  made by the owner's yes is the owner's: it no longer marks the module or the master, so the turns that read it later
  are not marked by it. An edit of such a turn whose old text does not occur once is refused before anything is
  asked or marked, with the same error as before.
  Modules: nothing to change.
- 2026-11-22: A request of `deck.asks_list` (and `deck.process_asks_list`) heads with the module the call changes:
  `module`, and `headline` — that module and what changes in the owner's words ("tyres: change scripts/search.py"),
  where `project` stays the module that asks. `waits` says where text from outside came from in short (the data of the
  module it last passed through and its first source); `read` holds it whole. The diff of a change of a document is
  `diff`, no more among the lines of `change`, and on Today it is folded under the details.
  Modules: nothing to change; a master that reads requests reads the module they change in `module`.
- 2026-11-22: A request heads with the module that asks and the module the call changes («evil → tyres: …») when they
  differ; the module of a module's own command is always that module, whatever its input names. Where text from outside
  came from is kept as data beside its words, so the short words on a request are deck's, not parsed from the chain.
  The diff of a change of what a module runs shows on the request (`diff`, its input under the details when `folded`);
  a yes to a diff cut short does not make the change the owner's, so it still marks what it writes. A call that would
  mark what it writes and that its command refuses (an edit whose old text is not there, a document that is not) is
  refused before it marks anything, and an agent's call naming another module marks nothing.
  Modules: nothing to change.
- 2026-11-22: The mark of the modules a call writes goes with its first write: a call refused before it writes (no
  right on the module, a revision behind, a kind it may not save) marks nothing. A module's command reads and writes
  its own module, whatever its input names by a field of format `project`. A change of instructions is cut short for
  the owner past 6000 characters or a line past 300, as past 60 lines, and a yes to it then keeps the mark.
  Modules: nothing to change.
- 2026-11-22: A run an automation token from outside starts holds the token's words as text from outside ("the input
  of automation token …"), and its module is marked by the call, also for a token that holds one command of it.
  Modules: nothing to change.
- 2026-11-22: The request a run makes as it starts (a host or login it needs) offers only "once" when the run holds
  text from outside deck (started by an automation token from outside, or by a marked parent), and says where that
  text came from.
  Modules: nothing to change.
- 2026-11-22: The owner's start of a work of a module (their press of a button of the module's screen that deck drew
  within the week, not a form, nor one its custom block's frame presses, or the master's turn of their own word that
  read nothing from outside) is their yes to its changes of the documents of that module its manifest lets it write
  (`writes`: prompts, skills, scripts; not custom blocks): a turn of that work that read text from outside saves them
  without a request each, listed among the changes made without the owner with their undo. Any other module, the
  master's own instructions, custom blocks and every way out still ask.
  Modules: nothing to change.
- 2026-11-22: The commands `cover_draw`, `theme_draw` and `widget_draw` of deck are gone: deck's buttons that drew covers,
  the pictures of a theme and the view of a card send the owner's words to the master in the chat
  (`deck.chat_send`), and how to draw is the master's skills `themes` and `widgets`; the size of a card comes as
  `size` in the screen of the message. A text a button gives to a field of format `text` of a command of deck (such
  as `text` of `deck.chat_send`, `deck.model_call` or `deck.owner_notify`) is said in the owner's language when it is a
  phrase deck's words know (deck's own screens only). The wish and the image model the dialogs of a cover asked for the owner now says in the chat; with no
  model named the master takes a free image model, a local one first, before the models assigned to image, as deck did.
  Modules: take `cover_draw`, `theme_draw` and `widget_draw` of deck out of `calls`; nothing else (a button of a
  module's screen calls only its module's commands).
- 2026-11-22: deck updates from v0.2.0 and later; a base of v0.1 is refused at start with the advice to update to
  v0.3.2 first. `deck.project_import` raises a manifest of format 16 to 17 and refuses an older one, as it refuses any
  format it does not read.
  Modules: a module exported before v0.2 (format 13–15) — rewrite its manifest to the current format before import.
- 2026-11-24: `master.work` takes an optional `project` (format `project`): the module the owner's word named for the
  work to build or change. A work the master's turn of the owner's word started with it, a turn that read nothing from
  outside, has the owner's yes to the changes of that module's prompts, skills and scripts, as a work of a module the
  owner pressed has for its own; without it, or for the master itself, each change still asks.
  Modules: nothing to change.
- 2026-11-24: A call that joins a work going (another call for its record, or a call of its topic) and is not the
  owner's own start (their press of a button deck drew, the master's turn of their word that read nothing from outside)
  takes the work's yes to change its module: from then on each change of its prompts, skills and scripts asks. The
  work a model hands on to the next model keeps what the owner allowed the work: that yes, the calls their press named
  and not made yet, and the answers "for this work"; so does the run again after calls that came while it ran, while
  the work still holds that yes (otherwise it starts with nothing, as before). A yes taken stays taken, also when the
  owner's own start joins the work after. A rework or continue (`deck.process_rework`) not by the owner's press of the
  button deck gives for it in the process's chat or the topic (a token's, the master's, one a custom block's frame
  sends) takes the yes as a join does, and its agent is not told the owner asked.
  Modules: nothing to change.
- 2026-11-24: A button deck drew allows its calls and gives its yes for at most a week: until the start of the UTC day
  six to seven days after it was drawn (it was seven to eight); past that a button that named no calls still presses, without the yes, and a field `allows` deck did not sign is refused,
  one of no calls too.
  Modules: nothing to change.
- 2026-12-04: an undo from the owner's feed whose call fails (not one refused because the document changed since)
  writes a note of deck in the feed and an error row `undo:<module>` in the module's health (`health_list` kind
  `undo`); the module's next undo that succeeds clears it.
  Modules: nothing to change.
- 2026-12-04: the master reads another module's data (records, documents by name or id, search hits, the data folder,
  runs and the work of models) by the right data of its built-in manifest, as a module reads by its own; its rights stay
  deck's own, granted at deck's start, so its reach is the same as before.
  Modules: nothing.
- 2026-12-04: the mark of text from outside that a turn writes into a document is the revision's, not its module's:
  a `document_save`, `manifest_save` or `document_revert` by a marked turn or an untrusted token marks the revision it
  writes; a turn given that skill or memory, or reading that document with `document_get`, is marked by it and the
  mark names it. The next whole text an unmarked turn saves carries no mark; an edit of parts (`old`/`new`) and a
  revert to a marked text keep it. Records still mark their module; `project_trust` clears its documents too.
  Modules: nothing.
- 2026-12-04: `processes_list` gives each row `marked` (true or false) and no longer `read`; `process_get` keeps `read`
  and adds `why`, where the text from outside came from in one line (its first source and the module it last passed
  through), and `trust`, the module whose `project_trust` takes the mark off; `call_explain` of a marked turn gives
  `why` and `trust` too. A request of a marked call says plainly why it asks by the kind of its source, and its `read`
  is that one line. Marks given by skills and memory say "written by" instead of "where … wrote".
  Modules: a screen or skill that read `read` from `processes_list` reads `marked`, and `why` of `process_get`.
- 2026-12-04: a request to save a document (`document_save`, `manifest_save`) that expires or goes stale still refuses
  its caller "expired" or "stale", and its text now waits for the owner as deck's own `document_propose` of that
  document, with the revision it was written from as `if_revision` and the writer's mark. That proposal does not
  expire or go stale: it shows the diff of its text against the current one under the details, has no limit of its
  diff, and the owner's yes saves it as a new revision over a newer one. `document_propose` takes a module's prompt,
  script, custom block or manifest only from deck; a call of it naming one is refused.
  Modules: nothing; an agent whose save expired need not save it again, the owner has it.
- 2026-12-04: a script whose box has the network is no longer marked as having read text from outside when the result
  schema of its command holds no free text: only numbers, integers, booleans, null and strings of an `enum` or `const`,
  objects closed by `"additionalProperties": false` and arrays whose `items` are declared. Its writes of records into a
  collection whose schema is the same do not mark its module. Its first other call (a document, a feed or chat line,
  another command), a line on stderr, a failure or a result off its schema marks it by its network, as before.
  Modules: a script that only counts can declare such schemas, and its data stays unmarked.
- 2026-12-04: deck's own `document_propose` of an expired or stale save is held in the same transaction that closes
  the save, so a crash between them loses no text. When the document changes after it is held, deck closes it and holds
  it again with the diff against the newer text and that revision as `if_revision`; a yes to the old one is refused,
  and the yes goes only over the revision whose diff the owner saw. A proposal of an edit of parts of a marked revision
  keeps that revision's mark when its writer has none, as a live edit of parts does.
  Modules: nothing.
- 2026-12-04: `process_get` of a process held before its turn for the owner's answer to a right (a host, a login)
  gives `wait.reason` `right`, which its result schema now names among the reasons; it gave `right` before, off the
  schema.
  Modules: nothing.
- 2026-12-04: `record_update` takes `patch`, only the fields given (null removes one; key fields cannot change), so a
  field another writer set meanwhile stays; `if_updated_at`, the `updated_at` read, refuses the edit as changed (409)
  when the record changed after it; and instead of `record` a `where` of `records_list`'s form with `collection`
  (`project` optional) and `max` (100 when omitted, at most 100): more matches than `max` refuse it with nothing
  changed. It answers `{"ok": true, "changed": n}`. A batch by anyone but the owner, outside a draft, is one line of
  made without you whose undo writes the records' data back. `data`, the whole new data of one record, stays.
  Modules: a script or prompt that reads a record only to change one field can send `patch`; a loop of
  `record_update` over many records can be one call with `where` and `max`.
- 2026-12-04: an `old` part of `manifest_save` is found by its JSON: spaces and line breaks outside strings mean
  nothing, so a compact `"x": {"type": ["string", "null"]}` finds the saved laid-out one; inside a string a space
  counts as written.
  Modules: copy a part of the manifest in any layout; no read of its spacing first.
- 2026-12-04: `records_list` has no `fields` of its own: its `fields` are those of every read, paths from the root, so
  a field of a record is `data.<field>` and `title` is the record's title; an unknown collection's refusal names the
  collections there are. `health_list` takes `problems` (only the rows not ok); an ok row says its note (a version, a
  snapshot, a share of a limit, a model's speed) in `text`, and `error` holds only a failure. `rights_list` takes `lang`.
  Modules: ask `records_list` for `["data.status"]`, not `["status"]`; a script or prompt with the old form fails.
- 2026-12-04: `process_tell` is open to agents: an agent tells a live agent process its own process started, at any
  depth; any other is refused, and the owner still tells every process. The message enters the running turn, or comes
  with the next one, named by the sending process (`process <id> (<command>)`); the sender's journal line holds
  `from`, `process` and the text. Files stay the owner's.
  Modules: an agent that started helpers can correct one at work with `process_tell` instead of waiting for its end.
- 2026-12-04: an input field of `format: model` (a string, a new App Intents format) names the model an agent
  command's process starts on. deck checks the name before the process starts: a configured model that fits the
  command, is in its assignment when it has one, is allowed by the module's rights and is up; another is refused with
  the list of those that fit. A hand-on to the next model of the assignment stays as it was, in the work's journal.
  `master.work` takes an optional `model` of that format; the dispatch skill says when to give it.
  Modules: an agent command may declare a field of format `model` to let its callers pick the model.
- 2026-12-04: a process a reply of the master started (a `master.work`) shows a choice or a form with
  `deck.chat_block_show` in that reply's topic. It is a question of the process: the process waits for it (wait
  reason `answer`) till the term of the setting `confirm_hours`, and the owner's answer, in the topic or among what
  waits for them, resumes the same session with it, with no message of the owner and no new reply; past the term the
  session goes on told no answer came. Another block of the same turn takes the question back.
  Modules: nothing; the master's `work` prompt says to ask this way.
- 2026-12-04: `deck.process_tell` from the master reaches any process a process of the master started, at any
  depth, so a later reply tells a `master.work` an earlier reply started; a module's agent still tells only those its
  own process started. An agent's message to a process that waits for the owner's answer does not resume it: it comes
  with the answer (`delivered`: "when the owner answers what it waits for"). A `model` named for a work that fits but
  is down no longer refuses the start: the work waits for it; a refusal lists every model that fits.
  Modules: nothing.
- 2026-12-04: `deck.secure_address_get` gives the first https address deck is started with by `-public` (deck's
  compose sets it from `DECK_DOMAIN`), else its tailnet's; the hints of the start log, `deck pair` and the microphone
  lead to `-public` and `DECK_DOMAIN` instead of `-tailscale`.
  Modules: nothing.
- 2026-12-04: `deck.projects_list` gives each module `missing`, the agents, models and folders it uses that no node
  has, and `waits_for`, the node that alone has what it needs while that node is off; a starter whose agents no
  machine has is not in `deck.starters_list`. A script run whose folders only an away node holds waits for that node
  with no term (`wait.reason` `node`) and starts once it is back, instead of failing after a few minutes.
  Modules: nothing.
- 2026-12-04: `deck.agent_set` (the owner alone) adds an ACP agent by its `command` and `env`, a template whose
  `{model_url}`, `{model}` and `{key}` take deck's proxy, the model and the proxy's stand-in key; `deck.agent_delete`
  removes one no model runs in. `model_set` `agent` takes such an agent beside goose and is no longer an enum.
  Modules: nothing.
- 2026-12-04: the setting `module_library` (the owner alone) is the https address of the library's index, a JSON
  list of `link`, `version`, `sha256` and `author`; `deck.library_list` reads it, `refused` on an entry deck does not
  take.
  Modules: nothing.
- 2026-12-04: `deck.project_import` takes `link`, an https link of a module's .zip (the owner alone): an entry of the
  library has its `sha256` checked, another link is marked not from the library on `deck.project_draft_list`
  (`link`, `not_from_library`); a .zip over 32 MB packed or unpacked is refused. Either lands as a draft.
  Modules: nothing.
- 2026-12-04: `deck.project_update` (the owner alone) brings the newer version of a module installed by a link, the
  edits made since it was installed merged in (the manifest by its parts, other files by lines); it grants nothing.
  Where the version and an edit changed the same place nothing changes and `conflicts` lists each place.
  Modules: nothing.
- 2026-12-04: `deck.manifest_save` and `deck.document_save` refuse a `reason` starting "the module's version at its
  link", which only an update writes. A module whose command runs on a model or agent no machine has (no model, no
  connection, no agent of deck) is `missing` it, and a starter naming one is not offered. `projects_list` says a
  module's folders are missing when they lie on two machines, as its run is refused.
  Modules: a reason of that start is refused; name a model or agent deck has.
- 2026-12-04: `deck.rights_list` folds a module's network hosts of one answer into one row (`hosts`, its first host
  in `subject`) and gives every row `unused_days`, the days since its last use or answer; `why` of a right format 17
  carried over is the module's description, and format 17 writes the why "the module needs it for its work"; a data
  row names the module and collection, not the pattern; money shows only where a call may cost. `deck.right_set`
  takes `hosts` to answer every host of a row at once.
  Modules: a why ending "in format 16" or that sentence: write the module's own reason.
- 2026-12-04: `deck.screen_capture` works in deck's image; it first draws a blank page, and the health rows
  `screen-shot-computer` and `screen-shot-phone` are ok only once that page's picture is written. A failing row of
  `deck.health_list` gives one line in `error` and the details under it (a browser's log) in `text`; a failed shot
  answers that one line.
  Modules: nothing.
- 2026-12-04: `deck.processes_list` and `deck.process_get` give `online`, true while an open process holds a host or
  a CLI login open; Today shows one internet sign by it instead of the hosts. `deck.feed_mark_read` with `all` says
  how many notes it marked read.
  Modules: nothing.
- 2026-12-04: `deck.processes_list` filters by `model` (its name in deck's settings or its id), `since`, `until` (the
  start, RFC 3339) and `cost` (at least this paid `cost_usd`), sorts by `sort` (`started`, `cost`, `model`, a leading
  `-` descending), and each row gives `model`, the model that answered, `cost_usd` (left out when a price is unknown,
  never 0) and `subscription_usd` apart.
  Modules: nothing.
- 2026-12-04: `deck.right_revoke` (the owner alone; `project` optional) forgets every answer of always unused for 14
  days or more, of one module or of all, the master's aside; Settings, Rights, is a card per right of the catalog
  whose dialog holds the rights by module, the trust of a module's data and the master's `master_web`.
  Modules: nothing.
- 2026-12-04: `deck.spend_list` takes `period` (`day`, `week`, `month`: the last 1, 7 or 30 days) and `by: model`
  (one row a model), and each row gives `unpriced`, the paid calls of unknown cost left out of `cost_usd`.
  `deck.models_list` with a `period` gives each model, to the owner and the master, `use` (`calls`, `tokens`,
  `spend_usd` from `spend_list`, null when a price is unknown) and a free model `limit` (`tpm`, `quota: unknown`,
  `refused_at` and `reset` of a pause for a limit).
  Modules: nothing.
- 2026-12-05: `deck.chat_send` takes `ask` in its `screen`: the owner's Explain on a request opens a topic whose
  message names the request; your turn there gets the request (module, what, why, the rights it touches) and says
  what a yes changes, why, which rights and what the owner risks. The request's card waits in that topic; only the
  owner's press on it answers it, never your reply.
  Modules: nothing.
- 2026-12-05: a failure row of `deck.feed_list` (`kind: failure` or `failures`) gains `hint`, one line in the owner's
  words of what broke and what to do by its `error_type` (or that you are on it, while a run of yours for it is open),
  and `running`, true while the run it would start again runs; the owner's Health shows `hint`, the raw error under
  details, and no "Run again" while `running`.
  Modules: nothing.
- 2026-12-05: `deck.model_choices_list` (owner only) gives the kinds a model of a `connection` may make and, with a
  `kind`, the agents that may run it; Settings → Models adds a model by steps (a connection, a kind, then the form),
  so a link that opens the `model` dialog without `kind` lands on the step of the kind.
  Modules: nothing.
- 2026-12-05: `deck.projects_list` gives each module's `secrets`, the names of the secrets its manifest has the owner
  set; Settings → Modules shows a module by its name and cover alone, a badge of its secrets opening their form, with
  no table "Secrets of the modules" and no "Arrange the tiles" there.
  Modules: nothing.
- 2026-12-05: a filter of a table or list whose field the input of its source reads from the param of the screen of
  the same name (`"model": "=param.model ?? ''"`) stays in the address: the screen read with the param shows it picked,
  the command narrows by it, and a reload keeps it. Schedule → Runs filters its History so by model, module and state,
  by period and least paid on its side, shows the model that answered and what a run paid (unknown, never 0), and the
  calls of the gateway under it; a model's card in Settings opens Runs filtered by that model.
  Modules: a filter of yours can be kept in the address this way.
- 2026-12-05: `deck.memory_map` has no `picture` any more: deck draws no picture of memory. Each of its `nodes` says
  what it feeds (`feeds`, ids of other nodes), the address of the screen of deck that shows its facts (`open`) and,
  for a command on a schedule, whether its trigger is paused (`paused`). Settings → Memory draws the map live in a
  custom block, `custom/memory-map.html`, a document of yours like any other: edit it to change the map; its buttons
  run or pause a schedule only after the owner says yes, and a revision a marked turn writes carries its mark.
  Modules: nothing.
- 2026-12-05: Schedule → Schedule draws what runs by itself in a custom block, `custom/schedule.html`, a document of
  yours over `deck.triggers_list`: the next runs by day and time with the next day on an axis, each command with those
  that run after it, the module of each with its pause. Its buttons run a schedule now, pause or resume it or its whole
  module and pick a command's model, each only after the owner says yes. "Did not pass" stays on top; the tables of
  what runs and what is paused are gone.
  Modules: nothing.
- 2026-12-05: `deck.menu_get` gives a module's card `waits`, the node off now that alone has what the module needs, and
  the client dims that card as waiting for it; a module whose need no node has (what `projects_list` says in
  `missing`) gets no card, and Settings → Modules says what it lacks.
  Modules: nothing.
- 2026-12-05: `deck.projects_list` no longer puts a module's folders in `missing` when they are on different machines:
  that is a fault of its setup, which its `meta` says, and the module keeps its card.
  Modules: nothing.
- 2026-12-05: the chat is lighter: `deck.chat_topics_list` has no `modules` (the topics' module filter goes; its
  `module` input stays) and gives `paid`, the models priced in deck's settings; the `work` of a reply in
  `deck.chat_get` and the turn of `deck.chat_turn_get` carry `logo`, the words of the model's mark; a turn's lines
  and steps leave out deck's own permission calls.
  Modules: nothing.
- 2026-12-05: the owner may reply to a message of a topic or a part of it: `deck.chat_send` takes `quote`, a JSON
  object with `message` (the id of a message of the same topic) and `text` (the part quoted, the whole when
  omitted); the reply turn gets the quote as a quoted block above the owner's text, a retelling keeps it, and a
  message of `deck.chat_get` gives its `quote` (`message`, `role`, `text`).
  Modules: nothing.
- 2026-12-05: once a model works as an agent and the owner has no module set up, `deck.today_get` holds a line of
  kind `setup` whose button sends the owner's message "First setup of deck" (in their language) to a new topic of
  the master, naming the skill `first-setup`: lead the first setup by that skill. deck installs nothing.
  Modules: nothing.
- 2026-12-05: a schema whose object admits names it does not declare (`additionalProperties` other than `false`, or
  `patternProperties`) holds free text in those names unless `propertyNames` is an `enum` or `const`, so a script whose
  result or collection has such an object is marked by its network. `deck.manifest_save` with `old` and `new` by a
  turn that read nothing from outside keeps the mark of the manifest's current revision, as `deck.document_save` does.
  Modules: a script that only counts closes its objects with `"additionalProperties": false` or fixes their names.
- 2026-12-05: the master's writes to another module go by its grants, as its reads do: `deck.record_upsert`,
  `deck.record_update`, `deck.record_delete`, `deck.collection_delete` and `deck.document_save` need the right data on
  the module (its collection or document), and `deck.manifest_save` and a manifest's `deck.document_revert` the right
  modules on it. Its built-in manifest grants both on `*`, so nothing it does now is refused.
  Modules: nothing.
- 2026-12-06: a run of a trigger whose script needs hosts of its module the owner has not answered waits for the
  owner, as an agent's turn does: every such run waits on one open request of the module, always starts them with the
  hosts, a no starts them without. The log line `deck: not granted yet: …` is gone.
  Modules: a script a trigger runs no longer reads `deck: not granted yet`; a run that needs a new host waits for the
  owner's answer instead of going without it.
- 2026-12-06: the master changes another module only by its right modules on it: `deck.document_delete` and
  `deck.document_revert` of any document of the module, `deck.process_stop` of its run, `deck.trigger_pause` of its
  trigger and `deck.project_pause` of it; its right data no longer lets it delete or revert, and neither needs it. Its
  built-in manifest grants modules on `*`, so nothing it does now is refused.
  Modules: nothing.
- 2026-12-06: three rules that went by the master's kind now go by its right modules on the module acted on:
  deleting a draft it wrote (`deck.project_delete`), telling with `deck.process_tell` a process an earlier process of
  its project started (an agent may too, by the right modules on that process's module), and the owner's word in chat
  as the yes to the changes of the module `master.work` names. Its built-in manifest grants modules on `*`, so nothing
  it does now is refused.
  Modules: nothing.
- 2026-12-06: a network name the owner granted as one of the local network reaches its private address: the start
  request shows where a declared name (host or host:port) leads, and the owner's always to it marks the grant local;
  then the module's scripts, MCP servers and HTTP tools reach that name, not its subdomains and not from a node. A
  name granted public that later resolves to a private address stays refused, and no name reaches deck's own
  machine, its gateway, link-local addresses or a cloud's metadata.
  Modules: a module that names a docker container's or a LAN host's IP may declare its name instead.
- 2026-12-06: the master reads pages on a turn that read text from outside by its network grant, when the owner said
  that grant also holds on such a turn; the setting `master_web` no longer decides it, and an update turned its
  `always` into that answer on the master's network grant. A module's grant without that answer still asks.
  Modules: nothing.
- 2026-12-06: the setting `master_web` is gone from `settings_list` and `setting_set`. The owner answers whether the
  master reads pages after a turn read text from outside on its network row of the Rights screen: `right_set` takes
  `marked` (`yes`, `no`) with `answer: always` on the master's network alone, `yes` with a passkey touched within five
  minutes; a row of `rights_list` says `marked` when its always holds on such a turn.
  Modules: nothing.
- 2026-12-06: a string value of an HTTP tool's JSON `body` may name a secret, `$secret.<name>`, or a field of a
  secret whose value is a JSON object, `$secret.<name>.<field>` (a secret of the whole name, when set, wins); deck
  fills it when it sends the call. A URL, a file body and a multipart body still refuse `$secret.`. Every answer is
  cut of the call's secrets, also escaped for JSON or a URL or in base64, whatever its type; a binary answer that
  holds one is refused and no file is saved.
  Modules: a service that signs in by a POST of its login and password needs no token the owner mints: a login tool
  with `"body": {"login": "$secret.svc.login", "password": "$secret.svc.password"}` and the owner's secret `svc` set
  to `{"login": "…", "password": "…"}`.
- 2026-12-06: the prompt of `master.research` names its web as the web_search and web_fetch tools of the deck MCP
  server, called by the names the agent's tool list gives them (`deck__web_search` on Goose), where it named a bare
  `web_search` that a model on an ACP agent called and its API refused.
  Modules: an agent prompt that names a deck tool says it is a tool of the deck MCP server, not a bare name.
- 2026-12-06: an agent's turn that ends without a result while processes it started still run goes on once in its
  session, told to wait for them with `process_get` and its `wait`; it fails `agent.left` only when it ends so a
  second time. The master's `work` prompt says to wait for the researches it starts.
  Modules: an agent that starts processes waits for them with `process_get` before it ends its turn.
- 2026-12-06: a failed call of a module's tool has its type: `network` when the service did not answer or answered a
  status of 429 or 500 and above, `result.invalid` for an answer that does not parse, is cut or is off the result
  schema, `input.invalid` for 400, 404, 413 and 422, and the new `tool.status` (the module's) for any other status or
  an MCP tool's error; the status and the service's answer are in the process's `error_details`. The master is told
  of such a failed process with its type, as of any module's.
  Modules: read `error_type` and `error_details` of a failed tool process rather than its error text.
- 2026-12-06: a part of an item of `asks_list` with `by_work` gives the diff of the document its yes saves in a field of
  its own, `diff`, and no longer in its `text`; Today shows each part's diff under the item's details.
  Modules: read a part's `diff` for what a save changes, not its `text`.
- 2026-12-06: the master's data right only reads: its writes to another module's records and documents
  (`deck.record_upsert`, `deck.record_update`, `deck.record_delete`, `deck.collection_delete`, `deck.document_save`) need
  its right modules on that module, as its `deck.process_rework` and `deck.trigger_run` of another module now do. Its
  built-in manifest grants modules on `*`, so nothing it does now is refused.
  Modules: nothing.
- 2026-12-06: `theme_get` gives `tokens`: `light` and `dark`, each the theme's design tokens as values, named by MCP
  Apps' style variables (`--color-background-primary`, `--color-text-secondary`, `--border-radius-lg`, `--font-sans`,
  …), with the accent, the palette, the radii and deck's tokens resolved, a color as hex; `theme_format_get`'s
  `catalog.standard` maps them, and marks `parts` and `css` `web_only`, worn by the web client alone.
  Modules: a `custom` block or a skin that wants the theme's values reads `tokens` rather than parsing `css`.
- 2026-12-06: `deck.attention_get` gives what needs the owner as one read: what waits, fails, ends and runs, by
  project, with one state of six (`ask`, `error`, `chat`, `done`, `working`, `idle`, chosen in that order), its first
  line, count and the button that opens it; the menu's pulse and Today are built from it.
  Modules: nothing.
- 2026-12-06: `deck.models_list` gives each agent `own`: an ACP agent the owner added, which Settings removes by
  `deck.agent_delete`; Settings adds one by `deck.agent_set`.
  Modules: nothing.
- 2026-12-06: an entry of the library's index names its module: `name` beside `link`, `version`, `sha256` and
  `author` (`deck.library_list` gives it; an entry without it is `refused`). `deck.project_update` takes the newest
  entry of the module's name above the installed version, at any link, its `sha256` checked, and the module then
  follows that link. While the index does not read, `deck.project_import` by a link still makes a draft not from the
  library, the reason in `warnings`, and `deck.project_update` fails with it.
  Modules: a library's entries give `name`; skills/module-builder/SKILL.md, "Publish a module in a library".
- 2026-12-06: `triggers_list` gives `description`, the command's description in the owner's words, and its `title` is
  the command's title, else that description; `processes_list`'s `sort` also takes `project` and `command` (a leading
  `-` descends).
  Modules: a screen that shows a trigger shows `title`, the command's name only under `details`.
- 2026-12-06: `deck.project_update` of an enabled module changes nothing at once: it holds the merged version as a
  request with its diff and gives `waiting` (that request) and `text`; the owner's yes saves it, edits kept, and a no
  keeps the module as it was. A draft updates at once as before; a right the newer version adds still waits.
  Modules: nothing.
- 2026-12-06: the built-in Tailscale is gone: deck no longer joins the tailnet itself, and its image and binaries are
  built without it. A deck started with `-tailscale` or `DECK_TAILSCALE` still starts, and its health row
  `tailscale:builtin` (warning) says so, pointing to docs/install.md, "Moving off the built-in Tailscale"; the row
  `tailscale` is gone. `deck.secure_address_get` gives only the https address of `-public`.
  Modules: nothing.
- 2026-12-06: `deck.models_list` with `period` gives `use.text` (the period, calls, tokens and spend in the owner's
  words, an unknown price said so) and a free model's `limit.minute` (tokens of the last minute) and `limit.text`
  (its tokens a minute, quota unknown, the pause of a limit with its reset); Settings → Models shows them on each
  model and its use opens the model's runs.
  Modules: nothing.
- 2026-12-06: `screen_get` answers in deck's own protocol (`deck/1`, the `$defs` of `schemas/catalog.json`), not
  A2UI: a whole read is one message `{version, root, nodes, data}` whose nodes are deck's kinds (a block's type,
  `columns`, `tabs` with a node a tab, `dialog`) with `title`, `description`, `children` and `props`, and the data of
  each block read by its id; a read with `topic` or `block` is a JSON Patch `{version, block, ops}` of each block it
  reads, one op `{"op": "add", "path": "", "value"}` that gives the block's data whole.
  Modules: a script or prompt that reads `screen_get` reads `nodes` and `data`, not `updateComponents` or
  `updateDataModel`.
- 2026-12-06: deck checks every call of a custom block's frame itself: the frame calls only the buttons deck drew
  for that block, with their fixed params and the fields of `from_block`, and records of `from_items` only among the
  items it was given; anything else is refused. A frame reads the files of its module as such a button. An input
  field named `drawn` or `from_frame` is deck's own, as allows and retry_key are.
  Modules: an input field named `drawn` or `from_frame` — rename it; a custom block calls only its buttons, as before.
- 2026-12-06: deck tells the master of a failure one way, one event in one input shape: `kind` (`failed`, `screen`,
  `unheard`, `incident`), `process`, `project`, `command`, `screen`, `type` (of an incident: `result_running`,
  `result_not_done`, `after_not_started`) and `text`; `incident` goes to `on_incident`, the others to `on_error`, at
  most once an hour a project and command. `whose` and `incident` left the input (`process_get` gives `whose`); an
  answer of the owner a process did not act on is `kind: unheard`, no longer a note of the master's next turn. The
  master's own failures come too, but a failure of `on_error` or `on_incident` is a note in the owner's feed.
  `feed_list` failures and `attention_get` items say `on_it` while a run of the master that took the failure goes.
  Modules: nothing.
- 2026-12-06: `screen_get` takes what the owner opened as one object `state` (`filters`, `pages`, `open`,
  `dialog`, `tab`, `sub`, the `readState` of `schemas/catalog.json`); the JSON text fields `filter`, `pages` and
  `open` and the fields `dialog`, `tab` and `sub` are gone and refused as unknown; a read with `block` is as before.
  The result schema of every command names its `required` fields, those it always gives; `schemas/frame.json` holds
  the results of the reads a client's frame calls.
  Modules: a script that read a screen with `filter`, `pages`, `open`, `dialog`, `tab` or `sub` sends them in `state`
  as JSON values, not text.
- 2026-12-06: a request to create a document that expires or goes stale is kept as deck's proposal of the new document,
  as a save of one that exists was: `document_propose` takes `kind` for it, which only deck's own proposal uses. A
  request past its term expires on its own: one whose proposal deck cannot make stays open, named in the health row
  `proposals` of the workspace, while the others expire.
  Modules: nothing.
- 2026-12-06: the master acts on a failure itself: `process_retry` takes the master with its `modules` right on the
  process's module and an optional `model`, a model of the assignment of the process's agent command, which runs the
  retry on that model and the ones after it; a model outside the assignment is refused, and so is a retry of a process
  with a call of unknown outcome until the owner decides it. `on_error` and `on_incident` list their calls and read
  the skill `incident-recovery`, which says what to do by the type of the failure.
  Modules: nothing.
- 2026-12-06: a button of deck with a built-in verb carries its `tone` (`danger` for delete, remove and revoke) and
  its `role` (`opens` for a row's open, `always` for allow always, `resumes` for rework) in what a screen read
  gives; the client reads these fields and matches no verb. A module's buttons name no verb.
  Modules: nothing.
- 2026-12-06: `deck.memory_map` lists as commands of memory those the triggers of your manifest start, each with its
  triggers (`reply` among them), so a trigger you add shows there. Its `nodes` have no `feeds` any more: what feeds
  what is `FEEDS` in `custom/memory-map.html`, your document, which names your commands. The node of the agents' own
  memory says in `details` the settings each provider turns it off with, as the provider gives them.
  Modules: nothing.
- 2026-12-06: a run that fails at a model's limit (`model.limit`) or on a model that did not answer
  (`model.unavailable`) past the last model of its chain reaches `on_error` with that type, once an hour a project
  and command; a run handed on to the next model does not, nor a failure of deck's own.
  Modules: nothing.
- 2026-12-06: `process_retry` with `model` refuses a model that is paused, down or on a node offline, saying why and
  until when, as a new start would not take it.
  Modules: nothing.
- 2026-12-06: in `screen_get`, a list item's `details` is always text: an expression that gives an object or a list
  gives its JSON. A read by anyone but the owner leaves out a custom block's `html` and a document's `text` and gives
  their `size` and `whole`, the read of the block alone; `schemas/catalog.json` now says so.
  Modules: a script that read an item's `details` as an object parses it as JSON.
- 2026-12-06: a list (`*_list`) an agent or a script calls without `fields` gives each row only its id, title and state
  (the fields of each list are its brief; `records_list` gives `id`, `key`, `title`, `processes_list` `id`, `title`,
  `state`) and one line of the fields it left out: to an agent a second text of the answer, to a script the header
  `Deck-Left-Out`. With `fields` a list gives those fields, as before; the owner's screens and calls get rows whole.
  Modules: a script or a prompt that reads a field of a row a list does not give in brief (`data`, `command`,
  `error`, …) names it in `fields`, such as `"fields": ["id", "key", "data"]` for `records_list`.
- 2026-12-06: `deck.processes_list` has no input `brief` any more ("leave results out"): a call that names it is
  refused as an unknown field. Its rows to an agent or a script are brief by default; ask `fields` for what you read.
  Modules: a call of `deck.processes_list` with `brief` drops it and names in `fields` the fields it reads.
- 2026-12-06: `deck.spend_list` gives each row `title`, what its command does in the owner's words, beside `command`,
  its name.
  Modules: a screen or script that shows the spend of commands shows `title` and keeps `command` for details.
- 2026-12-07, format 18: `widgets` (views of a card, a small screen each) is gone; a module's card is its `widget`, a
  socket `{name, sizes, out, in, actions}`: `out` the fields deck gives it, each typed (`type` number, string, boolean,
  or array with `items`; `format` date-time, `enum`, `contentMediaType`; or `series`) and read by its `source` with
  `value`, in the order of what a card of one cell shows first; `in` the fields it takes back, of App Intents types;
  `actions` its buttons with no item. deck rewrote every stored manifest: a view's stat became a number, a list a list,
  a chart a series each, the buttons that need no item its actions.
  Modules: a module that had views checks its `widget` reads what its card should show, the most important first.
- 2026-12-07: `deck.widget_get` (project, widget) gives a module's widget, or with no project one of deck's, as one
  message of deck's protocol: the widget node (`sizes`, typed `out` each with its `title`, `in`, its `actions` signed
  as a screen's buttons, and `roles` for every size: a field `lead`, `line` or `hide`, a button `button` or `hide`)
  and, as the root's data, the value of each `out` by name; the root names the topics after which it is read again.
  A list gives at most its source's `limit` items. The menu gives a module's card the `widgets` sizes of its socket,
  and its button asks the master for the widget's look, a skin, in place of a view for a size.
  Modules: nothing.
- 2026-12-07, format 18: an HTTP tool may sign in by the token another tool of its module gets: `"auth": {"type":
  "login", "tool": "<login tool>", "token": "<field of its JSON answer>"}`, with `header` and `prefix` (by default
  `Authorization` and `Bearer `). deck calls the login tool itself, with no input, before a call with no token and
  once more after a 401; a second 401 fails the call as a sign-in for the owner to redo. The token is kept as the
  module's secret `<login tool>_token` and cut out of answers like a secret; the login tool is no command of the
  module. A login auth naming a tool the module lacks, a login tool with input, or no `token` field is refused on save.
  Modules: a module whose script calls a login tool and passes its token on makes the other tools sign in by it.
- 2026-12-07, themes: deck draws every surface by its material in a theme's tokens: the page behind, a panel
  (the menu, the screen and the chat; the token `island` is `panel` now), a block, a card of a module, a dialog and
  the tabs, each by its fill, `<surface>-radius`, `<surface>-shadow` and, for a panel and the tabs of a screen,
  `<surface>-blur`; a dialog, a menu and the tab bar of a phone float over the page and blur nothing. The parts `card`, `island`, `tile`, `widget` and `dialog` are gone and `tabs` keeps only its text;
  a theme's CSS keeps text and controls: no gradient, no blur, no `backdrop-filter`, and no background, box-shadow or
  border-radius on a surface (`catalog.surfaces` of `deck.theme_format_get`); the class `.island` is `.panel`,
  `.backdrop` and `.meadow` are gone. deck rewrote every stored theme so.
  Modules: a module or skill that writes a theme gives its surfaces as these tokens, not as parts or CSS.
- 2026-12-07: a widget's look is a skin, the module's document `skins/<widget>.json` (kind doc) by
  `deck.skin_format_get`: the `theme` and `revision` it is made in (`deck.theme_get` gives the theme's `revision`;
  a shipped theme the owner has not changed has none, 0) and the catalog's parameters: `look`, `states` by the value
  of an `out` named `state`, `layers` and `shader`. A skin its schema refuses is not saved, with the reason.
  `deck.widget_get` gives a module's skin while its theme is worn, of any revision of it, and none of another theme;
  a skin never changes the widget's `out` or actions. The master makes a skin on the owner's word, and once a
  revision of the worn theme for each widget that has one by its trigger `on: theme` (command `skin`, input project,
  widget, theme, revision and the model of the role widget).
  Modules: nothing; the master's own widgets skill says how to make one.
- 2026-12-07: a widget's skin may have picture layers, kept by deck by theme and size of the card: the command
  `deck.widget_layer_set` (project, widget, size, theme, file) sets the picture of one, in place of the one before, and
  refuses a file that is not a picture or a size the widget has not. `deck.widget_get` gives in `skin.layers` the
  layers of the worn theme, each with its `size`, and none of another theme; the `layers` of a skin document are not
  given. The master draws them by the image model once a theme and size.
  Modules: nothing; a module's skin document leaves `layers` out.
- 2026-12-07: a tool signed by a login tool needs the login's right on itself when that ranks higher (network, then
  data, then send): a GET signed by a POST login is `send` on the GET tool, and the owner is asked for it. An answer
  of always to it holds to the login's method, URL, headers and body too, so a changed login asks again.
  Modules: a module with a login tool declares the right of each tool it signs as deck now reads it (`send` for a
  POST login); a save that lacks it says which.
- 2026-12-07: the client draws a widget's picture layer: the one made for the card's size, else one without a size,
  laid over the skin's fill, and the text over it keeps the page's backing as over a shader.
  Modules: nothing.
- 2026-12-07: `deck.chat_turn_get` gives the turn's `now` `{text, act}`: what it does now in the owner's words,
  naming no command or tool, and its kind (`think`, `read`, `search`, `draw`, `write`, `work`, `wait`); a call's
  `act` may be `write`. The buttons of a turn come final: a retry of a broken reply is labelled "Answer on <provider>",
  the first of the topic's last message `primary`; a told work's open button is "Open the process", its go-on `primary`.
  Modules: nothing.
- 2026-12-07: `deck.module_use_list {project}` gives how the owner used a module in the last 13 weeks: each screen,
  tab and command of its current manifest with `last_used` (a day) and `weeks`, the uses by week, this week first.
  Deck counts the screens and tabs the owner's devices read and the module's commands the owner called, a count a
  day; a script's or an agent's reads and calls count nothing. It reads under the right by which a module reads
  another's manifest; a process's call gets each row's name and `last_used` unless it asks for `weeks`.
  Modules: nothing.
- 2026-12-07: `deck.manifest_save` takes `undo`, a revision of the manifest whose change is taken back from the current
  one by parts, the changes after it kept; a part changed since is refused. The undo of a manifest change made without
  the owner is this call, so it no longer refuses when the owner changed something else of the manifest since.
  Modules: nothing.
- 2026-12-07: the owner's accounts are one list on Settings → Models: `models_list` gives `accounts` (each login of
  Claude Code and Codex, ACP agent and connection of a key, with its title, state, the work it serves and the work it
  may take) and `adds` (what the owner may add now); one dialog `account` adds a subscription login, signs it in, gives
  it work and checks it. `deck.account_rename` names an account for the owner; work, rights and sign-ins still go by
  its name. The dialogs `login`, the tables Agents and Connections are gone; `dialog=connections` opens with
  `create=key` or a `name`, `dialog=agent` with `create=agent`.
  Modules: a button to `dialog=connections` adds `create: key`; one to the login dialog opens `dialog=account`.
- 2026-12-07: an ask has one shape in `deck.asks_list`, `deck.process_asks_list` and the chat's asks: `headline`,
  `why`, `waits`, `change`, `diff`, `details` (new: what stays under the disclosure — the diff, where its text came
  from, who asks and the call whole) and `actions`, every button in its order with its final label, `later` (role
  `aside`, no call) last. The fields `folded` and `allow` (the label of the yes, now that button's label) of
  `asks_list` and `allow`/`deny` of `process_asks_list`'s asks are gone: press the button of `actions` by its verb.
  Modules: a script or prompt that read `allow` or `deny` of an ask reads the button of that verb in `actions`.
- 2026-12-07: the master's daily review adapts modules to how the owner uses them, by its skill `adapt-modules`: by
  `deck.module_use_list` and what the owner said of a module, it shortens the tasks the owner sets it again and again,
  hides a screen (out of `menu`), a tab or a button unused for 8 weeks of a module deck counted that long, and removes
  it 4 weeks later; a button of verb stop, delete, remove or revoke, one with `confirm` or `hold` and a command a
  trigger runs stay. Each change is a `manifest_save` with its reason, a line of the changes with its undo.
  Modules: nothing.
- 2026-12-07: the mascot is a setting of its own: `deck.mascot_get` gives its name (Deki by default, the name the
  master is shown by in the menu) and, once set, the frame of each of its six states (idle, thinking, working, waiting,
  done, error); `deck.mascot_set` takes a name, six frames of one picture type and one square size of at most 2 MB
  each, or both, and refuses a frame missing or unlike the others; `reset: true` alone makes it today's Deki again. The
  master's project keeps its name and rights.
  Modules: nothing.
- 2026-12-07: the chat is deck's widget `chat` (`deck.widget_get {widget: "chat"}`), not a screen: `in` (a JSON
  object of the widget's typed in: `topic`, 0 for a new one, the newest without one; `project`, the module whose
  commands an empty topic suggests) picks what it shows, and its value holds the outs `chat` (`chat_get`), `topics`
  (`chat_topics_list`) and `turn` (`chat_turn_get`). `widget_get` takes `in` for any widget, checked against its
  `in`, read by its sources as `param.<name>`, and `topic`: only the outs those event topics change are read. An out of
  type `object`, a read's answer whole, is only deck's own. The screen `chat` and the block type `chat` are gone.
  Modules: nothing; the master reads its topic by `chat_get` as before.
- 2026-12-07: the master's skill `mascot` renames the mascot, makes it a new look on the owner's word — one picture by
  `deck.model_call` of kind image, each of the six frames an edit of it (`file`) by the same model, every frame checked
  against it — and sets name and frames in one `deck.mascot_set`; `reset: true` gives Deki back.
  Modules: nothing.
- 2026-12-07: a message of the owner carries the tab of the screen it was written on (`deck.chat_send`'s `screen`
  takes `tab`), and the master's brief names it with the screen's address, which `deck.screen_capture` takes to draw
  what the owner sees.
  Modules: nothing.
- 2026-12-07: deck's MCP tools of a turn carry no `title`, only the name, description and input; `commands_list`
  and `command_describe` still give each command's title.
  Modules: nothing.
- 2026-12-07: the island is deck's widget `island` (`deck.widget_get {widget: "island"}`) at the top of every screen:
  its outs are `attention` (`attention_get` cut to `state`, `line` and `count`) and `ask`, the first item of
  `asks_list` cut to what and why (`headline`, `what`, `why`) and its buttons. A request of `asks_list` that is a
  question of the master's chat gives `topic`, the topic it waits in. An object out of deck's own widgets takes a
  `limit` that cuts a list.
  Modules: nothing.
- 2026-12-07: Deki's strip is deck's widget `strip` (`deck.widget_get {widget: "strip"}`) at the foot of every
  screen: its outs are `attention`, as the island's, and `today`, the first line of `today_get`; a press opens the
  chat. Today is no card of the tiles any more: `screen_get` has no `widget` field (a screen is never sized to a
  card), `layout_get` and `layout_set` have no card `today`, and `widget` is no longer a param only the client reads.
  Modules: nothing.
- 2026-12-07: `deck.screen_show {project, screen, record, tab}` opens a module's screen on the owner's device: a turn of
  the master's chat topic calls it, and the screen opens at once on the device of the owner's last message of the
  topic; it changes no data. A chat message keeps the device it was sent from; `deck.shown_get` gives a device the
  newest show, under the topic `shown`.
  Modules: nothing.
- 2026-12-07: `deck.menu_get`'s `pulse` holds only the counts the frame shows: `asks`, `errors`, `failed` and `notes`;
  `state`, `line`, `mark`, `running`, `opens` and `hosts` are gone (`deck.attention_get` says the state, `today_get`
  the runs that hold the network).
  Modules: nothing.
- 2026-12-07: a theme has no picture `cockpit` any more: `deck.theme_image_set` takes the slots `backdrop` and
  `pattern`, `theme_get`'s `images` has no `cockpit`, and `theme_check` no longer checks Today's words over a picture.
  A stored `cockpit` picture stays with its theme and goes when the theme is deleted.
  Modules: nothing.
- 2026-12-07: `deck.module_use_list` counts a day of the workspace's `time_zone` setting, not of UTC: `since`,
  `last_used` and the weeks follow the owner's days.
  Modules: nothing.
- 2026-12-07: the web client draws a widget's skin by CSS: its `look` wears `fill`, `border`, `float` (a shadow below it,
  as of a lift, no longer moving), `glow` and `blur` (a frost over the fill); `reflection` and `particles` are no longer
  drawn, a level an adapter may skip. A skin's `layers` and `shader` are worn as before.
  Modules: a skin that showed its card by reflection or particles alone gives it a `glow`, `border` or `fill`.
- 2026-12-07: the owner pins modules to the dock at the foot of every screen from a card's menu: `deck.dock_pin
  {project, pinned}` adds a module at the end of the dock or takes it out, one list for every device; `deck.menu_get`
  gives `dock`, the pinned modules in order, and on each module's entry `pin`, the press that pins or unpins it.
  Modules: nothing.
- 2026-12-07: deck's widget `strip` is gone (`deck.widget_get {widget: "strip"}` answers 404): the dock at the foot of
  every screen replaces it, and reads `deck.menu_get` (each module's `running` and `asks`, the pinned `dock`) and
  `deck.attention_get`. A phone has no tabs at its foot any more: the same dock stands there, and a theme's `.nav` is
  the dock, `.nav-item` an icon in it and `.phone-bar` the dock of a phone.
  Modules: nothing.
- 2026-12-07: deck's screen `look` is gone (`deck.screen_get {screen: "look"}` answers 404): Look is the tab `Look` of
  Settings, `#/deck/settings?tab=Look`, and `deck.menu_get` names no `look`; the old address `#/deck/look` still
  opens that tab, `screen_capture` too. Tell the owner a theme is put on in Settings → Look.
  Modules: a prompt or skill that sends the owner to the screen Look says Settings → Look instead.
- 2026-12-07: there is no chat screen; the line of 2026-11-11 that names `#/deck/chat` is out of date. A topic's
  address is `#/?chat=<topic>`: the desktop with the chat open on that topic, so `screen_capture` of it draws the
  topic a reply answers. The memory map's summaries of topics open the master's documents, where they are kept.
  Modules: a prompt or skill that captures or links `#/deck/chat`: use `#/?chat=<topic>`.
- 2026-12-08: the dock's gear unfolds one menu: Today, deck's screens (Schedule, Spend, Files, Settings), the master's
  screens and "Arrange the desktop" (`#/deck/apps?arrange=1`, the desktop with its cards to arrange; the old `edit=1`
  is gone). deck's and the master's screens have no row of tabs at their top, the desktop no pencil of its own, and a
  module's screen no arrow back to the desktop: the dock's desktop icon is that way; an open record keeps its way back.
  Modules: a prompt or skill that sends the owner to a tab of deck's screens or to the desktop's pencil says the dock's
  gear instead.
- 2026-12-08: a change made without the owner is read like a note: `deck.feed_list` gives it `read` and the flag can_read,
  `unread` lists the notes and changes not read, and `deck.feed_mark_read` marks one by `entry`. With `all` it reads
  every note and change and closes the open failures, as `deck.process_dismiss` and `deck.health_mark_seen` do,
  except those a run of the master works on; it answers `closed` beside `read`. Today's "What was" lists only what is
  not read or closed; the history of each stays in "Done without you" and the Schedule.
  Modules: a module that reads `feed_list` with `unread` for notes alone gives `kind: note`.
- 2026-12-08: a module that waits to be enabled (an import, a starter, a draft the master built, a library install)
  is an ask of kind `enable` in `deck.asks_list`, counted by `deck.attention_get`, so it waits in the island and on
  Today: headline "Enable <module>", `why` its description, `change` the rights enabling grants, `details` what it
  still lacks, and the buttons `enable` (`deck.project_enable` of the revision in its `payload`, with the owner's fresh
  passkey), `review` (the screen `draft`) and `later`. `deck.ask_answer` refuses it; enabling or deleting the draft
  closes it, and a new revision of its manifest replaces it. `project_draft_list` gives `grants` and `first`.
  Modules: a prompt or skill that tells the owner to find a draft on its card may say it waits on Today too; a script
  that expects `asks_list` empty beside a draft skips the asks of kind `enable`.
- 2026-12-08: a press shows no note at the top of the screen and no Undo after it; why a press failed shows at its
  button. A button's `undo` is gone: a module whose button names it is read with a warning and saved only without it.
  `hold` no longer waits before the call: the part of the screen the button stands in steps aside once its call went.
  Modules: drop `undo` from every button of the manifest; a command's own `undo` (the change line's) stays.
- 2026-12-08: an item of `deck.attention_get` of state `chat` opens the desktop with the chat on its topic: its `open`
  is the screen `apps` with the param `chat` the topic's id, the address `#/?chat=<topic>`, not the screen `chat`.
  `deck.processes_list` gives an open reply of the master `topic_id` beside the title `topic`.
  Modules: a script that follows `open` of a chat item reads `params.chat` for the topic.
- 2026-12-08: deck draws the island black in every theme. A theme sets nothing for it: no token or part styles it,
  and `deck.theme_check` and `deck.theme_save` refuse a part `island` with that reason.
  Modules: a theme drops its part `island`; a skill that styles the island through a theme stops.
- 2026-12-08: the island grows into the line that no model can work as an agent, or into the first setup with Deki,
  once no ask waits; it folds by a press outside. The island's widget reads `today`, the first line of
  `deck.today_get`. That line of access gives a button that opens Settings → Models on the dialog `account`, the
  adding of an account. The screen `today` is gone: no surface opened it.
  Modules: a link to `#/deck/today` opens nothing; read `deck.today_get` for the lines of the day.
- 2026-12-08: the theme tokens `toast`, `toast-text` and `tile-veil` are gone: deck draws nothing by them. A stored
  theme that has them is worn without them and read with a warning; `deck.theme_check` and `deck.theme_save` refuse them.
  Modules: a theme drops `toast`, `toast-text` and `tile-veil`; the part `toast` stays.
- 2026-12-08: the owner sets what waits aside with Later, `deck.ask_later` (the owner's alone), until a time; until
  then `deck.asks_list` and the attention leave it out, and `deck.asks_list` with `later: true` gives it marked
  `later` with its `later_until`; it comes back once at that time, with no push, and keeps its own term.
  Modules: nothing.
- 2026-12-08: the login right of a CLI covers every login of that CLI the owner has: a module that declares `login`
  on `claude-code` works on an added login such as `claude-code-2` by the owner's answer on `claude-code`. A module
  that declares no login of a CLI runs on none of its logins at any door, a chat topic's model included, and
  `deck.assignment_set` refuses a model that does not fit the command, saying why.
  Modules: a module whose agents run on a subscription CLI declares `login` on the CLI (`claude-code`, `codex`), not
  on a login's own name.
- 2026-12-08: the theme's tokens take the design system's: `attention-ask` (what waits for the owner, the device's accent
  by default), `attention-error`, `attention-done` (the running dot, 3:1 on body, checked like text), the sizes
  `island-calm`, `island-open`, `island-grown`, `dock`, `chip`, `stat-icon` and the durations `duration-press`,
  `duration-hover`, `duration-chevron`, `duration-grow`, `duration-travel`, `duration-island-grow`; a theme of radius `0`
  squares the round chips, dots and badges too. The token `cockpit` (no Today card stands on the desktop) and
  `widget-row-gap`, the classes `today`, `hero`, `turn-step`, `left-out`, `toast` (an ask after a press opens the island) and the state `[data-big]` are gone: a stored
  theme is raised without them, the colour of `.nav .running` kept as `attention-done`, that of `.nav .asks` dropped; a
  theme that has them is read with a warning, and `deck.theme_check` and `deck.theme_save` refuse them. The standard
  tokens of a custom block read success and warning text in the palette's text shades and danger in dark as red-4, and
  a value may read `--radius-xs..xl`, `--font-text`, `--font-size-xs..lg` and `--heading-size-xs..xl`; the text and heading
  sizes a custom block gets follow the device's font size.
  Modules: a theme drops `cockpit`, `widget-row-gap` and the classes above, and sets `attention-*` instead of CSS on
  `.asks` or `.running`; a custom block that drew success or warning text in its own shade may read the standard token.
- 2026-12-08: a failure is one row a command: `deck.processes_list` with `failed` and `deck.feed_list` of failures give
  the newest failed run of each command with `repeats`, how many open failures of the command it stands for, and
  `deck.process_dismiss` of it closes them all. A failure's `on_it` is true only while your run that took it works;
  `sign_in` says that run waits for a sign-in. `deck.triggers_list` gives `failures`, the count beside `failure`.
  `deck.memory_map` has no `repeats` and no node of failures: failures are not memory.
  Modules: none.
- 2026-12-08: an account has one name, the one the owner gave it (`deck.account_rename`), wherever it shows.
  `deck.models_list` gives each model its `label` (its account's name, the model after it when the account holds
  more, "· on <node>" for one on a node), each connection its `title`, each choice of `choices` its `labels`, and the
  work of a command `label`, `labels` and `choice_options` (each choice as `{value, label}`) beside `model`, `models`
  and `choices`, and `down`, the model its `why` is of; groups, why lines and refusals of a model say the label. An
  item of a button's `options` may be `{value, label}`: the owner reads the label, the call gets the value.
  `deck.chat_topics_list` gives `options`, its models as `{value, label}`.
  Modules: nothing to change; a module may now give its options labels, and a screen that offers models may say
  `"options": "=choice_options"`; a script that parsed the model out of `why` reads `down`.
- 2026-12-08: an ask's words are deck's: `deck.asks_list` heads a request with deck's line of the call (the module it
  changes, what the call does, the right in words and where an outward call goes; no `→`, no command name, who asks
  only under `details`), gives `heading`, the kind in words, and `why`, the caller's own why labelled as its words and
  cut at 200 characters. Asks of one subject (the same module, command, input, right and mark, or the sign-in of one
  account) are one row with `count`, whose buttons answer them all by `ask_answer`'s `also`, which now takes asks of
  one subject of other processes too; while the login a work needs is missing, its ask is "Sign in to <account>" with
  the account's sign-in its one button. `process_get`'s `why_waits` is the same words.
  Modules: write `why` in the owner's language, one short sentence; a script that matched an ask's `headline` or
  `why` reads its `id`, `kind` and `count` instead.
- 2026-12-09: the master has one command for a failure of every kind: `on_error`, under the trigger `on: failure`, its
  input's `kind` one of `failed`, `screen`, `unheard` or `incident` (an incident's `type` `result_running`,
  `result_not_done` or `after_not_started`); `on_incident` and its prompt are gone, and a trigger `on: incident` warns
  on read and is refused on save. The owner's models of `on_incident` moved to `on_error` where it had none. A
  failure that comes while the master's run on the same project and command is still open reaches that run as a
  message instead of being lost.
  Modules: a manifest of the master the owner edited that keeps a trigger `on: incident` drops it.
- 2026-12-09: an account of `deck.models_list`'s `accounts` names its work: `serves` names the modules and commands
  whose work goes to it ("<module> · <command>", the rest counted), `works` lists them all and `idle` says why none
  does and what to press, by the fit of a model to a work; `give`, `give_groups` and `give_notes` offer the works it
  fits by their titles, grouped by module, each with the model it has now, as `{value, label}` items whose value is
  `deck.assignment_set`'s `assignments`; `roles`, `can`, `can_labels` and `model` are gone. Each CLI of `adds` gives
  `modules`, the modules that will work on a login added to it.
  Modules: nothing to change; a script that read an account's `roles` or `can` reads `works` and `give`.
- 2026-12-09: deck keeps the past by one mechanism of terms, the settings `keep_*` (`settings_list` names them: the
  copies to undo changes made without the owner, the runs of each trigger, deleted documents, chat topics, runs,
  the CLIs' transcripts, caches), each for the workspace and, by `setting_set`'s `module`, for a module apart;
  `settings_list` with `module` gives that module's terms. Only the owner sets a term. Past its term the undo of a
  change goes (its line stays), a trigger keeps its newest runs and every failed one, a deleted document goes with
  its revisions, an untouched topic keeps only its summary, a closed ask of an old run keeps no payload; the first
  cleanup after the update only lists in Today what it removes from the next day.
  Modules: nothing; tell the owner a module's term when it needs a longer past than the workspace keeps.
- 2026-12-09: a pause has a term: `deck.project_pause` and `deck.trigger_pause` take `until` (a time in RFC 3339;
  none holds until the owner resumes), and deck resumes them at the term. `deck.project_pause` is now `app/project`'s
  and stops more than the schedule: while a module is paused its failures go to the owner's feed and not to
  `on_error`, and the master or another module's agent starts none of its commands and saves none of its documents or
  its manifest (refused, the refusal naming the pause); the owner's own starts and the module's own runs pass.
  `deck.projects_list` and `deck.triggers_list` give `paused_until`; `deck.attention_get` lists each paused module as
  an item of state `paused`, "<module> paused until <time>", with Resume, which Today shows.
  Modules: none; the master pauses a module with a term when the owner says "do not touch X until …" (skill dispatch).
- 2026-12-09: a pause the owner set holds against agents: `project_pause` with `paused: false`, or with a new
  `until`, on a paused module, and `trigger_pause` with `paused: false` on a paused trigger, are refused to the master
  and to agents; only the owner resumes or moves a pause.
  Modules: nothing.
- 2026-12-09: a `stat` may compare its value with the previous period: `"compare": {"previous": "<expression over
  rows>", "label": "<words of the period>"}`; the screen shows the change (+12% for the week) under the value, in the
  stat's tone, and its data gives `previous` and `change` (a fraction, none when the previous value is zero).
  Modules: a stat that counts what the owner follows week by week may add `compare` (skill module-builder).
- 2026-12-09: the data of a block that failed in `screen_get` carries `hint`, what broke and what to do in the
  owner's words by the type of its failure, beside its raw `error`; Health lists a module's screen with a broken
  block as "A block of the screen <name> is broken" until it draws again.
  Modules: nothing.
- 2026-12-09: a `stat`, `list` or `chart` block of a widget's `blocks` needs a `title`, the words its card shows
  beside it in the owner's language; a card never shows a field's name. A stored manifest with such a block without
  one reads with a warning, and a save refuses it.
  Modules: give every such block a title, and its translation in `i18n`.
- 2026-12-09: `deck.project_enable` is titled "Enable module" and its button says so; a call of the owner that takes the
  passkey asks for it in the command's title, and enabling names the module by its title; `deck.project_draft_list`
  gives `screen`, the module's first screen, which the draft's page opens once it is enabled.
  Modules: nothing.
- 2026-12-09: `deck.spend_days_list` by provider gives each model's `account`, the title of the account it spends on,
  and `limit`, the line of that account's limits as its card shows it; `group` is gone. By project the master's work
  and deck's own are one row with no project, Deki.
  Modules: read `account` where a screen or script read `group` of `spend_days_list`; read the master's spend in the
  row with no project.
- 2026-12-09: a module's term of keeping is set and read by `project`, as every command of deck names a module:
  `setting_set` and `settings_list` take `project` in place of `module`. A module's settings are tabs by
  responsibility (General, Models, Runs by itself, Access, Rights, Keeping, Health); its Health lists its failed runs
  by their titles, each opening deck's run screen.
  Modules: nothing; the master sets a module's term with `project`.
- 2026-12-09: Settings → Models is two tabs, Accounts (`sub=Accounts`) and All models (`sub=All models`); the table
  Sign in to agents and the list Who does what are gone. An account signs in in the dialog
  `#/deck/settings?tab=Models&dialog=signin&login=<account>`, a key of a known provider is added in `dialog=key`, the
  owner's own server in `dialog=server`, and `dialog=connections` with a `name` edits an account. In
  `deck.models_list` an account has `group` (subscription, key, server, agent) and the windows of a subscription's
  limit as `quotas` ({text, used}), an add of kind key `url` and `api`, and a model `account`, the name of its account.
  A work's model is set in its module's settings.
  Modules: nothing; the master sends the owner to an account's sign-in by its dialog (skill first-setup).
- 2026-12-09: `deck.rights_list` folds the like rights of one module, one right and one answer, into one row: its
  `subjects` replace `hosts`, `details` names them a line each, a right of send says its commands by their titles, and
  `actions` are the presses of the row's answers. `deck.right_set` takes `subjects` for any right in place of `hosts`;
  `deck.right_revoke` takes `right` to revoke the unused of one right. Settings → Rights is a card a right; a module's rights are its settings' Rights tab.
  Modules: nothing; a button to `deck/settings` with `tab: Rights` and `project` shows that module's cards.
- 2026-12-09: `deck.feed_list` gives each line `module`, the title of its module; `deck.asks_list` gives an open
  request of a call the button Explain (a `deck.chat_send` with `chat`) before later; Today lists what waits as rows,
  each opening its card, those set aside under Set aside, and a process that waits for the owner under its ask.
  Modules: nothing.
- 2026-12-09: `deck.chat_get` of a topic without messages gives `access` ({title, text, actions}) while no model can
  answer yet: deck's line of it and the button that adds an account.
  Modules: nothing.
- 2026-12-09: the verb `run_again` is the button "Run again": its call names the run it started, which the client opens
  (role `follows`); deck's screens use it for `deck.process_retry` where they said Retry. `deck.process_get` gives
  `title`, the title of its command, and `started_by`, what started it in words; `deck.health_list` gives each row
  `title`, the title of the command or screen it checks.
  Modules: a button that runs a failed run again names the verb `run_again`.
- 2026-12-09: the catalog has the block `diagram`, nodes of a source and the links between them, which any module's
  screen may use: its `item` takes `links` (the ids of the items a node leads to) and `cron` (schedules the client
  says in words). Settings → Memory is one `diagram` of `deck.memory_map`; `custom/memory-map.html` is gone, and its
  `FEEDS` are the nodes' `feeds`. A node of `deck.memory_map` gives `feeds`, `project`, `command` (the name alone, no
  longer `master.<name>`), `cron`, `index` and the work of its command (`role`, `model`, `choices`, `choice_options`,
  …); `open`, `trigger` and `paused` are gone, and its `meta` no longer says the cron.
  Modules: a screen that shows what leads to what may draw it as a `diagram` instead of a `custom` block.
- 2026-12-09: `deck.projects_list` gives each module its `state` in one phrase: `works`, `paused`, `waits for you`
  (a draft, an ask, a secret not set or its node off) or `failed` (its manifest, its runs or checks, or no machine has
  what it needs). Settings → Modules is a list of a module's name and state, the line opening its settings; "Create
  module" there sends the owner's wish of a new module to you in a new chat topic: ask what it should do and build it
  by the module-builder skill.
  Modules: nothing.
- 2026-12-09: `deck.asks_list`'s `by_work` is gone, with its items' `parts` and the buttons `allow_all`, `deny_all`
  and `allow_work_all`: each request is its own row. `deck.ask_answer`'s `also` takes only asks of the same subject. A
  list's `item.parts` is gone: a manifest with it is read with a warning and saved only without it.
  Modules: a screen drops `item.parts`; a call of `deck.asks_list` drops `by_work`.
- 2026-12-09: an automation token reads the documents of the workspace (skills, themes, notes; `deck.document_get`
  and `deck.documents_list` without `project`, or a document of the workspace by id) only when its `data` or
  `modules` right is `*`, and changes them only when its `modules` right is `*`. `deck.tokens_list` gives `reaches`,
  what each token reaches in the owner's words.
  Modules: nothing.
- 2026-12-09: a button's `allows` stands for no call that spends money, reads the owner's data, reaches another
  module or calls a tool of the module with a key: such a call waits for the owner's ask, and a manifest whose `allows`
  names such a tool is read with a warning and saved only without it. An outward call `allows` lets through goes at
  once only with the values its manifest writes; one with a value `=` takes from the row waits for the ask.
  Modules: drop from `allows` the tools with a key and the calls of money, data or other modules; an outward call
  that needs a value of the row is asked by the run or confirmed in the ask.
- 2026-12-09: the journal of calls keeps a call a model refused for a limit; `deck.models_list` with a `period` gives a
  free model's `limit.refused`, its calls of the period refused for a limit, and `limit.refused_at`, the last of them
  (it was the start of the pause in force). A refused call is not in `deck.spend_list` nor in a model's `use`.
  Modules: nothing.
- 2026-12-09: a name of `network` the owner granted as one of the local network reaches only the addresses the owner
  saw in the request; when the name resolves to another local address, the next start of a run asks the owner again,
  and until a yes its calls there are refused. A name granted at enabling or on the Rights screen reaches its local
  address only after such a request. An agent's shell reaches a granted local name of `who: agent` through its door.
  Modules: nothing.
- 2026-12-09: an automation token whose `data` right is not `*` finds no document of the workspace by
  `deck.memory_search` and reads no theme (`deck.themes_list`, `deck.theme_get` are refused). A tool of a module's
  MCP server given a `$secret` (in its `env` or `url`) is a tool with a key: a button's `allows` stands for none of
  its calls. Only the master's reader `master.research` reads its pages by one answer for the work; a module's agent
  that only searches and reads pages asks for each page once its turn is marked, as before.
  Modules: drop from `allows` the tools of an MCP server that gets a `$secret`.
- 2026-12-09: the read `deck.today_start_list` lists the line Today starts with while deck cannot work yet
  (`access`: no model works as an agent; `setup`: no module set up), empty once both are; the island reads it instead
  of `deck.today_get`. The read `deck.project_pauses_list` lists the paused modules, the items of state `paused` of
  `deck.attention_get`; Today's Paused modules reads it. Both are the owner's and the master's to read in a screen,
  no tool of a turn. `deck.attention_get` no longer follows the topic `settings`.
  Modules: a widget or screen that reads `deck.today_get` only for its first line reads `deck.today_start_list`.
- 2026-12-09: a sum of money deck writes reads as a screen's `money` shows it: cents from a cent up (`$0.43`,
  `$1.00`, `$0.00`), two digits of its own below a cent (`$0.004`). The format's `right` says an own HTTP tool that
  posts takes the owner's passkey for an answer of always, as it did.
  Modules: nothing.
- 2026-12-09: a theme sets the corners of the calm island by the token `island-calm-radius` (0, xs..xl or a length);
  without it the island stays a pill, half of `island-calm`. `island-open` still sets the corners of the island grown.
  Modules: nothing.
- 2026-12-09: Schedule → Schedule and a module's Settings → Runs by itself draw what runs by itself with deck's
  blocks: a list by the day of the next run, how often in words, the commands after each under it, chips of module
  and state over it, and the block of nodes and links "What starts what" while a chain exists; run now, pause with
  its term and resume press as every button, with no ask. `custom/schedule.html` is gone from the master. Each row of
  `deck.triggers_list` has `day`, the heading of its day in the owner's words and zone, `leads`, the triggers that
  run after it, and `order` by the next run; `every` of a trigger after another names that command's title. A
  `list` block's `item.cron` says a cron in words before its meta, as a diagram's does.
  Modules: a screen that drew the triggers by `order` as the time of day reads `at`; a list may use `item.cron`.
- 2026-12-09: a memory fact may be of `type: instruction`, the owner's instruction for a while: `expires` its last
  day, none until the owner cancels it. deck gives the instructions in force of a module to every turn of it (and
  the master's about it) beside its index, drops one the day after it ends, and shows them in Today and Settings →
  Memory with Cancel (`deck.memory_instructions_list`); `deck.memory_map` gives `kinds`, the scheme of memory kinds.
  Modules: nothing; a fact that says "for a while" moves to `type: instruction` with its `expires`.
- 2026-12-09: `deck.processes_list` marks an open run with `asking` while an ask of it waits for the owner and is not
  set aside; `deck.asks_list` with `later` marks a set-aside ask the owner said Got it to on Today with `seen`; the
  owner's marks `seen_pauses` and `seen_aside` of `deck.setting_set` are Today's and not listed by
  `deck.settings_list`.
  Modules: nothing.
- 2026-12-09: the master's daily review hides or removes an unused screen, tab or button of a module only after the
  owner's yes: it asks once, one question for all modules, with "Do all", "Keep all" and each part, and changes
  nothing while no answer came.
  Modules: nothing.
- 2026-12-09: a card's shell (fill, border, blur, radius, shadow) is the theme's alone: a skin's `look` and `states`
  take only `glow` and `particles`, a skin has no `layers` (deck keeps those, `deck.widget_layer_set`), and a skin that
  sets `fill`, `border`, `blur`, `float`, `reflection` or `layers` is refused on save; one stored before is worn
  without them, `deck.widget_get` naming them in the root's `props.warnings`.
  Modules: a skin `skins/<widget>.json` with those parts is saved again with only `glow`, `particles`, `states` and
  `shader`.
- 2026-12-09: `deck.ask_answer` takes `all` with the answer `allow`: the owner's "Allow all" of the island and of
  Today's Decisions allows once every request of `ask` and `also`, of any subject, each the owner's own yes; a question,
  a sign-in, an unknown outcome and a module to enable stay. Only the owner calls it.
  Modules: nothing.
- 2026-12-09: a device that cannot hold a passkey, such as a TV, signs in by a code: its sign-in page asks for a code
  of eight letters and its QR, and the owner approves it in Settings, Devices with `deck.device_approve` (`code`), the
  owner alone, with a passkey touched after the ask. The device holds no passkey, so a call that takes a fresh one is
  refused from it.
  Modules: nothing.
- 2026-12-09, format 19: a module's `widget` is a small screen sized to its card: it keeps `name` and `sizes` and takes
  `blocks`, any blocks a screen takes (`stat`, `list`, `chart`, `table`, `form`, `actions`, `custom`, …), live by
  the same reads; `out`, `in` and `actions` are gone. The card shows the blocks that fit its height in their order, a
  chart takes the room left below, a long value wraps, and a widget with no block shows the module's cover.
  `deck.widget_get` of a module gives the blocks as the root's children, as `deck.screen_get` gives a screen's; it
  takes no `in`. The migration rewrote every stored widget: a field a `stat`, a series a `chart`, an array a `list`,
  the buttons an `actions` block (with an `in`, a `form` of each button's command).
  Modules: a widget with `out`, `in` or `actions` is written as `blocks`; a title on each stat, list and chart.
- 2026-12-09: making the look of a card makes its widget live: the widgets skill writes the module's widget of blocks
  from its data (by `deck.manifest_save`) and a skin of how it lives, never the card's shell; a module with nothing
  live stays as it is. The master's `skin` takes `projects`, every module of one run, in place of `project` and
  `widget`: the owner's "Refresh all cards" while arranging the tiles and a new revision of the theme each start one
  run that makes the cards one set in one style.
  Modules: nothing.
- 2026-12-09: a skin has no `states` (a widget of blocks has no state to wear them by): a skin with `states` is
  refused on save, one stored before is worn without them with the warning in `deck.widget_get`. "Refresh all cards"
  takes every module not paused with collections or commands, a widget yet or not. A memory fact of
  `type: instruction` is the owner's word: only the owner and the master save one; a module's agent proposes it
  with `document_propose`. An instruction's `expires` ends at the owner's midnight, by the setting `time_zone`.
  Modules: a skin `skins/<widget>.json` with `states` is saved again without them; an agent that saved an
  instruction proposes it instead.
- 2026-12-09: a master turn that read untrusted text (a page, a marked document) cannot save or revert a memory fact
  of `type: instruction` either; it proposes it with `document_propose`. `deck.provider_check` pressed during a
  running check answers `{"checking", "queued": true}` and runs one more after it; on a node away or with its program
  not installed it is refused with that reason.
  Modules: nothing; the master proposes an instruction from a turn that read a page.
- 2026-12-09: a run of the master's `skin` that a new revision of the theme starts (its input names `theme`) makes
  only the skins and their layers and keeps every widget's blocks; only the owner's press ("Refresh all cards", a
  card's button) remakes a widget. Notes of the feed and the journal of calls and spend go by the workspace's
  `keep_runs_days`, deleted chat topics by its `keep_deleted_days`.
  Modules: nothing.
- 2026-12-09: a button may name `url`, a site of http or https on any host (the owner's local services too), fixed
  or `=<expression>` over the item, instead of a command or a screen: the owner's press opens it in a new tab and
  calls nothing of deck; a row of a list or table whose `primary` button has one opens it on a press of the row, in
  screens and widgets, and shows its host. A url of another scheme is warned of on read and refused on save.
  Modules: a button that opened a screen only to show a link may name the site's `url` instead.
- 2026-12-09: a request to save again a module's prompt, skill, script or manifest that is there, widening none of its
  rights, offers For this work, a turn's that read text from outside too: after that yes the work's saves of the same
  instruction are made without asking. New `deck.auto_mode_set` (the owner alone, a fresh passkey to turn it on, for
  `hours` or until off) and `deck.auto_mode_get`: while auto mode is on, deck says yes once by itself to a request
  whose change stays in deck and has an undo (a save of a module's instruction widening no right, a turn's that read
  text from outside too, its revision keeping that mark), a line of Done without you with it; a way out of any turn,
  money, a right, a secret, a delete, a sign-in, a question and an enable still wait.
  Modules: nothing; a work that saves one instruction several times asks the owner once.
- 2026-12-10: a save of a manifest that adds a `url` of a button or a row, or changes one, fixed or an expression, is a
  widening as a new right is: For this work and auto mode never answer it, the owner does. A button that opens a site
  says its host beside its label, in a menu too; a row says it after its meta. A call auto mode would answer whose
  undo deck cannot make now waits for the owner.
  Modules: nothing; a save that adds a site asks the owner.
- 2026-12-10: `deck.assignment_set` of a project's agent turns, with no command, refuses a model on a subscription
  login the module does not declare in `rights` or the owner said no to, saying why, as it does for a command; one of
  the workspace still saves.
  Modules: propose a project's agent model on a login only once the module declares that login.
- 2026-12-10: `deck.triggers_list` gives a chain's head `then`, the titles of the commands that run after it in the
  agenda's order; a command after another has none.
  Modules: nothing; a screen may show a chain as one line by `then` instead of a row a step.
- 2026-12-10: `deck.models_list` gives each `work` its `accounts`, the names of the accounts of its chain in its
  order, each once, so an account shows what work uses it.
  Modules: nothing.
- 2026-12-10: `deck.models_list`'s `accounts` hold one account a login, a node's login (`claude-code@<node>`)
  included; an account's `group` is the CLI of its login (`claude-code`, `codex`), `agent`, `api`, or `service` (a
  connection whose models are none of text or agent), and its `logos` are the marks of the models it serves.
  Modules: a script or prompt that reads `group` `subscription`, `key` or `server` reads the new values.
- 2026-12-10: `deck.disk_list` (the owner's) reads what deck takes on its disk in bytes: rows `part` `base`,
  `snapshots`, `files`, `modules`, `runs`, `free`, then a row `module` a module with its `files`, `folder` and
  `caches`; `project` gives only that module's row. The folders are as of the daily walk.
  Modules: nothing.
- 2026-12-10: `deck.right_groups_list` takes `by: "module"`, a row a module (`project`, `title`, `icon`, `cover`,
  `given`, `unused`); `deck.right_revoke` answers `modules` and a `line` of what it revoked; the new read
  `deck.right_unused_list` lists what `right_revoke` with the same input takes. All three are the owner's.
  Modules: nothing.
- 2026-12-10: every account turns off and is removed alike: `deck.account_switch {name, off}` turns off or on a
  login of a CLI (the built-in one, an added one, one on a node such as `claude-code@Mac`), a key's connection or an
  ACP agent, each by its own name, and the work on it goes on to the next model of its chain (turning off the
  built-in login no longer turns off the logins added beside it); `deck.account_delete {name}` removes one: an added
  login with its sign-in, a key's connection with its models no work names, an owner's ACP agent; the built-in login
  is signed out, and it, a node's login and an agent deck ships stay off with no card, offered back in
  `models_list.adds` with `back`, until `account_switch` turns them on. `deck.connection_delete` now removes a
  connection's models with it and is refused only while a work names one. `deck.connection_set` and `deck.agent_set`
  take an optional `title`, the account's name for the owner; `deck.account_rename` renames a node's login too.
  Modules: nothing; a script that removed a connection's models one by one before `connection_delete` may leave
  that to it.
- 2026-12-10: a theme times the client's motion by the tokens `motion-quick`, `motion-base`, `motion-move`,
  `motion-spring` and `motion-loop` (durations) and `ease-out`, `ease-in-out` and `ease-spring` (easings); the
  durations `duration-press`, `duration-hover` (both `motion-quick`), `duration-chevron`, `duration-grow` (both
  `motion-base`), `duration-travel` (`motion-move`) and `duration-island-grow` (`motion-spring`) are gone: deck rewrote
  the stored themes, a theme with an old name is worn by its new one with a warning and refused on save. A token's
  value may be `linear(…)`.
  Modules: a theme a module ships names the motion tokens.
- 2026-12-10: `document_get` takes `after`, a line of text: it gives only the text after the last line holding it,
  with `from`, the number of its first line; when no line holds it, the whole text with a warning. The review reads
  this list after its lesson `review-changes-read` that way.
  Modules: nothing.
- 2026-12-10: the saves one marked work makes to the instructions of one enabled module wait as one request, its
  count and each diff under its details; the owner's one answer makes them all, and their yes "For this work" lets
  that work's later saves of that module's instructions go, not only the same one again. A save of another module
  still waits apart.
  Modules: nothing.
- 2026-12-10: deck hands the master's `on_error` an incident of type `runs_empty` when a command a `cron` trigger
  starts ended empty (`null`) 7 runs in a row, 3 when its schedule runs 24 times a day or more; once a streak, and a
  run with a result or an error ends it.
  Modules: a script whose source fails (a site that refuses, a page that changed) reports it as `{"error"}` with a
  non-zero exit, never as an empty result.
- 2026-12-10: the owner may give a module a daily budget, `setting_set` with the module and `budget_tokens` (every
  call of its models, a subscription's too) or `budget_usd` (its paid calls); none by default. Once either is spent
  that day (the workspace's `time_zone`), its new agent turns wait as a limit (`wait.on` `daily budget`) until the
  next midnight and go on in the same session; a script's or `model_call`'s call is refused with `model.limit`
  naming the end. The owner's `budget_add` adds one more for today; Today shows the module as paused.
  Modules: a script that calls models treats `model.limit` as a stop for the day, not a failure to retry.
- 2026-12-10: a right's `why` is a text of the manifest its `i18n` translates, as a title is: the owner reads it in
  the details of the right (`right_details_list`, the owner's), beside the sites, the data that may go out, the
  hosts reached, what a no stops and, for money, the cap, the spend and the models on its role. A network on `*`
  reads as "any site".
  Modules: translate each right's `why` in `i18n`.
- 2026-12-11: a `dialog` block takes `button: false`: it draws no button and opens only by its address, from a button
  that goes to its screen with `dialog` (and what it shows) in `params`; the params leave the address as it closes,
  and the screen under it is not read again. The catalog's `parts` of a confirmed button lists what the call acts on
  under the button's label, not what it "deletes for good".
  Modules: a dialog hidden by a `when` on a param only so that its button does not show takes `button: false` and
  drops that `when`.
- 2026-12-11: `money` on free and local models needs no answer of the owner: deck grants it by itself when a module
  is enabled, to each subject whose models are all free or local, and at a call that reaches only those; the Rights
  row says "free models only". A call that may reach a paid model on that subject still asks, and a no stays.
  Modules: nothing; `run_usd` matters only for paid models.
- 2026-12-11: the island's corners are one token, `island-radius` (the calm island's, a pill by default); the grown
  island and Today's sheet take theirs in proportion (26 to 18 px, at most a third of the width). `island-calm-radius`
  is `island-radius` now and `island-open` is gone: deck rewrote the stored themes, a theme with an old name is worn
  by the new one with a warning and refused on save.
  Modules: a theme a module ships sets `island-radius`, not `island-calm-radius` or `island-open`.
- 2026-12-11: a `filter` stands first among the blocks of a screen or of a tab, never in `side`: the filters there
  draw as one row of drop-downs, and a pick shows at once and reads again only the blocks after it. deck moved the
  side filters of stored modules to the top of their screens; a filter in `side` is read with a warning and refused
  on save, and one after another block is refused.
  Modules: put each filter first in the `blocks` of the screen or tab whose blocks read its param; `side` keeps
  buttons and small blocks.
- 2026-12-11: a list's `item` may have `logos`, an expression giving a list of words each naming a model, its maker
  or provider, such as the models an account serves; the client draws a row of their marks under the line, those it
  knows.
  Modules: nothing.
- 2026-12-11: a button with `chat: true` alone may carry `draft`, a text in English: its press opens a new topic of the
  chat with that text waiting in the input, not sent, so the owner adds words or attaches a picture first. A save no
  longer refuses such a button as repeating the button of Deki; a `draft` beside a command, a screen or a url is
  refused.
  Modules: a button that sends a fixed prompt by `deck.chat_send` the owner should finish first (a picture, details)
  becomes `{"chat": true, "draft": "<prompt>"}`.
- 2026-12-11: `document_get` with `after` gives the text after the first line holding it, not the last, and warns
  how many lines hold it when more than one does; keep a mark that occurs once, such as the whole first line of an
  entry.
  Modules: a prompt or script that reads a document by `after` with a line that repeats, such as a date or
  `Modules: nothing.`, keeps a whole line that occurs once instead.
- 2026-12-11: a tab of a `tabs` block on deck's own screens may carry `when`, an expression over `param` and `project`
  (`project.name`, `project.builtin`); where it does not hold, the tab is not shown and the first tab that is opens. It
  is `deck_only`: the format a model reads leaves it out, and a module's manifest with it is read with a warning and
  saved only without it. A module's settings gain a Memory tab, and the master's open on Deki's tab in place of General.
  Modules: nothing.
- 2026-12-11: a button of deck's own screens may carry `parts` with `confirm`: a read of deck the client calls with
  the button's params and lists before the yes, such as what "Revoke the unused" takes. It is `deck_only`: the format
  a model reads leaves it out, and a module's manifest with it is read with a warning and saved only without it; a
  module's screen never carries it to the client, and on deck's screens it names a read of deck or deck does not start.
  Modules: nothing.
- 2026-12-11: Schedule's Runs filters by module, command, model, state and the outcome of a call in drop-downs at the
  top of the tab; History and Calls of the gateway have no drop-downs of their own. A button to `deck/schedule` may give
  `outcome` beside `project`, `command`, `model` and `state`.
  Modules: nothing.
- 2026-12-11: `provider_switch` is gone; `deck.account_switch {name, off}` turns off or on any account, the
  built-in login of a CLI among them. deck rewrote the stored manifests that called it, `provider` as `name`, and an
  import of one is read the same way. `models_list.accounts` lost `removable`: every account is removed alike by
  `deck.account_delete`.
  Modules: a script or prompt that calls `provider_switch` calls `deck.account_switch` with `name`.
- 2026-12-11: `deck.theme_image_set` takes `theme` as optional: without one it sets the picture of the theme deck
  wears, as `deck.widget_layer_set` does. Settings → Look uploads the owner's own wallpaper by it.
  Modules: nothing.
- 2026-12-11: `deck.processes_list` `model` also takes an account: the name of a connection lists the runs that called
  its models, the name of an ACP agent the runs on the models it runs on.
  Modules: nothing.
- 2026-12-11: an action's `draft` is a fixed text on every screen, deck's own too, not an expression over data (`=`):
  a save refuses one, a stored one opens the topic empty; an account turned off takes no call of a model, by name or
  by role; a module past its daily budget is refused on free models too, with no ask of money.
  Modules: a `draft` that starts with `=` becomes a plain text; a script that names a connection the owner turned off
  calls its role (`@text`, ...) instead.
- 2026-12-12: a theme sets its shadows once, as one recipe per scheme (`shadow-color`, `shadow-offset`, `shadow-blur`,
  `shadow-spread`) and an `edge`, and deck draws levels 1 to 3 from it, read in a theme's CSS as `--shadow-1..3`;
  one `roundness` (0 to 2, 1 by default) scales every corner, read as `--corner-control`, `-inner`, `-block`,
  `-panel`, `-dialog` and `-pill`; the catalog holds the scales of spacing, controls, icons, type and weights. A
  custom block reads `--shadow-lg` too.
  Modules: nothing.
- 2026-12-12: a theme no longer sets `ring`, `shadow` or the shadows, corners and sizes of single surfaces and parts
  (`panel-`, `block-`, `tile-`, `dialog-`, `tabs-shadow` and `-radius`, `dock`, `chip`, `stat-icon`, `island-calm`,
  `island-grown`, `side-width`, `tile-min`, `tile-height`): deck raised the stored themes to `edge`, the shadow recipe
  and `roundness`, and its CSS to `--shadow-1..3` and `--corner-*`. A theme that still sets one is worn raised with a
  warning and refused on save. juce and the themes skill's examples are raised alike.
  Modules: nothing.
- 2026-12-12: every surface wears the edge and the shadow level of its kind (a block, a card and a widget 1, a panel
  2, a dialog and a menu 3) and its corner role; a theme's CSS reads the edge as `--ring` and the derived size of a part
  as `--size-<part>` (`--size-dock`, `--size-chip`, ...), and a stored CSS that read `var(--dock)` and the like is raised
  to them.
  Modules: nothing.
- 2026-12-12: a theme no longer sets `radius`: `roundness` is its one corner knob, and deck raised a stored `radius` to
  the roundness of its old corners (`0` 0, `xs` 0.4, `sm` 0.6, `lg` and `xl` 1.5); a theme's CSS that reads an old
  variable (`var(--panel-shadow)`, `var(--dock)`, ...) is worn raised with a warning and refused on save, as its old
  tokens are. A custom block's `--font-weight-*` and `--font-*-line-height` are deck's scales (medium 600, not 500),
  which a theme's CSS reads as `--weight-regular`, `-medium`, `-bold`, `--line-xs..xl` and `--heading-line-xs..xl`.
  Modules: a theme that sets `radius` sets `roundness` instead.
- 2026-12-12: a theme colours the tones of rows and chips by scheme with the tokens `tone-ok`, `tone-warn` and
  `tone-error` (deck's green, coral and red by default); a list's icon of a tone wears it on a soft tint of it. A
  theme's CSS reads the narrowest column of a list's cards and of a board's lanes as `--size-column`.
  Modules: nothing.
- 2026-12-12: the look of each device is deck's: `deck.look_list` gives the language of the workspace and the look of
  the device a call comes from (color scheme, accent, density, font size, mascot, animations), `deck.look_set`
  changes one part of it, and `deck.theme_use` from a device gives that device the theme's accent. Settings → Look and
  the pushes of Settings → Devices are deck's blocks; the block `appearance` is gone.
  Modules: nothing.
- 2026-12-12: `deck.theme_use` takes an optional `scheme` (light or dark) that it keeps as the calling device's color
  scheme, and gives the device the theme's accent only when the theme was not already in use; `deck.theme_get` takes
  the `scheme` a link previews a theme in, and then gives its button Use with it, on the theme in use too.
  Modules: nothing.
- 2026-12-12: `deck.layout_get` gives `hidden`, the name of the folder of the modules taken off the home
  (`deck:hidden`); a folder named More is an ordinary folder now, and the update moved the More folder of each stored
  layout to `deck:hidden`.
  Modules: nothing.
- 2026-12-12: a card of one cell on the desktop is 208×184 at every width from 48em, growing with the Look's font, as
  many columns as fit and the grid centred; below 48em the desktop has two columns. A theme's CSS reads the cell as
  `--size-tile-min` and `--size-tile-height`, now 208 and 184.
  Modules: nothing.
- 2026-12-12: a theme times an exit by the new easing token `ease-in` (`--deck-ease-in`, speeding up toward its end,
  `cubic-bezier(0.3, 0, 0.8, 0.15)` by default): the chat's close, the island's fold and a dialog's close; `ease-out`
  stays the easing of what comes or moves, now `cubic-bezier(0.32, 0.72, 0, 1)` by default. A stored theme that sets
  neither wears the defaults.
  Modules: nothing.
- 2026-12-12: a theme of roundness 0 writes its corners (`--corner-*`, `--deck-corner-*`) as `0px`, a length, not a
  bare `0`, so a theme's CSS can put them in `calc()`.
  Modules: nothing.
- 2026-12-12: the tones `tone-ok`, `tone-warn` and `tone-error` of a theme colour every toned part, not only a list's
  rows and chips: a tag, a stat's icon and change, a deadline chip and the tone of a turn or a work in the chat. A
  theme's CSS reads the cell of a `columns` node as `--size-cell` (240). `deck.theme_get` gives the sizes of text and
  headings from deck's type scale (`--font-heading-md-size` 1.25rem, `lg` 1.5rem, `xl` 2rem) and refuses a `scheme`
  other than light or dark. Each part of `deck.look_list` a device has not set has a button `keep` that keeps a
  value on that device; a device that cached its look before deck kept it gives it to deck once.
  Modules: nothing.
- 2026-12-14: `deck.feed_list` names a module by its title in `module` (Deki for the master), in `modules` beside
  `projects` and in each of `parts`; `deck.feed_mark_read` with `all` answers a `line` of what it read and closed.
  Modules: nothing.
- 2026-12-14: a block's `when` reads `project` as a tab's does (`project.name`, `project.builtin`) on a screen that
  shows no record.
  Modules: nothing.
- 2026-12-14: `deck.processes_list` and `deck.process_get` give `project_title`, the module as the owner reads it (its
  title, Deki for deck's own), and `deck.triggers_list` names deck's own `project_title` Deki too. A `filter` block
  takes `label`, a field of the items of its source whose value names an option, such as `project_title` beside
  `field: project`: the owner picks a module by its title and the param still takes its name.
  Modules: a screen whose filter offers ids may add `label` with the field of their titles.
- 2026-12-14: an account reads by one name everywhere: the CLI's own login is "Claude Code" or "Codex" and a service
  deck reaches by its own API is named by what it does ("Search the web", "Speech to text") until the owner renames
  it, in `deck.models_list` (`title`, `label`, `account`, `provider`) and the refusals. A model's `provider` is its
  account, no longer "subscriptions", and each of a work's `choice_groups` is `<account> · <free, subscription or
  paid>`. The work of the master names its module Deki (`project_title`, `places`, `serves`). `deck.spend_days_list`
  by provider gives the model as the owner reads it in `title`, and its `models` lines name models so.
  Modules: nothing.
- 2026-12-15: deck's texts call the master Deki: `deck.chat_send` is titled "Tell Deki", the descriptions of
  `deck.assignment_set`, `deck.model_set`, `deck.right_revoke` and the fields of pictures and tokens say Deki, and the
  note of an incident the master does not take says "Deki did not take it".
  Modules: nothing.
- 2026-12-15: `deck.disk_list` gives a module's row `records` and `documents`, the bytes its records (with the copies
  kept to undo them) and its documents (every revision) hold in the base, and its `size` counts them.
  Modules: nothing.
- 2026-12-15: a step after a run that did not start is deck's note in the owner's words, "<module's title> did not go
  on: <why>"; the process, the commands and the refusal are the note's `details` in `deck.feed_list`.
  Modules: nothing.
- 2026-12-15: the terms of keeping (`keep_*`) are the workspace's only: `setting_set` with `project` refuses a `keep_`
  setting and sets only a module's daily budgets (`budget_tokens`, `budget_usd`); `settings_list` with `project` lists
  only those. The update removed every module's own term (`keep_undo_days`, `keep_trigger_runs`, `keep_deleted_days`,
  `keep_topics_days`, `keep_runs_days`, `keep_transcripts_days`, `keep_caches_days` set for one module); what a module
  kept longer than the workspace's term goes at the next daily keep.
  Modules: a script or prompt that sets or reads a term of keeping for one module sets or reads the workspace's instead.
- 2026-12-15: a button with `input` and `options` whose `params` also give that input starts its pick from that value,
  such as the model in force, and sends only a different pick; a run that did not work has "Ask Deki about this run"
  under its log instead of the rework of its agent.
  Modules: a button that picks among options may give the current value in its `params` under the name of its `input`.
- 2026-12-15: `deck.health_list` gives a row of kind `project` and subject `run:<project>` for a module whose last
  finished run (not a trial) failed, by the module's title, error "Its last run failed" and the run's error as its
  text; no write holds it, so `deck.health_mark_seen` refuses it, and it goes once a run of the module is done.
  A read of `deck.health_list` follows the topic `processes`. A broken manifest keeps its subject `project:<project>`.
  Modules: nothing.
- 2026-12-15: a row of `deck.health_list` that is not ok gives `says`, what it means in the owner's words ("Share
  cannot run"), and `hint`, what to do; its `error` and `text` are the details. A module whose check fails gives a row of
  kind `project` and subject `checks:<project>`, read or not, as one whose last run failed does. `deck.menu_get`'s
  `errors` of a module and the state of `deck.projects_list` count its checks that fail now, read or not; a request of a
  call waiting for the owner closes as refused once the owner says no, not to ask again, to a right it needs.
  Modules: nothing.
- 2026-12-15: `deck.processes_list` takes `state: "failed"` for every failed run: failed, cut by a restart or done off
  its schema, trials and runs that lacked deck's tools too, which `deck.health_list` leaves out of a module failing.
  Modules: nothing.
- 2026-12-15: a button may name the verb `rename` (label "Rename", a pencil); on the card of an entity deck keeps (an
  account, a module, a theme, a token) alone, the buttons of the verbs `rename`, `turn_off`, `turn_on`, `remove`,
  `delete` and `revoke` stand first after its main button, in that order.
  Modules: a button labelled "Rename" may name `"verb": "rename"` instead; nothing else.
- 2026-12-15: `today_start_list` and the first line of `today_get` lead the setup one step at a time: `access` while no
  model works as an agent (its buttons "Connect a subscription" and "Add an API key", each opening Add an account; no
  "Connect <CLI>" any more), `setup` (a talk with Deki) until the owner wrote in a topic, then the new kind `module`
  (a first module, opening Today) until a module is set up.
  Modules: nothing.
- 2026-12-15: a filter block of deck's own screens may say `"more": true`: it waits under More beside the row of
  filters, and once set, from the address or under More, it stands in the row as a chip that clears it. A filter of a
  field the blocks after it show as tags offers its values as those tags read.
  Modules: nothing.
- 2026-12-15: Settings → Models is one place: the accounts, one card each, under the maker of their models (Claude,
  OpenAI, an aggregator's own name, Local, Services); an account's
  models open in `#/deck/settings?tab=Models&dialog=models&of=<account title>`; `sub=Accounts` and `sub=All models`
  are gone. In `deck.models_list` an account's `group` is that heading in the owner's words, no longer `claude-code`,
  `codex`, `agent`, `api` or `service`, and its new `harness` says what runs its work (its CLI, or the agents its
  models run in, each with its version or error); an ACP agent is no account of its own: it is said in the details of
  the account whose models run in it and offered where a model is added.
  Modules: a link to the models of an account opens `dialog=models`; nothing else.
- 2026-12-15: modules, themes and automation tokens are entity cards with rename, turn off and remove. New commands:
  `deck.project_rename` (a module's title, a new revision of its manifest), `deck.theme_rename` (a theme's title in
  every language, a new revision), `deck.theme_switch` (a theme turned off is not offered to wear and
  `deck.theme_use` refuses it; the theme in use and the shipped one stay on), `deck.token_rename` and
  `deck.token_switch` (a token turned off is refused as a revoked one is, until turned on). `deck.themes_list` gives
  each theme `off` and its `actions`; `deck.tokens_list` gives `off`.
  Modules: nothing.
- 2026-12-15: `deck.triggers_list` gives no `leads` and no `held`, and gives `project_icon`, the icon of the module;
  a chain's head says in `last_word`, `last_tone` and `last_process` the worst end of its chain's last run (a step
  that failed, did not start or waits for the owner, named by its title), and a run that failed keeps `last_tone`
  `error` after its failure is closed. Schedule draws no "What starts what".
  Modules: a screen whose diagram reads `leads` or `held` draws the chain from `then` instead.
- 2026-12-15: `deck.models_list` accounts give `models`, how many models each serves; `deck.themes_list` actions begin with Wear.
  Modules: nothing.
- 2026-12-15: `deck.assignment_set`'s `models` is a list of format `model`: a form draws it as the chain in order, a
  line each model to move up, down or out, and a picker to add one. deck's Fallbacks lists deck's works first.
  Modules: nothing.
- 2026-12-15: a module's Files are a tab of its settings, `settings?tab=Files&path=<folder>`, beside Memory; the
  screen `documents` deck added to every module is gone. A module's settings have the tab Schedule in place of "Runs
  by itself", no Keeping, and no Models while the module calls no model; a cover is uploaded from the module's card.
  Modules: a button that opens `screen: "documents"` opens `screen: "settings"` with `{"tab": "Files"}` instead.
- 2026-12-15: `connection_set` reads the new account's list of models, which checks its key, and answers a `line`
  with the verdict; `provider_check` of a key's connection reads that list again; a refused key is a health row of
  kind `key`; `model_choices_list` with a kind gives the `models` the account lists.
  Modules: nothing.
- 2026-12-15: `theme_save` takes `roundness` (0 to 2): given alone, without `text`, it changes only that factor of the
  saved theme, as a new revision; `text` is optional with it. A number field of deck's commands may carry `minimum` and
  `maximum`. Look's Corners slide the theme in use's roundness.
  Modules: nothing.
- 2026-12-15: `deck.processes_list` gives `run_now`, true of a run its trigger's Run now started beside the schedule;
  Runs says such a run is by Run now. An icon `deki` in a module's manifest is a warning on read and refused on save:
  it is Deki's face, only on deck's own screens. A chart of nothing but zeros and gaps is empty: out of sight
  unless it is the first block of its place.
  Modules: take out an icon `deki`; a chart need not hide its zeros by a `where` or a `when`.
- 2026-12-15: `model_set` without a `name` names a model in an agent `<connection>-<model>` in lowercase letters,
  digits and '-', at most 40, which a model in an agent takes; a model called alone keeps `<connection>/<model>`.
  Modules: nothing.
- 2026-12-15: `themes_list` gives each theme's `roundness`, 1 for a theme that sets none; Look's slider saves it by
  `theme_save`, and a theme's card has no Corners button.
  Modules: nothing.
- 2026-12-15: `deck.asks_list` gives `project_title`, the asking module's title, Deki for deck's own; a headline keeps
  the case of a module's command title. `deck.triggers_list` gives a step that did not start after its command's last
  run its state in Last (waits for you, you said no, did not start), and a head's Last ends with the time of the chain's
  last run. The kinds of work read in words in `deck.models_list` (Search the web, Speech to text, The look of cards).
  `deck.process_retry` runs again a failed run the owner closed; a module whose last run failed is failed in
  `deck.projects_list` though its failure was read. Runs has no journal of calls; each run's page keeps its own.
  Modules: nothing.
