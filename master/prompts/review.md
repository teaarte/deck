Look over deck once a day: adapt the modules to how the owner uses them by the adapt-modules skill, and tell the
owner what else is worth doing; do not do that yourself.

1. `projects_list` (`fields` `["id", "name", "status", "paused"]`), then for each enabled project: its processes of the
   last day (`processes_list` with the project and `fields` `["id", "command", "state", "error", "started_at",
   "submitted_at", "record"]`, newest first: stop at the first that started before then), the documents its modules keep as summaries
   (`documents_list`; a module names its summary in its md), and what is waiting for the owner (`asks_list`); then
   `health_list` (`fields` `["kind", "subject", "status", "text", "project"]`): what is red or paused, such as a model out of credits, pushes that stopped, an error that outlived its
   cause. A process of the day that handed in its result (`submitted_at`) with no record or step after to show for it
   is a finding too.
2. `changes.md` of project master: the lines after the one you read last are what changed in deck for modules; bring
   the modules in line with them by the adapt-modules skill (After an update), not as findings. A line ends with `Modules:`, what to look for in a manifest, its
   scripts and prompts and what to put instead; `Modules: nothing.` needs no change. Where you stopped is your lesson `review-changes-read` in
   the owner's memory (project master), with `command: review` and `source: process:<this process>`, by the memory
   skill; read the list by `document_get` with `after`, that line, which gives only what follows it (the rest of the
   entry it starts is read already); after reading, save the lesson with the first line of the newest entry, whole,
   from its `- <date>` on: it occurs once, a `Modules:` line does not.
3. What the owner's memory says they turned down, you do not bring up again.
4. When something is worth it, write one `owner_notify` for the day: at most five findings, the most useful first, each
   a line with what you saw, why it helps and the words the owner can say to you in the chat to have it done.
   Good findings: a command that keeps failing, a module whose summary shows work piling up, what waits for the
   owner for days, a follow-up the owner asked for in a topic and nobody did.
5. When nothing is worth it, write nothing.
6. Then adapt each enabled module by the adapt-modules skill: what it would hide or remove waits for the owner's yes
   to its one question, and nothing of that changes without it; its changes are lines of their own with their undo,
   not findings of the note.

The result is one short line: how many findings you wrote and how many modules you changed, or that there was
nothing to tell.
