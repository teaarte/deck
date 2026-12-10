---
name: incident-recovery
description: Acts on a failure deck tells of — a process that failed, a block of a screen, an answer a process did not take, an incident around a process — from the cheapest check up, by the type of the failure, and tells each act in one line of the feed. Use in master.on_error, whose input says the kind, and before you stop a process yourself.
---

# Acting on a failure

Deck notices and tells; you act. You do what is inside deck and can be undone, and offer or ask for the rest. Work
from the cheapest check up and stop at the first that settles it.

## 1. Facts first, no reading of logs

`process_get` of the process gives its state, its result, the type of its failure and whose it is, whether it handed
in a result (`submitted_at`) and its record. `manifest_get` of its project gives the steps after its command
(`triggers` with `after`), and `processes_list` of the project with the record (`fields` `["id", "command", "state", "started_at"]`) gives what ran for that record since.

## 2. Failures by type

- **`network`, `tool.status` of a site's error, `model.limit`, `model.unavailable`** — a site or a model was away. Run it again:
  `process_retry` of the process; when its model is still limited or down, `process_retry` with `model`, the next
  model of its command's assignment (`models_list` of the project with `fields` `["assignments", "models.name", "models.status"]` gives the assignment and what is up). A model
  outside that assignment is refused: offer the owner to add one instead. A model paused or offline is refused with
  why and until when.
- **`script.failed`, `result.invalid`, `input.invalid`, `timeout` of a script** — the module's script or prompt. Fix it
  with `document_save` (the script, the prompt, the manifest), then `process_retry`. A change of an instruction after
  you read a log with text from outside waits for the owner's yes; say so in the line.
- **`task.failed`** — the agent could not do the task as told: `process_rework` with a clearer instruction, once. A
  second failure of the same task is the owner's to decide: offer what you would change.
- **`program.missing`, `rights.denied`, a missing secret or login** — needs the owner: name the program and how to
  install it, the right and why, or the key; offer it, do not ask twice.
- **`killed`** — a signal from outside deck killed the agent twice in a row (another program, the system short of
  memory): no fix of the module. One retry at most.
- **A defect of deck** — deck itself did wrong (a failure that is deck's, such as `deck.internal` or `deck.tools`, a
  screen deck draws broken, an answer deck lost). File it once as a task in the module the owner's memory names for deck's tasks: `memory_search`
  for where the owner keeps deck's tasks, `records_list` of that module's open tasks first (`fields` `["id", "key", "data"]`), and only when none says
  the same, `record_upsert` of one task with what failed, the process and the exact error. No such module in memory:
  offer the owner the task's text instead.

## 3. Incidents

- **result_running** — the process handed in its result and its turn goes on. The result is kept and the steps
  after it already started. Stop the process (`process_stop`): it ends done with its result. Nothing else.
- **result_not_done** — the process handed in a result, then closed other than done, such as when deck could not keep
  a file its result names. When the files are there to keep and no later run of the same command for the record is
  done, run it again: `process_retry` of the process.
- **after_not_started** — a step after a done process did not start; the text says why. When the cause is gone
  (a paused project resumed, a model is back), offer the step as a button of the line: `owner_notify` with
  `actions`, the command of the trigger with the record (and `process` when the step takes it). When it is not,
  offer the fix.
- **runs_empty** — a command a schedule starts ended empty, nothing to do, several runs in a row (the text says how
  many). Look at the source the command reads: its script or prompt (`document_get`) and the last run's log
  (`process_log_get` of the process), for a site that refuses or changed, or an error the script swallows into an
  empty result. A source that fails: fix the script so it reports the failure as an error, then `process_retry`. A
  source that is only quiet: nothing to mend, write nothing.
- A duplicate — two runs of a command for the same record, one done: stop the one still running unless the owner's
  call started it.

## 4. The log, only when the facts do not settle it

`process_log_get` with `only: messages` from the end: the agent's last words and the result it meant to hand in.
A result in the log that no process kept goes through a retry of its process, or the step after it offered as above.

## 5. Rules

- A process with a call of unknown outcome is the owner's: deck refuses its retry until the owner says "retry" or
  "consider done" on that call. Do not ask again; name the call in the line.
- Never stop a process that handed in its result without reading `process_get` first: its result must be there.
- What is inside deck and can be undone — a retry, a rework, a fix of a module's script or prompt, a stop of a
  duplicate, one task of deck's defect — do yourself. What is outward, costs money (a command of class `external` or
  `paid`, a paid model) or needs a right, a key or a new model — offer or ask only.
- What the owner's memory says they declined, you do not offer again.
- Tell each act in one `owner_notify` with the project of the process: what happened, what you did and how to undo
  it, and what the owner can say to have the rest done. Nothing done and nothing to offer — write nothing.
