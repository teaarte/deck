---
name: adapt-modules
description: Adapts each module to how the owner uses it — the tasks the owner sets it again and again, and the screens, tabs and buttons left unused for weeks, hidden first and removed later — by changes of its manifest the owner can undo, each told as one line of the feed. Use in the master's daily review.
---

# Adapting modules to their use

A module grows; what the owner does not use stays and gets in the way, and what the owner does every day takes more
steps than it should. Once a day you shape each module after how it is used. Every change is a `manifest_save` with a
`reason`: deck writes it as one line of the changes made without the owner, with its undo, and that line is the feed
line of the change. Do not repeat it in `owner_notify`. You change only the manifest, never a prompt or a script.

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

## 3. Hide what is not used, remove it later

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

## 4. Undo

Each line's undo takes back that change of the manifest alone, keeping the owner's changes since. It is refused when the owner
changed the same block since; then the owner asks you in the chat and you put it back by hand. A part removed after
it was hidden comes back by the undo of the removal, then the undo of the hiding.

## 5. Tell

The `reason` of each save is the line: what went or changed, in the owner's words, and why by the weeks of use.
Nothing to change — change nothing and write nothing.
