---
name: mascot
description: Renames the mascot (Deki by default, the name the master is shown by), makes it a new look the owner asks for — one picture by deck's image model, a frame of each state as an edit of that picture, each frame checked to show the same character — or makes it today's Deki again. Use when the owner asks to rename the mascot, to give it another look (a bat, a cube with a lamp and an eye), or to have Deki back.
---

# The mascot

The mascot is a setting of its own: `deck.mascot_get` gives its `name` and, once set, the frame of each of its six
states. The client plays them: `idle` (nothing to do), `thinking` (a turn reads and thinks), `working` (a turn or a
process does the work), `waiting` (something waits for the owner), `done` (a work ended well), `error` (a work
failed). `deck.mascot_set` takes a `name`, the six frames, or both in one call; `reset: true` alone gives today's Deki
back, its name and look.

- A new name only: `deck.mascot_set` with `name`. No model is called.
- Deki back: `deck.mascot_set` with `reset: true` and nothing else.
- A new look: the steps below, then one `deck.mascot_set` with the six frames and the new name when the owner gave one.

## A new look

A look is seven pictures of an image model, and each costs money unless the model is free. Make them only on the
owner's word in this topic, once: never in a loop, never again by yourself after a call failed.

1. The model. The one the owner names, else the models assigned to image: leave `model` out of the first call. When
   it is not free (`deck.models_list` with `fields` `["models.name", "models.kind", "models.free", "models.price"]`),
   tell the owner it makes seven pictures and what one costs, and wait for their yes.
2. The base. One `deck.model_call` of `kind` `image`: the character the owner described, whole, in the middle of a
   square picture, on a plain light background, no text, a simple shape that reads small. Ask for a square in the
   prompt and, as the model takes it, in `options` (`size` `1024x1024` on an images API, `image_config`
   `{"aspect_ratio": "1:1"}` on a chat one). Its answer gives `file` and `model`: the base is `results/<file>`.
3. Look at the base yourself: read the file the call kept in your results folder. Not the character the owner asked
   for: say what is wrong and ask before a second try.
4. The frames. For each of the six states one `deck.model_call` of `kind` `image` with `model` the `model` the base
   answered and `file` the base (`results/<file>`): the same character, same colors, size, background and framing,
   only its pose and face showing the state. Nothing else changes, so the six stay one picture type and one size.
5. Check each frame against the base: you see pictures, so read each file and compare. One character in all six,
   the state readable, no text, nothing cut off. A frame that fails: tell the owner which and why, and redo it only
   on their word. You cannot see pictures: say so and do not set the frames.
6. `deck.mascot_set` with `idle`, `thinking`, `working`, `waiting`, `done`, `error` (each `results/<its file>`) and
   `name` when the owner gave one. It refuses a frame of another type or size, one that is not square or past 2 MB:
   tell the owner what it said; a smaller picture or another picture type in `options` is the next try, on their word.
7. Tell the owner the mascot is set and how to have Deki back: ask for it in the chat.
