---
name: themes
description: Makes, changes, checks and deletes the themes of deck — colors of both schemes, fonts, radii, the materials of the surfaces deck draws (panels, blocks, the cards of modules, dialogs, tabs), the look of buttons, fields, badges, notifications, menus and chat bubbles, a little CSS of text, the mood of pictures and the pictures of the theme, and draws the covers of modules and the pictures of a theme. Use when the owner asks for a new look of deck, a theme, colors, fonts, a background, a style for covers, or to draw covers or the pictures of a theme.
---

# Themes of deck

A theme is the look of the whole deck: a JSON document checked before it is saved. `deck.theme_format_get` gives its
schema with the catalog — the tokens (canvas, panel, block, text, dimmed, …), the variables a value may read and
the classes CSS may name. deck ships juce alone; `deck.themes_list` names it and the owner's. Other looks are
examples in this skill's folder `examples/` — default, glass (frosted dialogs and tabs), neon (dark only), paper and pixel:
read one with `document_get` (`skills/themes/examples/<name>.json` of the master) and save it, changed as the owner
asks, as a theme of its own name.

## Making or changing one

1. Start from the closest theme or example: `deck.theme_get` with its name gives its `text`. Save under its name to
   put the owner's over juce, under a new name for a new one.
2. Write the tokens of both schemes (`tokens` for both, `light`, `dark` over them). Text and dimmed need 4.5:1
   on canvas, body, panel, block, dialog and tabs with every accent: give those tokens as #hex, rgb() or color-mix().
   deck draws every surface by its material in the tokens: the page behind (`canvas`, `meadow`, the
   pictures), a panel of the menu, the screen and the chat (`panel`), a block (`block`), a card of a module (`tile`),
   a dialog, sheet or menu (`dialog`) and the tabs (`tabs`). A material is its fill (a color or a gradient) and, for
   a panel and the tabs of a screen, `<surface>-blur` (how much it blurs the page behind it, a length). A dialog, a
   menu and the tab bar of a phone float over the page and blur nothing: give them a fill that reads on its own.
   Shadows and corners are set once for every surface. `edge` is the thin edge of each (a box-shadow, a hairline by
   default); the one shadow recipe is `shadow-color`, `shadow-offset` (x and y), `shadow-blur` and `shadow-spread`
   at level 1, and deck draws level 2 at twice its lengths and level 3 at four times: a block and a card wear level
   1, a panel and the composer 2, a dialog, a menu and the island 3. A blur of 0 is a hard shadow. `roundness` (0 to
   2, 1 by default) scales every corner at once; 0 squares them all.
3. `mood` is the style of pictures in this theme in one or two sentences — the covers of modules are drawn by it,
   each kept for its theme (Covers below).
4. The cards of modules have their own tokens: `tile` (a card without a cover), `tile-shade`, `tile-text`,
   `widget-card` (a card that shows the view of its module without a cover;
   a soft color by the module's name when empty — give each theme its own rather than white; with a cover the view
   stands on a veil over it), `tile-icon`, `tile-lift`, and the space of their grid `tile-gap`; classes `.widget` (the view of a
   module in its card) and `.placing` (a card while the owner places the tiles); `meadow` is the ground at the foot
   of the page. Text on a card without a cover needs 4.5:1 under the last stop of its shade.
