import { memo, useEffect, useRef, useState, type ReactNode } from 'react';
import GridLayout, { getCompactor, useContainerWidth, type Layout, type LayoutItem } from 'react-grid-layout';
import 'react-grid-layout/css/styles.css';
import { Button, Text, Title, useComputedColorScheme } from '@mantine/core';
import { useLongPress, useMergedRef } from '@mantine/hooks';
import { IconCheck } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { dropParam, useParam } from '../app/router';
import { useLiveRead } from '../hooks/useLiveRead';
import { usePhone } from '../hooks/usePhone';
import type { MenuEntry } from '../hooks/useMenu';
import { useMenuOf } from '../screen/menu';
import { press } from '../screen/press';
import { ActionButton } from '../ui/actions/ActionButton';
import { NamedIcon } from '../ui/NamedIcon';
import s from './apps.module.css';
import { CardMenu } from './CardMenu';
import { FolderOpen, FolderTile } from './Folder';
import { cellAt, derive, FOLDER, foldersOf, fresh, least, returned, settle, type Cell, type Saved } from './layout';
import { Starters } from './Starters';
import { entryHref, fits, StateLine, Tile } from './Tile';
import { Living } from './Widget';
import { cell as catalogCell, glyph } from '../theme/scales';

// seen are the cell and the width of the room last measured in this tab: the tiles drawn again stand at once.
const seen = { cell: catalogCell, width: 0 };

// useCell is the size of a cell of the tiles in pixels, from the theme's sizes, which grow with the Look's font: a probe
// as wide as each size tells its change, of the theme, the density or the font alike.
function useCell(ref: React.RefObject<HTMLDivElement | null>, hidden: boolean) {
  const [cell, setCell] = useState(seen.cell);
  useEffect(() => {
    const el = ref.current;
    if (!el || hidden) return;
    const probes = ['--deck-size-tile-min', '--deck-size-tile-height', '--deck-tile-gap'].map((name) => {
      const probe = el.appendChild(document.createElement('div'));
      probe.className = s.probe;
      probe.style.width = `var(${name})`;
      return probe;
    });
    const read = () => {
      const [w, h, g] = probes.map((p) => p.getBoundingClientRect().width);
      const next = { width: w || seen.cell.width, height: h || seen.cell.height, gap: g };
      seen.cell = next;
      setCell((c) => (c.width === next.width && c.height === next.height && c.gap === next.gap ? c : next));
    };
    read();
    const watch = new ResizeObserver(read);
    probes.forEach((p) => watch.observe(p));
    return () => { watch.disconnect(); probes.forEach((p) => p.remove()); };
  }, [ref, hidden]);
  return cell;
}

// HIDDEN keeps the desktop under a module laid out and painted but skipped, so a way back to it costs little.
export const HIDDEN = { contentVisibility: 'hidden', flex: 'none', paddingBlock: '0px' } as const;
const EMPTY: Saved = { columns: 0, own: false, cards: [] };
// While a card moves or grows it may lie over others, which stay in place; the layout settles on release.
const OVER = getCompactor(null, true);
// SIDES are the edges and corners a card is resized by, as a window is.
const SIDES = ['n', 's', 'e', 'w', 'ne', 'nw', 'se', 'sw'] as const;

// pointOf is where on the screen a press of the mouse or a touch ended.
const pointOf = (e: Event) => {
  const p = 'changedTouches' in e ? (e as TouchEvent).changedTouches[0] : (e as MouseEvent);
  return { x: p.clientX, y: p.clientY };
};

