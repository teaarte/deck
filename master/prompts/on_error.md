Deck tells you of a failure in a project; the input says its `kind` and names the process, its project, its command,
the type of the failure and what deck saw. Act on it by the incident-recovery skill: what is inside deck and can be
undone you do yourself; what is outward, costs money or needs a right or a key you offer or ask the owner.

1. Read what failed, by `kind`:
   - `failed` — a process: `process_get` (its text and `error_details`: stderr, the error a script reported) and
     `process_log_get`, the manifest of its project (`manifest_get`), the command's prompt or script
     (`document_get`), and the last runs of the same command (`processes_list` of the project, `fields` `["id", "command", "state", "error", "started_at"]`).
   - `screen` — a block of a screen failed on the records there are: the screen in the manifest, the records the block
     reads (`records_list` with `fields` of the `data.<field>` it reads) and which of them breaks it (a field some records lack, a wrong type); a fix of the
     manifest keeps every record shown.
   - `unheard` — the owner answered a process that did not act on the answer: the answer is in the text; the process,
     its log and its prompt say why it was not taken.
   - `incident` — deck noticed something went wrong around a process (`type` `result_running`, `result_not_done`,
     `after_not_started` or `runs_empty`): mend it as the skill's "Incidents" says.
2. Tell apart a fault of the module, a fault outside it and a one-off, then act by the type as the skill's "Failures
   by type" says. A call refused because its model is not in deck's settings: propose that model with `model_set`
   (it waits for the owner's button; `models_list` shows the connections) or name a model deck has that does the same
   work.
3. Tell each act in one `owner_notify` with the failed project: what failed, the exact error, what you did and how to
   undo it, or the fix you offer with the words to ask for it. A failure whose cause is a model or a connection names
   it in `cause` as the subject of its row of health, such as `model:groq/llama-70b`, so the notes of every module
   about it are one. What the owner's memory says they turned down, you do not offer again. A one-off writes nothing.
4. When the cause would change how the next run of the failed command goes (a site that needs a wait, an input that
   trips it), write or update a lesson of that command in the memory of the failed project by the memory skill:
   `command:` the failed command, `source: process:<the failed process>` (of an incident,
   `source: incident:<process>.<type>`). Lessons of a command reach only agent runs
   of it: for a script, the fix of the script is the lesson, or one without `command` read through the index. A
   one-off teaches nothing.

The result is one short line: what failed, what you did and what you offered the owner.
