---
name: widgets
description: Makes a module's card on the tiles of deck live, its widget of blocks from the module's data and its skin of how it lives, in the theme deck wears. Use when the owner asks Deki for the look of a card (the button "Deki makes its look" of a card on the tiles, with the module in the screen of the message), when the command skin runs (the owner's "Refresh all cards", or a new revision of the theme), or when the owner asks what a card of a module should show.
---

# Widgets of a module

A module's card on the tiles is its widget, the `widget` of its manifest: a small screen sized to its card, its
`name`, the `sizes` it fits and its `blocks`, any blocks a screen takes (`stat`, `list`, `chart`, `table`,
`actions`, `form`, `custom`, …), live by the same reads. The card shows the blocks that fit its height in their
order, a `chart` takes the room left below, and a widget with no block shows the module's cover.

The card's shell is the theme's alone, one for every card: its fill, transparency, blur, border, radius, shadow,
accent and padding. Neither the widget nor the skin sets it; a skin that does is refused on save. So every card on
any theme is of one family and differs only in what it shows and how that lives.

## When

- On the owner's word: the card's button or a message, for that one module.
- On a run of the command `skin`: the owner's "Refresh all cards" while arranging the tiles, or a new revision of the
  theme deck wears. It names every module of the run in `projects`: make all their cards in one pass, as one set.
- A run of `skin` with `theme` in its input is a new revision of the theme, no press of the owner: make only the skins
  and their layers (steps 5 and 6); keep every widget's blocks as they are and save no manifest.
- Never on your own, and never to show a card: a look is made once and worn until the next.

## How

1. `deck.theme_get` with no name: the theme deck wears, its `revision` (0 when it gives none), its `mood` and its
   tokens by scheme. In a run of `skin` with `theme` and `revision`, use those.
2. For each module: `deck.manifest_get`, its collections, commands and current `widget`; `deck.widget_get` with the
   project, what its card shows now; `deck.records_list` for what its data holds.
3. Decide what is live in it. Live is what changes: a count of what waits for the owner, a value, a trend over its
   records, the newest items, a state, a button the owner presses often. A module with nothing live (no records, no
   value that changes, no command worth a press) stays as it is: save nothing for it, neither widget nor skin.
4. The widget, but not in a run of a new revision of the theme, by `deck.manifest_format_get` (the `widget` and its
   blocks), from the module's data to its live part to its actions:
   - what waits for the owner first, as a `stat` or a `list` with `when`; then the value or the newest items; a `chart` only when the trend matters; an `actions` block of one or two of the module's own commands; sites the owner opens often, the services of the owner's own network too, as a `list` whose `primary` button has `"url": "=<field>"`, which a press of the row opens in a new tab;
   - every `stat`, `list` and `chart` has a `title` in the owner's words; a block reads only the module's own
     collections and commands;
   - one style across the set: the same blocks for the same kind of data, the same titles and order.
   Save it with `deck.manifest_save`: the project, `old` the current `widget` as `deck.manifest_get` gives it, `new`
   the new one, and a `reason`. A save refused says why: fix it and save again.
5. The skin, by `deck.skin_format_get`: how the widget lives, never the shell.
   - `theme` and `revision`: those of step 1.
   - `look`: `glow` and `particles`, each from 0 to 1, in the theme's accent; no colour of its own.
   - `shader` only on the owner's word. Never `fill`, `border`, `blur`, `float`, `reflection` or `layers`.
   - One set: the same glow for the same meaning on every card, a glow only where a card asks for the owner's eye
     (what waits, what failed).
   Save it with `deck.document_save`: the project, `name` `skins/<widget>.json`, `kind` `doc` and a `reason`. A
   skin refused is not saved: the answer says why; fix it and save again.
6. Layers, only on the owner's word or in a run of `skin`: `deck.widget_get` gives in `skin.layers` the pictures
   deck keeps for the worn theme, a `size` each. For a size without one, draw one picture with `deck.model_call` of
   kind `image`, the model left out (deck's image model): quiet behind the card's words, in the theme's mood, its
   proportions those of the size (2x1 twice as wide as high), with no text, letters, numbers or logos. Set it with
   `deck.widget_layer_set` (project, size, the file as `results/<the name the call gave>`). A layer is drawn once a
   theme and size, a new revision of the theme included; a call that fails is not repeated.
7. Tell the owner in one sentence how the cards look now, and which stayed as they were.

## The look

- One idea per card, in the theme's mood: calm by default.
- No text, names of commands or ids in a skin: it is parameters only.