// Desk is the home of deck: cards in cells where the owner put them; a long press
// opens the placing, where a card moves to any cell, grows or shrinks, or goes onto another to make a folder.
export const Desk = memo(function Desk({ hidden, root }: { hidden: boolean; root: React.RefObject<HTMLDivElement | null> }) {
  const { t } = useTranslation();
  const projects = useMenuOf((m) => m.projects);
  const arrange = useParam('arrange');
  const phone = usePhone();
  const dark = useComputedColorScheme('light') === 'dark';
  const { width: measuredRoom, containerRef, mounted } = useContainerWidth(seen.width ? { initialWidth: seen.width } : undefined);
  // The room is measured on the root, laid out while its cards are hidden under a module, so they stand right on return.
  const rooted = useMergedRef(root, containerRef);
  const width = measuredRoom || seen.width;
  if (mounted && measuredRoom) seen.width = measuredRoom;
  const measured = useCell(containerRef, hidden);
  // A phone has two columns across its width and half the gap; a wider screen as many cells of one size as fit.
  const cell = phone ? { ...measured, gap: measured.gap / 2 } : measured;
  const cols = phone ? 2 : Math.max(1, Math.floor((width + cell.gap) / (cell.width + cell.gap)));
  const span = phone ? (width - cell.gap) / 2 : Math.min(cell.width, width);
  const saved = useLiveRead<Saved>('deck.layout_get', { columns: cols }, EMPTY, !mounted);
  // An empty desktop offers the starters in place of the empty grid.
  const starters = saved !== EMPTY && !projects.length ? saved.starters ?? [] : [];
  // held are the folders of the modules as the owner moved them, kept until deck gives the layout of the last save.
  const [held, setHeld] = useState<Record<string, string>>();
  const inFolder = held ?? foldersOf(saved);
  const named = (p: MenuEntry) => p.project ?? '';
  const folders = [...new Set(projects.map(named).filter((id) => inFolder[id]).map((id) => inFolder[id]))];
  const ids = [...folders.map((f) => FOLDER + f), ...projects.map(named).filter((id) => !inFolder[id])];
  const [placing, setPlacing] = useState(arrange === '1');
  const [moved, setMoved] = useState<Cell[]>();
  // failed is why the last save of the tiles failed; a button's own failure shows beside it.
  const [failed, setFailed] = useState('');
  // refresh makes the look of every card with a widget as one set, a button deck gives while the cards are arranged.
  const refresh = saved.refresh;
  // off is the folder deck keeps for the modules taken off the home, named in the owner's words where it shows.
  const off = saved.hidden;
  const titleOf = (f: string) => (f && f === off ? t('More') : f);
  // The gear's "Arrange the desktop" opens the placing by the address, on the desktop already too.
  useEffect(() => {
    if (!arrange) return;
    setPlacing(true);
    dropParam('arrange');
  }, [arrange]);
  // Saves go one after another; what was moved stays drawn until deck gives the layout of the last of them.
  const saving = useRef<{ queue: Promise<unknown>; left: number }>({ queue: Promise.resolve(), left: 0 });
  useEffect(() => { if (!saving.current.left) { setMoved(undefined); setHeld(undefined); } }, [saved, cols]);
  const cells = (moved ?? derive(saved, ids, cols)).filter((c) => ids.includes(c.i));
  // The grid takes a new layout only in its effect, so it takes the columns and the cell there too, keeping its cells
  // until then and as many columns as either layout needs: the cards move once.
  const [laid, setLaid] = useState({ cols, span, width });
  useEffect(() => setLaid((g) => (g.cols === cols && g.span === span && g.width === width ? g : { cols, span, width })), [cols, span, width]);
  const across = Math.max(cols, laid.cols);
  const wide = laid.span * across + cell.gap * (across - 1);
  // The grid stands in the middle of the room it was laid out for, moving there on the cards' clock.
  const middle = Math.max(0, (laid.width - laid.span * laid.cols - cell.gap * (laid.cols - 1)) / 2);
  const keep = (layout: Layout | Cell[], into: Record<string, string> = inFolder) => {
    const next = layout.map(({ i, x, y, w, h }) => ({ i, x, y, w, h }));
    setMoved(next);
    setHeld(into);
    const q = saving.current;
    q.left++;
    const save = saved.save;
    // The modules of folders the menu shows go with the save; deck keeps those of paused modules itself.
    const shown = new Set(projects.map(named));
    const cards = [...next.map(({ i, ...c }) => ({ id: i, ...c })),
      ...Object.entries(into).filter(([id]) => shown.has(id)).map(([id, f]) => ({ id, in: f, x: 0, y: 0, w: 1, h: 1 }))];
    q.queue = q.queue.then(async () => {
      const r = save ? await press(undefined, save, { cards: JSON.stringify(cards) }) : {};
      setFailed(r.error ? `${t('The tiles could not be placed')}: ${r.error}` : '');
      // A refused last save draws the layout deck keeps again.
      if (r.error && q.left === 1) { setMoved(undefined); setHeld(undefined); }
    }).finally(() => { q.left--; });
  };
  // resize gives a card a size; the cards it now covers step down to the first free cells under it.
  const resize = (id: string, w: number, h: number) => keep(settle(cells.map((c) => (c.i === id ? { ...c, w: Math.min(w, cols), h } : c)), id, cols));
  // place keeps a card where the owner released it; the cards it covers step down to the first free cells.
  const place = (layout: Layout, item: LayoutItem | null) => keep(item ? settle(layout.map(({ i, x, y, w, h }) => ({ i, x, y, w, h })), item.i, cols) : layout);
  // into puts a module in a folder, a new one standing where the module stood.
  const into = (id: string, folder: string) => {
    const at = cells.find((c) => c.i === id);
    const rest = cells.filter((c) => c.i !== id);
    const grid = folders.includes(folder) || !at ? rest : settle([...rest, { ...at, i: FOLDER + folder }], FOLDER + folder, cols);
    keep(grid, { ...inFolder, [id]: folder });
  };
  // The folder opened over the home, by its name.
  const [shown, setShown] = useState<string>();
  // gather drops a module on a card: into the folder it is, or with the module it is into a new folder in its cell.
  const gather = (id: string, onto: string) => {
    const rest = cells.filter((c) => c.i !== id);
    if (onto.startsWith(FOLDER)) return keep(rest, { ...inFolder, [id]: onto.slice(FOLDER.length) });
    // A new folder is named after the module whose cell it takes.
    const name = fresh(projects.find((m) => named(m) === onto)?.title || onto, [...folders, ...(off ? [off] : [])]);
    keep(rest.map((c) => (c.i === onto ? { ...c, i: FOLDER + name } : c)), { ...inFolder, [id]: name, [onto]: name });
  };
  // out takes a module out of its folder to the cell it was dropped on, else the first free cells; a folder left
  // empty goes.
  const out = (id: string, at?: { x: number; y: number }) => {
    const { [id]: _, ...rest } = inFolder;
    const left = Object.values(rest).includes(inFolder[id]);
    const grid = left ? cells : cells.filter((c) => c.i !== FOLDER + inFolder[id]);
    if (!left) setShown(undefined);
    const box = gridRef.current?.getBoundingClientRect();
    const spot = at && box && cellAt(at.x, at.y, box, cols, { ...cell, width: laid.span });
    keep(spot ? settle([...grid, { i: id, ...spot, w: 1, h: 1 }], id, cols) : returned(grid, [id], cols), rest);
  };
  // rename names a folder anew; a name another folder has is not taken.
  const rename = (from: string, to: string) => {
    if (!to || to === from || to === off || folders.includes(to)) return;
    keep(cells.map((c) => (c.i === FOLDER + from ? { ...c, i: FOLDER + to } : c)),
      Object.fromEntries(Object.entries(inFolder).map(([id, f]) => [id, f === from ? to : f])));
  };
  // unfold deletes a folder: its modules go back to the first free cells, none lost.
  const unfold = (name: string) => {
    const freed = projects.map(named).filter((id) => inFolder[id] === name);
    keep(returned(cells.filter((c) => c.i !== FOLDER + name), freed, cols),
      Object.fromEntries(Object.entries(inFolder).filter(([, f]) => f !== name)));
  };
  // dragged is when a card last moved by a drag: the press that ends a drag does not open a folder.
  const dragged = useRef(0);
  const gridRef = useRef<HTMLDivElement>(null);
  const over = useRef<HTMLElement>(undefined);
  // target is the card a dragged module is over, near its middle, that takes it in: a module or a folder.
  const target = (id: string, e: Event) => {
    if (id.startsWith(FOLDER)) return undefined;
    const { x, y } = pointOf(e);
    for (const el of document.elementsFromPoint(x, y)) {
      const at = el.closest<HTMLElement>('[data-cell]');
      if (!at || at.dataset.cell === id) continue;
      const r = at.getBoundingClientRect();
      const middle = x > r.left + r.width / 5 && x < r.right - r.width / 5 && y > r.top + r.height / 5 && y < r.bottom - r.height / 5;
      return middle ? at : undefined;
    }
  };
  // hover marks the card a drag would drop into, on the page alone: the grid does not draw again mid-drag.
  const hover = (at?: HTMLElement) => {
    if (over.current === at) return;
    over.current?.removeAttribute('data-drop');
    at?.setAttribute('data-drop', '');
    over.current = at;
  };
  // A press held still opens the placing, and a touch held on a card its menu too; a press beside the cards or
  // Escape closes it.
  const [menuOf, setMenuOf] = useState<string>();
  const touched = useRef<string>(undefined);
  const holding = useLongPress((e) => {
    // A module held in an opened folder opens the placing too.
    const onCard = (e.target as HTMLElement).closest<HTMLElement>('[data-cell]');
    if (placing || (!onCard && !(e.target as HTMLElement).closest('[data-folder-item]'))) return;
    setPlacing(true);
    setMenuOf(touched.current);
    navigator.vibrate?.(10);
  }, { threshold: 550, cancelOnMove: 8 });
  const down = (e: React.PointerEvent) => {
    touched.current = e.pointerType === 'touch' ? (e.target as HTMLElement).closest<HTMLElement>('[data-cell]')?.dataset.cell : undefined;
    // A press in the menu of a card, drawn apart from the cards, keeps the placing.
    if (placing && !shown && !(e.target as HTMLElement).closest('[data-cell], [data-placing-bar], [data-card-menu-list]')) setPlacing(false);
  };
  useEffect(() => { if (!placing) setMenuOf(undefined); }, [placing]);
  useEffect(() => {
    if (!placing) return;
    // Escape in an opened folder or another window closes that alone; a closing window keeps its dialog a moment.
    const esc = (e: KeyboardEvent) => e.key === 'Escape' && !shown && !document.querySelector('[data-window] [role="dialog"]') && setPlacing(false);
    window.addEventListener('keydown', esc);
    return () => window.removeEventListener('keydown', esc);
  }, [placing, shown]);
  const draw = (id: string, p: MenuEntry, w: number, h: number, corner: ReactNode) => {
    const cover = dark ? p.cover_dark || p.cover : p.cover || p.cover_dark;
    // A module whose node is off is dimmed as waiting for it.
    const waits: Record<string, string> = p.waits ? { 'data-waits': p.waits } : {};
    const waitsLine = p.waits && <Text size="xs" fw="var(--mantine-font-weight-medium)" data-waits-for={p.waits}>{t('Waits for {{node}}', { node: p.waits })}</Text>;
    if (p.widgets?.length) {
      // A module with a widget is its living widget: its head over the surface its skin wears.
      return (
        <Tile to={entryHref(p)} title={p.title} seed={id} living data={{ 'data-module': id, ...waits }} extra={corner}>
          <Living project={id} size={fits(p.widgets, w, h)} entry={p} />
          <span className={s.widgetHead}><NamedIcon name={p.icon ?? 'box'} fallback={p.title} size="sm" /><Text size="sm" fw="var(--mantine-font-weight-bold)" lineClamp={1} lh="xs">{p.title}</Text></span>
          {waitsLine}
        </Tile>
      );
    }
    return (
      <Tile to={entryHref(p)} title={p.title} cover={cover} color={dark ? p.cover_dark_color || p.cover_color : p.cover_color || p.cover_dark_color}
        seed={id} data={{ 'data-module': id, ...waits }} extra={corner}>
        {!cover && <span className={s.icon} data-app-tile-icon><NamedIcon name={p.icon ?? 'box'} fallback={p.title} size="lg" /></span>}
        <Title order={3} className={s.title}>{p.title}</Title>
        {waitsLine}
        <StateLine m={p} linked />
      </Tile>
    );
  };
  return (
    <div ref={rooted} className={s.apps} data-apps={hidden ? undefined : true} data-apps-hidden={hidden || undefined} style={hidden ? HIDDEN : undefined} data-placing={placing || undefined} data-folder-shown={shown ? true : undefined} onPointerDown={down} {...holding}
      onContextMenu={(e) => {
        // A long touch is the menu of a link on a phone: here it opens the placing instead.
        if (!(e.target as HTMLElement).closest('[data-cell], [data-folder-item]')) return;
        e.preventDefault();
        setPlacing(true);
        setMenuOf(touched.current);
      }}>
      {saved === EMPTY && <span hidden data-awaits />}
      {failed && <Text size="sm" c="red" className="deck-wrap" data-apps-failed>{failed}</Text>}
      {/* The hint and Done lie over the free space above the grid, so no card moves as the arranging opens or closes. */}
      {placing && (
        <div className={s.placingBar} data-placing-bar>
          <Text size="sm" c="dimmed" lineClamp={2} className={s.placingHint}>{t('Drag a card to any cell or onto another to make a folder; its edges and its menu set its size')}</Text>
          {refresh && <span style={{ flex: 'none' }}><ActionButton act={refresh} marks={{ 'data-cards-refresh': true }} /></span>}
          <Button size="xs" variant="filled" style={{ flex: 'none' }} leftSection={<IconCheck {...glyph('sm')} />} onClick={() => setPlacing(false)} data-placing-done>{t('Done')}</Button>
        </div>
      )}
      {starters.length > 0 && <Starters list={starters} />}
      <div className={s.room}>
        <div ref={gridRef} className={s.grid} data-cols={cols} style={{ width: wide, translate: `${middle}px` }}>
        {mounted && (
          <GridLayout width={wide} layout={cells.map((c) => ({ ...c, minW: least.w, minH: 1, maxW: cols }))} compactor={OVER}
            gridConfig={{ cols: across, rowHeight: cell.height, margin: [cell.gap, cell.gap], containerPadding: [0, 0] }}
            dragConfig={{ enabled: placing, threshold: 4, cancel: '[data-card-menu], [data-out], [data-widget-draw]' }}
            resizeConfig={{ enabled: placing, handles: SIDES }}
            onDrag={(_l, _o, item, _p, e) => { dragged.current = Date.now(); hover(item ? target(item.i, e) : undefined); }}
            onDragStop={(layout, _, item, _p, e) => {
              const at = item && target(item.i, e);
              hover(undefined);
              if (item && at?.dataset.cell) gather(item.i, at.dataset.cell);
              else place(layout, item);
            }}
            onResizeStop={(layout, _, item) => place(layout, item)}>
            {cells.map((c) => {
              const p = projects.find((x) => x.project === c.i);
              if (c.i.startsWith(FOLDER)) {
                const name = c.i.slice(FOLDER.length);
                return (
                  <div key={c.i} data-cell={c.i}>
                    <FolderTile name={name} title={titleOf(name)} modules={projects.filter((m) => inFolder[named(m)] === name)}
                      onOpen={() => { if (Date.now() - dragged.current > 400) setShown(name); }}
                      extra={placing && <CardMenu id={c.i} of={titleOf(name)} size={{ w: c.w, h: c.h, cols, onSize: resize }} opened={menuOf === c.i} onOpened={setMenuOf}
                        folder={name} onRename={(to) => rename(name, to)} onDelete={() => unfold(name)} />} />
                  </div>
                );
              }
              // Deki makes the look of a module's widget, a skin, on the owner's word from the card's menu.
              const look = p?.draw && { ...p.draw, params: { ...p.draw.params, screen: JSON.stringify({ screen: 'apps', project: c.i, size: `${c.w}x${c.h}` }) } };
              return (
                <div key={c.i} data-cell={c.i}>
                  {p && draw(c.i, p, c.w, c.h, placing
                    && <CardMenu id={c.i} of={p.title} size={{ w: c.w, h: c.h, cols, onSize: resize }} pin={p.pin} draw={look}
                      opened={menuOf === c.i} onOpened={setMenuOf} folders={folders} titleOf={titleOf} onFolder={(f) => into(c.i, f)} onHide={off ? () => into(c.i, off) : undefined} />)}
                </div>
              );
            })}
          </GridLayout>
        )}
        </div>
      </div>
      <FolderOpen name={shown} title={shown ? titleOf(shown) : ''} placing={placing} modules={projects.filter((m) => shown && inFolder[named(m)] === shown)}
        onOut={out} onClose={() => setShown(undefined)} />
    </div>
  );
});
