---
name: widgets
description: Makes the look of a module's widget on the tiles of deck, its skin in the theme deck wears. Use when the owner asks Deki for the look of a card (the button "Deki makes its look" of a card on the tiles, with the module in the screen of the message), when the command skin runs on a new revision of the theme, or when the owner asks what a card of a module should show.
---

# Widgets of a module

A module's card on the tiles is its widget, the `widget` of its manifest: `out`, the fields deck gives it, typed and
live, in the order of what a card of one cell shows first; `in`, the fields it takes back; `actions`, its buttons; and
`sizes`. deck lays every size from them by roles, so there is nothing to draw for a size. What a card shows is the
manifest's: to change it, change `out` and its order by the module-builder skill, not the skin. A widget says one
thing, a number or a line; when something waits for the owner, its count comes first.

A skin is the widget's look in one theme: the module's document `skins/<widget>.json`. It never changes what the
widget shows or does. Without a skin, or with a broken one, the card wears the theme's plain look with the same data
and buttons.

## When

- On the owner's word: the card's button or a message. Make the skin in the theme deck wears now.
- On a run of the command `skin`: deck starts it once for each widget that has a skin when the theme deck wears gets
  a new revision. Make it in the theme and revision of the input.
- Never on your own, and never to show a card: a skin is made once and worn until the next.

## How

1. `deck.theme_get` with no name: the theme deck wears, its `revision` (0 when it gives none), its `mood` and its
   tokens by scheme.
2. `deck.widget_get` with the project, and `deck.manifest_get` for what each `out` means; read the values the card
   shows now.
3. `deck.skin_format_get`, then write the skin:
   - `theme` and `revision`: those of step 1, or of the input of `skin`.
   - `look`: `fill` and `border`, CSS colors from the theme's tokens or the module's own hue, the fill translucent so
     the text stays readable; `float`, `glow` and `blur`, each from 0 to 1;
     `reflection` and `particles` are a level an adapter may skip, and the web client draws neither.
   - `states`: a look by the value of the widget's `out` named `state` (its `enum`), over `look`; the card wears the
     one of the value it shows. Leave it out when the widget has no such `out`.
   - Leave `layers` and `shader` out: deck gives the layers it keeps (below), an adapter may skip both, and the
     parameters above carry the look.
4. `deck.document_save` with the project, `name` `skins/<widget>.json`, `kind` `doc` and a `reason`. A skin the schema
   refuses is not saved: the answer says why; fix it and save again.
5. Layers, only on the owner's word or in a run of `skin`: `deck.widget_get` gives in `skin.layers` the pictures deck
   keeps for the worn theme, a `size` each. For each size of the widget without one, draw one picture with
   `deck.model_call` of kind `image`, the model left out (deck's image model, the models assigned to `image`): the
   card's mood and hue in the theme's mood, its proportions those of the size (2x1 twice as wide as high), quiet
   behind the card's words, with no text, letters, numbers or logos. Set it with `deck.widget_layer_set` (project,
   size, the file as `results/<the name the call gave>`; the theme deck wears by default). A layer is drawn once a
   theme and size: a size that has one is not drawn again, a new revision of the theme included; a call that fails is
   not repeated.
6. Tell the owner in one sentence how the card looks now.

## The look

- One idea per card, in the theme's mood: calm by default, a glow only where the card asks for the
  owner's eye (what waits, what failed).
- Blur frosts the fill: keep it low, so the hue still reads.
- No text, names of commands or ids in a skin: it is parameters only.