5. The attention is tokens too: `attention-ask` (what waits for the owner: the island's dot, the
   dock's badge; the device's accent by default, and a warn chip or stat wears the accent's light), `attention-error`,
   `attention-done` (the dot after a work and of a running module, 3:1 on body), and the island's `island-radius`
   (its corners while calm, a pill by default; the grown island and Today take theirs in proportion). The island
   stays black. The sizes of parts (the island, the dock, chips, cards, the side panel) are deck's, from its scales.
   Every move of the client is timed by the motion tokens: the durations `motion-quick` (a press, a hover),
   `motion-base` (a fade, a dialog), `motion-move` (a screen or card moving, a block rising), `motion-spring` (the
   island) and `motion-loop` (one beat of a pulse), and the easings `ease-out` (what comes or moves), `ease-in` (an exit: the chat's close, the island's fold, a dialog's
   close), `ease-in-out` and `ease-spring`.
6. CSS only when tokens and parts are not enough, only for text and controls, and only by the classes of the
   catalog: no url(), no @import, no selectors of the page, no gradient and no blur, and no background,
   backdrop-filter, box-shadow or border-radius on a surface (`catalog.surfaces`): that is its material. A card of a module is `.tile` (`[data-cover]` one with a
   picture), a card of a board `.board-card`; `.card` names both and stays for older themes. `.places` and
   `.place` are the tabs of the screens under the head, `.nav` the dock at the foot of every screen, `.nav-item` an icon in it.
   The chat: `.message` (`.bubble` the owner's, `.chat-link` a link of a reply), `.turn` with `.turn-head` and
   `.turn-log`, `.suggest`, `.chat-ask` (a yes it waits for), `.question`, `.cut` (a reply that
   broke off), `.told` (deck's line of how a work from the topic went), `.composer` with `.attached` (a file put
   in before sending) and `.hearing` (the voice being recorded). The side panel of a module's screen is `.side` (`.side-sheet` on a phone, `side` its
   token); `.empty` the words of a block with nothing, `.pending` what loads, `.sheet` a sheet
   from the edge; parts `empty` and `pending` style them without CSS, and `placing` is the color of the
   free cells while the owner places the tiles. Roundness 0 squares all of them already, the round chips, dots,
   badges and avatars too. CSS reads the shadows as `--shadow-1`..`--shadow-3`, the edge as `--ring` and the corners
   as `--corner-control`, `--corner-inner`, `--corner-block`, `--corner-panel`, `--corner-dialog` and `--corner-pill`.
7. `deck.theme_check` with the text names every problem; fix them all, then `deck.theme_save`. Its answer
   gives two preview addresses, light and dark: give them to the owner as links. Look at it before the owner
   does: `screen_capture` with `theme` and `scheme` draws a screen in it (the tiles `#/`, Today `#/deck/cockpit`, a
   module) on a computer and a phone; read the picture at `path`.
8. Only the owner puts a theme on: tell them it is in Settings, on its tab Look.

## Pictures of a theme

A theme may have pictures, each for the light and the dark scheme, set apart from its text with
`deck.theme_image_set` (theme, slot, scheme, the file as `results/<name>` of an image call): `backdrop`, one wide
picture behind the page, or `pattern`, a seamless square tile repeated behind it, `pattern-size` wide. Keep them quiet: they stay
behind everything. The owner's button "Draw a wallpaper" in Settings → Look asks for them in the chat, with the owner's
words after it; "Upload a wallpaper" there sets the owner's own picture as the backdrop. `deck.theme_get`
without a name is the theme in use: its title, `mood` and schemes (`dark` only, or both). For each scheme draw,
as fits the mood, a backdrop or a pattern with `deck.model_call` of kind image — the model the owner
names; else a free image model of `deck.models_list` (`fields` `["models.name", "models.kind", "models.free", "models.price", "models.connection", "connections.name", "connections.local"]`: `kind` image, `free`), one on a `local` connection of the
owner's machine first, where an image model without a price counts as free too; else none, so the call takes the
models assigned to image — then set each with `deck.theme_image_set`
(theme, slot, scheme, the file as `results/<the name the call gave>`); look at the tiles with `screen_capture` after.

## Covers

A cover is the picture of a module's card, one for the light scheme and one for the dark, kept for a theme. The
owner's buttons ask for them in the chat: "Draw the cover for this theme" on a module's settings — the module is the `project` of the screen of
the message — and "Draw the missing covers" in Settings → Look, for every module but the built-in ones that has none in the
theme in use (`deck.projects_list` with `fields` `["name", "builtin"]`, then `deck.project_covers_list` of each with `fields` `["theme", "scheme", "file"]`: a theme and scheme without a cover). Draw each in
the `mood` of the theme in use (`deck.theme_get`), with what the owner wished, by `deck.model_call` of kind image as
above, then set it with `deck.project_cover_set` (project, theme, scheme light or dark, the file as
`results/<the name the call gave>`). A theme of one scheme needs only that one.

## Deleting

`deck.theme_delete` removes the owner's theme and its pictures; over juce, juce is back. A deleted theme in use
gives way to juce.
