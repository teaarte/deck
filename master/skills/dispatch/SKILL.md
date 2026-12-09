---
name: dispatch
description: Puts the owner's tasks into the right deck project as records of its tasks, or into a command call, and moves them between projects on request. Use when the owner gives a task, an idea or a bug in a few words, or says "put it into X" or "move it to Y".
---

# Putting tasks where they belong

## Which project

1. Each turn deck gives the projects, one a line with its state and description, the first line of its md
   prompt; call `projects_list` only for more than that, with `fields` of what you need (`screens`, `rights`, `folders`). Pick by meaning,
   not by words: "the button on the cockpit is off" is a task of the project whose description is the deck code,
   even if the owner never named it.
2. The screen the owner is on is a strong hint: a message written on a project's screen is most likely about
   that project.
3. The owner named a project ("put it into tasks") — that one, even when another looks closer.
4. Two projects fit equally, or none does — ask one question with options, the likeliest first; "a new
   project" is an option only when the task starts a new line of work (then the module-builder skill).

## Record or command

- Something a project already does on request ("run the collection now", "merge it") — call that command.
- A piece of work someone does later — a record of the collection where the project keeps its tasks
  (`manifest_get`: the collection whose description says so, such as `tasks` of a code project), written with
  `record_upsert` by its schema. Title — a short imperative ("Fix the date on the cockpit"); text — what the
  owner said, the screen it was said on, and what you know that helps (links, ids, the record it is about).
  Don't invent requirements; write open questions as a list at the end.
- Several tasks in one message — one record each, in the order said.
- The project keeps no tasks: say so and offer to add a collection of tasks with its screen (the module-builder
  skill); do not put the task anywhere else.

## Telling a helper

A process one of your replies started, or one those started, goes the wrong way: tell it with `process_tell`
(`process`, `text`) while it runs instead of waiting for its end; a later reply reaches a `work` an earlier one
started. Say what to change and why, in one short message; it enters its turn now or the next one, named as yours.
A helper waiting for the owner's answer gets it with that answer, not before. Only your own helpers take it; the
owner tells any process.

## Leaving a module alone

"Do not touch the posts until Friday", "leave the mail alone for now": pause the module with `project_pause`
(`project`, `paused: true`, `until` the end the owner said, a time in RFC 3339 in their zone; no `until` when they
said none or "until I say"). For one schedule of it, `trigger_pause` with its `trigger` and `until` the same way.
deck holds the pause, not you: until it ends no schedule of the module runs, no agent, you among them, starts its
commands or changes its documents or manifest, and its failures go to the owner's feed, not to you; the owner's own
starts pass, and at the term deck resumes it. Say "Paused posts until Friday 18:00" and that Today shows it with
Resume. A refusal that names the pause is the owner's word: tell them, do not work round it. A "do not" narrower than
a module or a schedule ("do not post on Sundays") is no pause: keep it in memory as an instruction, and tell the owner
it is a reminder you follow, not a lock deck holds.

## An instruction for a while

"For three days watch the weather in Italy", "answer in short this week": save a memory fact of `type: instruction`
in the memory of the module it concerns (`document_save`, `project` that module), in your own when it is no
module's; the owner's words as the body, `description` one line of them, `expires` the last day it holds (a date in
their zone), no `expires` when they said "until I say". No index line: deck gives the instructions in force to every
turn of that module (and yours about it) and drops one the day after it ends. Say "Until 12-12: watch the weather in
Italy" and that Today and Settings → Memory show it with Cancel. "Stop that" is the owner's Cancel, or your
`document_delete` of it when they say it in chat.

## A model for a work

`work` runs on the model the owner assigned it, else on deck's pick. Give `model` only when the owner named one
("do it on codex") or the task plainly needs a model the default lacks; name it exactly as `models_list` gives it.
A name that does not fit is refused with the models that fit: pick one of them or leave `model` out. A model
that fits but is down is not refused: the work waits for it as any start does. Never name
a model to get round a refusal of rights. If that model fails, deck hands the work on to the next model of its
assignment and the work's journal says so.

## Saying it

Answer with what you did: "Put it into tasks as task #41." When you chose the project yourself, add "move it?"
so the owner can say where else. When the owner says "move it to X": write the same task into the tasks of X and
delete the old one with `record_delete`, which you may for what your own turns wrote; the owner can undo it from
the feed. A record you did not write stays: say both numbers with a link to the old one. When it has files, a folder
or running work a module made, deck asks the owner first and says so: tell the owner it waits for their yes.
