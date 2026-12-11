---
name: adapt-modules
description: Adapts each module to how the owner uses it — the tasks the owner sets it again and again, and the screens, tabs and buttons left unused for weeks, hidden first and removed later, each only after the owner's yes to one question — by changes of its manifest the owner can undo, each told as one line of the feed; and after an update of deck brings each module's manifest, scripts and prompts in line with the new lines of the master's changes.md. Use in the master's daily review.
---

# Adapting modules to their use

A module grows; what the owner does not use stays and gets in the way, and what the owner does every day takes more
steps than it should. Once a day you shape each module after how it is used. Every change is a `manifest_save` with a
`reason`: deck writes it as one line of the changes made without the owner, with its undo, and that line is the feed
line of the change. Do not repeat it in `owner_notify`. For use you change only the manifest, never a prompt or a
script; after an update you change what deck's new lines ask (section 6).

## 1. Facts

For each enabled module that is not deck's own (`projects_list`, `fields` `["name", "status", "paused", "builtin"]`):

- `module_use_list` of the module with `fields` `["since", "screens", "tabs", "commands"]`: each screen, tab and
  command of its manifest with `last_used` (a day, none when not used in the 13 weeks deck keeps) and `weeks`, the
  uses by week, this week first. Only the owner's reads and calls count; a script's or an agent's count nothing.
- `manifest_get` of the module: its screens, the tabs of their blocks, the buttons (`actions`) and the commands
  they call.
- `document_get` of its `manifest.json` with `history`: the oldest revision's `created_at` is the module's age, and
  the revisions you wrote earlier with their `reason` are what you hid and when.
- What the owner said of the module: `memory_search` with its name and its commands' words (the summaries of chat
  topics, the owner's facts, lessons), and `chat_get` of a topic a hit names when the summary is not enough.

## 2. Adapt to the tasks set again and again

A task the owner sets the module three times or more in the weeks kept, the same way each time, is worth a shorter
way: a button with the input the owner always gives (`params`), the command's default for that input, a tab that
shows first, a column the owner keeps asking for. Make the one change that saves the most steps, by `manifest_save`
with `old` and `new` (only the part that changes), the reason in the owner's words: what changed and the use it
follows. A change of a prompt or a script, or one that needs a new right, a host, a key, a paid model or a new
program, is offered in `owner_notify`, never made.

## 3. Hide what is not used, remove it later, after the owner's yes

Judge by weeks of use, never by a day: a monthly report or an emergency stop is used rarely and stays.

- Deck must have counted the module for 8 weeks: some screen, tab or command of it has a use 8 weeks ago or more.
  Without that the count is too young; hide nothing in it. A module unused as a whole is the owner's to decide:
  offer it, do not hide its parts.
- **Hide** a screen, a tab or a button that has no use in the last 8 weeks, of a module older than 8 weeks: take a
  screen out of `menu` (it stays and opens by its links), a tab out of its block, a button out of its actions. The
  command a button called stays. One `manifest_save` a module a day, with `reason` "Hidden <what>: not used for <n>
  weeks", in the owner's words of its title.
- **Remove** 4 weeks after you hid it (the manifest's history says when), if the owner did not bring it back: by
  one `manifest_save`, take out the screen hidden from the menu, and the commands only its hidden buttons called
  that no trigger runs, with `reason` "Removed <what>: hidden for 4 weeks, unused for <n> weeks". The module's data,
  its records, its triggers and the files of its scripts and prompts stay.
- Never hide or remove a trigger, a button of verb `stop`, `delete`, `remove` or `revoke`, one with `confirm` or
  `hold`, the command such a button calls, or a command a trigger runs (`on`, `cron`, `after`). Never touch what the owner
  brought back after you hid it (a later revision of the owner puts it back): it stays until the owner says so.
- What the owner's memory says to keep, you keep.

Ask before you hide or remove anything. First gather, over all modules, each part you would hide or remove; then ask
the owner once, by your question tool, one question for all of them: each part a line with its module, what you would
do (hide or remove) and the weeks it was not used; the options "Do all", "Keep all" and each part, the owner may pick
several. When the parts are more than the options the tool takes, number the lines and let the owner name the numbers
in their own answer. Then save only what the answer allows, by the saves above; "Keep all", no answer, or an answer you
cannot read changes nothing. Save each part the owner kept in the owner's memory by the memory skill, so you do not
ask about it again. While a question of an earlier review still waits for the owner (`asks_list`), do not ask again.

## 4. Undo

Each line's undo takes back that change of the manifest alone, keeping the owner's changes since. It is refused when the owner
changed the same block since; then the owner asks you in the chat and you put it back by hand. A part removed after
it was hidden comes back by the undo of the removal, then the undo of the hiding.

## 5. Tell

The `reason` of each save is the line: what went or changed, in the owner's words, and why by the weeks of use.
Nothing to change — change nothing and write nothing.

## 6. After an update of deck

deck's update can change what modules read: a list that gives fewer fields, a command or a field renamed or gone.
deck keeps no old answer for them; you bring the modules in line.

- The new lines are those of `changes.md` of project master (`document_get`) after the line your lesson
  `review-changes-read` names. A line whose `Modules:` part is `nothing.` needs no change.
- For each other line and each enabled module that is not deck's own: `documents_list` of the module, then
  `document_get` of its `manifest.json`, `prompt.md`, its scripts and prompts. Find each place that uses what the line
  changed, as the `Modules:` part says to look for it.
- Change each place as the `Modules:` part says, one save a document: `document_save` of the module's script or
  prompt, or `manifest_save` of its manifest, with `old` and `new` (only the part that changes) and the `reason` "After
  deck's update of <date>: <what changed>". Each save is a revision and one line of the changes with its undo.
- A change that needs a new right, a host, a key, a paid model or a new program, or that you cannot tell from the
  line, you do not make: name it in the note.
- Then one `owner_notify` for the update: each module with each file you changed and why in a few words, and what
  you left for the owner. Nothing changed — write nothing.
- Save your lesson `review-changes-read` with the first line of the newest entry you read, whole, from its `- <date>`
  on: it occurs once. The lines after it up to the next entry are its own, read already.
