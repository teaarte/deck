import type { LayoutGet } from '../lib/frame.gen';
// Cell is where a card stands on the tiles, in cells: a module by its name or a folder.
export type Cell = { i: string; x: number; y: number; w: number; h: number };

// Saved is the layout deck.layout_get gives a device, of its columns or 0 for the order alone; no save or hidden before the read.
export type Saved = Omit<LayoutGet, 'save' | 'hidden'> & Partial<Pick<LayoutGet, 'save' | 'hidden'>>;

// FOLDER starts the id of a card that is a folder of modules, folder:<name>.
export const FOLDER = 'folder:';

// folders are the modules that stand in a folder, by their name, from the layout deck gave.
export const foldersOf = (saved: Saved): Record<string, string> =>
  Object.fromEntries(saved.cards.filter((c) => c.in).map((c) => [c.id, c.in!]));

// least is the smallest size of a card: one cell.
export const least = { w: 1, h: 1 };

// derive lays the cards out for a number of columns from the layout deck gave: a card that fits stays where it
// stood, the rest go to the first free cells in reading order, then the cards it does not name; nothing is saved.
export function derive(saved: Saved, ids: string[], cols: number): Cell[] {
  const taken = new Set<string>();
  const free = (x: number, y: number, w: number, h: number) => {
    for (let dy = 0; dy < h; dy++) for (let dx = 0; dx < w; dx++) if (taken.has(`${x + dx},${y + dy}`)) return false;
    return true;
  };
  const take = (c: Cell) => {
    for (let dy = 0; dy < c.h; dy++) for (let dx = 0; dx < c.w; dx++) taken.add(`${c.x + dx},${c.y + dy}`);
    return c;
  };
  const size = (w: number, h: number) => ({ w: Math.min(cols, Math.max(least.w, w || least.w)), h: Math.max(least.h, h || least.h) });
  const out: Cell[] = [];
  const rest: Cell[] = [];
  const known = saved.cards.filter((c) => ids.includes(c.id) && !c.in);
  for (const c of known) {
    const { w, h } = size(c.w, c.h);
    const cell = { i: c.id, x: c.x, y: c.y, w, h };
    if (saved.columns > 0 && c.x + w <= cols && free(c.x, c.y, w, h)) out.push(take(cell));
    else rest.push(cell);
  }
  for (const id of ids) {
    if (known.some((c) => c.id === id)) continue;
    rest.push({ i: id, x: 0, y: 0, ...size(0, 0) });
  }
  for (const c of rest) {
    for (let y = 0; ; y++) {
      const x = Array.from({ length: cols - c.w + 1 }, (_, k) => k).find((k) => free(k, y, c.w, c.h));
      if (x !== undefined) {
        out.push(take({ ...c, x, y }));
        break;
      }
    }
  }
  return out;
}

// returned lays modules back on the tiles at the first free cells, the cards of grid staying where they stand.
export const returned = (grid: Cell[], ids: string[], cols: number) =>
  derive({ columns: cols, own: true, cards: grid.map(({ i, ...c }) => ({ id: i, ...c })) }, [...grid.map((c) => c.i), ...ids], cols);

// cellAt is the cell of the tiles under a point of the screen, the first row for a point above them.
export function cellAt(x: number, y: number, box: DOMRect, cols: number, cell: { height: number; gap: number }) {
  const w = (box.width - cell.gap * (cols - 1)) / cols;
  return {
    x: Math.min(cols - 1, Math.max(0, Math.floor((x - box.left) / (w + cell.gap)))),
    y: Math.max(0, Math.floor((y - box.top) / (cell.height + cell.gap))),
  };
}

// fresh is a name of a new folder the folders do not have: the word, then the word with a number.
export function fresh(word: string, taken: string[]) {
  let name = word;
  for (let n = 2; taken.includes(name); n++) name = `${word} ${n}`;
  return name;
}

// settle keeps the card of id where it is and moves each card it covers to the first free cells from where it stood.
export function settle(cells: Cell[], id: string, cols: number): Cell[] {
  const fixed = cells.find((c) => c.i === id);
  if (!fixed) return cells;
  const placed: Cell[] = [fixed];
  const hits = (a: Cell, b: Cell) => a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;
  for (const one of [...cells].filter((c) => c.i !== id).sort((a, b) => a.y - b.y || a.x - b.x)) {
    const c = { ...one, w: Math.min(one.w, cols) };
    let at = c;
    for (let y = c.y; placed.some((p) => hits(p, at)) && y < c.y + 1000; y++) {
      const x = Array.from({ length: cols - c.w + 1 }, (_, k) => k).find((k) => !placed.some((p) => hits(p, { ...c, x: k, y })));
      if (x !== undefined) at = { ...c, x, y };
    }
    placed.push(at);
  }
  return placed;
}
