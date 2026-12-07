import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from 'react';
import GridLayout, { getCompactor, useContainerWidth, type Layout, type LayoutItem } from 'react-grid-layout';
import 'react-grid-layout/css/styles.css';
import { ActionIcon, Button, CloseButton, Menu, Modal, Text, TextInput, Title, useComputedColorScheme } from '@mantine/core';
import { useMediaQuery } from '@mantine/hooks';
import { IconCheck, IconDots, IconEyeOff, IconFolder, IconFolderPlus, IconFolderUp, IconFolderX, IconPencil, IconSettings, IconSparkles, IconSun } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { of } from '../app/Backdrop';
import { NavStatus } from '../app/NavStatus';
import { dropParam, href, useMoving, useRoute } from '../app/router';
import { useLiveRead } from '../hooks/useLiveRead';
import { useMenuData, type MenuEntry } from '../hooks/useMenu';
import { useCover } from '../lib/covers';
import { nameHash } from '../lib/format';
import { notifyError } from '../lib/notify';
import { press } from '../screen/press';
import { useWorn } from '../theme/worn';
import { NamedIcon } from '../ui/NamedIcon';
import s from './apps.module.css';
import { CardDeki } from './CardDeki';
import { cellAt, derive, FOLDER, foldersOf, fresh, least, returned, TODAY, type Cell, type Saved } from './layout';
import { Living, Widget } from './Widget';

// hue is a color of a tile without a picture, the same for a name on every device.
const hue = (name: string) => nameHash(name, 360);

// Tile is one card of the tiles: a link over it all, its picture fading in over its main color, and its words; a card
// of a living widget is the widget's surface, so it draws none of its own.
function Tile({ to, title, cover, color, seed, big, plain, living, art, extra, children, data }: {
  to: string; title: string; cover?: string; color?: string; seed: string; big?: boolean; plain?: boolean; living?: boolean; art?: ReactNode;
  extra?: ReactNode; children: ReactNode; data?: Record<string, string>;
}) {
  const src = useCover(cover);
  const [shown, setShown] = useState(false);
  const grows = useMoving() === seed;
  const style = { '--hue': hue(seed), ...(cover && color ? { '--cover-color': color } : {}), ...(grows ? { viewTransitionName: 'module' } : {}) } as CSSProperties;
  return (
    <div className={s.card} data-card data-surface={living ? undefined : 'card'} data-app-tile data-big={big || undefined} data-plain={plain || undefined}
      data-living={living || undefined} data-cover={cover && !plain ? true : undefined}
      style={style} {...data}>
      {src && !plain && <img src={src} alt="" className={s.cover} data-shown={shown || undefined} onLoad={() => setShown(true)} data-cover-img />}
      {cover && !src && !plain && <span hidden data-awaits />}
      <a href={to} className={s.open} aria-label={title} data-app={seed} />
      {!plain && !living && <span className={s.shade} />}
      <span className={s.body}>{children}</span>
      {art}
      {extra}
    </div>
  );
}

// open is the page a card of a module opens: its first screen, or the card that enables a draft.
const open = (e: MenuEntry) => (e.draft ? href({ screen: 'draft', params: { project: e.project ?? '' } })
  : href({ project: e.project, screen: (e.open ?? e.screens[0] ?? e.extra?.[0])?.name ?? 'settings' }));

// fits is the largest size of a module's widget a card of a size holds; none when it holds none, and the widget
// takes its first.
function fits(sizes: string[] | undefined, w: number, h: number): string | undefined {
  let best: string | undefined;
  let area = 0;
  for (const m of sizes ?? []) {
    const [mw, mh] = m.split('x').map(Number);
    if (mw <= w && mh <= h && mw * mh > area) [best, area] = [m, mw * mh];
  }
  return best;
}

// Room is the room the lines of Today leave under them, told by its height.
function Room({ onHeight }: { onHeight: (px: number) => void }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const seen = new ResizeObserver(() => onHeight(el.clientHeight));
    seen.observe(el);
    return () => seen.disconnect();
  }, [onHeight]);
  return <div ref={ref} className={s.todayRoom} data-today-room />;
}

// seen are the cell and the width of the tiles last measured in this tab: the tiles drawn again stand at once.
const seen = { cell: { min: 200, height: 180, gap: 24 }, width: 0 };

// useCell is the size of a cell of the tiles in pixels, from the tokens of the theme: least width, height and gap.
function useCell(ref: React.RefObject<HTMLDivElement | null>) {
  const [cell, setCell] = useState(seen.cell);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const probe = document.createElement('div');
    probe.className = s.probe;
    el.appendChild(probe);
    const read = () => {
      const px = (name: string) => {
        probe.style.width = `var(${name})`;
        return probe.getBoundingClientRect().width;
      };
      const next = { min: px('--deck-tile-min') || 200, height: px('--deck-tile-height') || 180, gap: px('--deck-tile-gap') };
      seen.cell = next;
      setCell((c) => (c.min === next.min && c.height === next.height && c.gap === next.gap ? c : next));
    };
    read();
    const watch = new MutationObserver(read);
    watch.observe(document.documentElement, { attributes: true, attributeFilter: ['style', 'data-deck-theme', 'data-deck-density'] });
    return () => { watch.disconnect(); probe.remove(); };
  }, [ref]);
  return cell;
}

const EMPTY: Saved = { columns: 0, own: false, cards: [] };
// While a card moves or grows it may lie over others, which stay in place; the layout settles on release.
const OVER = getCompactor(null, true);
const NARROW = '(max-width: 36em)';

// pointOf is where on the screen a press of the mouse or a touch ended.
const pointOf = (e: Event) => {
  const p = 'changedTouches' in e ? (e as TouchEvent).changedTouches[0] : (e as MouseEvent);
  return { x: p.clientX, y: p.clientY };
};

// Apps is the home of deck: cards in cells where the owner put them, Today with Deki first by default; a long press
// opens the placing, where a card moves to any cell, grows or shrinks, or goes onto another to make a folder.
export function Apps() {
  const { t } = useTranslation();
  const menu = useMenuData();
  const route = useRoute();
  // Known from the first draw, so the cells do not shift once the query answers.
  const phone = useMediaQuery(NARROW, matchMedia(NARROW).matches, { getInitialValueInEffect: false });
  const dark = useComputedColorScheme('light') === 'dark';
  const scene = useWorn().images?.cockpit;
  const { width, containerRef, mounted } = useContainerWidth(seen.width ? { initialWidth: seen.width } : undefined);
  if (mounted) seen.width = width;
  const measured = useCell(containerRef);
  // A phone keeps half the gap between its cards.
  const cell = phone ? { ...measured, gap: measured.gap / 2 } : measured;
  // The narrowest grid still has two columns, as a phone: a card across it is two cells wide, a half one.
  const cols = Math.max(2, Math.floor((width + cell.gap) / (cell.min + cell.gap)));
  const saved = useLiveRead<Saved>('deck.layout_get', { columns: cols }, EMPTY, !mounted);
  // held are the folders of the modules as the owner moved them, kept until deck gives the layout of the last save.
  const [held, setHeld] = useState<Record<string, string>>();
  const inFolder = held ?? foldersOf(saved);
  const named = (p: MenuEntry) => p.project ?? '';
  const folders = [...new Set(menu.projects.map(named).filter((id) => inFolder[id]).map((id) => inFolder[id]))];
  const ids = [TODAY, ...folders.map((f) => FOLDER + f), ...menu.projects.map(named).filter((id) => !inFolder[id])];
  const [placing, setPlacing] = useState(route.params?.edit === '1');
  const [room, setRoom] = useState(0);
  const [moved, setMoved] = useState<Cell[]>();
  useEffect(() => { if (route.params?.edit) dropParam('edit'); }, [route.params?.edit]);
  // Saves go one after another; what was moved stays drawn until deck gives the layout of the last of them.
  const saving = useRef<{ queue: Promise<unknown>; left: number }>({ queue: Promise.resolve(), left: 0 });
  useEffect(() => { if (!saving.current.left) { setMoved(undefined); setHeld(undefined); } }, [saved, cols]);
  const cells = (moved ?? derive(saved, ids, cols)).filter((c) => ids.includes(c.i));
  const keep = (layout: Layout | Cell[], into: Record<string, string> = inFolder) => {
    const next = layout.map(({ i, x, y, w, h }) => ({ i, x, y, w, h }));
    setMoved(next);
    setHeld(into);
    const q = saving.current;
    q.left++;
    const save = saved.save;
    // The modules of folders the menu shows go with the save; deck keeps those of paused modules itself.
    const shown = new Set(menu.projects.map(named));
    const cards = [...next.map(({ i, ...c }) => ({ id: i, ...c })),
      ...Object.entries(into).filter(([id]) => shown.has(id)).map(([id, f]) => ({ id, in: f, x: 0, y: 0, w: 1, h: 1 }))];
    q.queue = q.queue.then(async () => {
      const r = save ? await press(undefined, save, { cards: JSON.stringify(cards) }) : {};
      if (r.error) notifyError(r.error, t('The tiles could not be placed'));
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
    const name = fresh(t('Folder'), folders);
    keep(rest.map((c) => (c.i === onto ? { ...c, i: FOLDER + name } : c)), { ...inFolder, [id]: name, [onto]: name });
  };
  // out takes a module out of its folder to the cell it was dropped on, else the first free cells; a folder left
  // empty goes.
  const out = (id: string, at?: { x: number; y: number }) => {
    const { [id]: _, ...rest } = inFolder;
    const left = Object.values(rest).includes(inFolder[id]);
    const grid = left ? cells : cells.filter((c) => c.i !== FOLDER + inFolder[id]);
    if (!left) setShown(undefined);
    const box = containerRef.current?.getBoundingClientRect();
    const spot = at && box && cellAt(at.x, at.y, box, cols, cell);
    keep(spot ? settle([...grid, { i: id, ...spot, w: 1, h: 1 }], id, cols) : returned(grid, [id], cols), rest);
  };
  // rename names a folder anew; a name another folder has is not taken.
  const rename = (from: string, to: string) => {
    if (!to || to === from || folders.includes(to)) return;
    keep(cells.map((c) => (c.i === FOLDER + from ? { ...c, i: FOLDER + to } : c)),
      Object.fromEntries(Object.entries(inFolder).map(([id, f]) => [id, f === from ? to : f])));
  };
  // unfold deletes a folder: its modules go back to the first free cells, none lost.
  const unfold = (name: string) => {
    const freed = menu.projects.map(named).filter((id) => inFolder[id] === name);
    keep(returned(cells.filter((c) => c.i !== FOLDER + name), freed, cols),
      Object.fromEntries(Object.entries(inFolder).filter(([, f]) => f !== name)));
  };
  // dragged is when a card last moved by a drag: the press that ends a drag does not open a folder.
  const dragged = useRef(0);
  const over = useRef<HTMLElement>(undefined);
  // target is the card a dragged module is over, near its middle, that takes it in: a module or a folder.
  const target = (id: string, e: Event) => {
    if (id === TODAY || id.startsWith(FOLDER)) return undefined;
    const { x, y } = pointOf(e);
    for (const el of document.elementsFromPoint(x, y)) {
      const at = el.closest<HTMLElement>('[data-cell]');
      if (!at || at.dataset.cell === id) continue;
      const r = at.getBoundingClientRect();
      const middle = x > r.left + r.width / 5 && x < r.right - r.width / 5 && y > r.top + r.height / 5 && y < r.bottom - r.height / 5;
      return at.dataset.cell !== TODAY && middle ? at : undefined;
    }
  };
  // hover marks the card a drag would drop into, on the page alone: the grid does not draw again mid-drag.
  const hover = (at?: HTMLElement) => {
    if (over.current === at) return;
    over.current?.removeAttribute('data-drop');
    at?.setAttribute('data-drop', '');
    over.current = at;
  };
  // A press held still opens the placing; a press beside the cards or Escape closes it.
  const hold = useRef<number>(undefined);
  const start = useRef<{ x: number; y: number }>(undefined);
  const down = (e: React.PointerEvent) => {
    const onCard = (e.target as HTMLElement).closest('[data-cell]');
    if (placing) {
      // A press in the menu of a card, drawn apart from the cards, keeps the placing.
      if (!shown && !onCard && !(e.target as HTMLElement).closest('[data-placing-done], [data-card-menu-list]')) setPlacing(false);
      return;
    }
    // A module held in an opened folder opens the placing too.
    if (!onCard && !(e.target as HTMLElement).closest('[data-folder-item]')) return;
    start.current = { x: e.clientX, y: e.clientY };
    hold.current = window.setTimeout(() => { setPlacing(true); navigator.vibrate?.(10); }, 550);
  };
  const stop = () => window.clearTimeout(hold.current);
  const drift = (e: React.PointerEvent) => {
    if (start.current && Math.hypot(e.clientX - start.current.x, e.clientY - start.current.y) > 8) stop();
  };
  useEffect(() => {
    if (!placing) return;
    // Escape in an opened folder closes the folder alone.
    const esc = (e: KeyboardEvent) => e.key === 'Escape' && !shown && setPlacing(false);
    window.addEventListener('keydown', esc);
    return () => window.removeEventListener('keydown', esc);
  }, [placing, shown]);
  const draw = (id: string, p: MenuEntry, w: number, h: number, corner: ReactNode) => {
    const cover = dark ? p.cover_dark || p.cover : p.cover || p.cover_dark;
    const asks = p.draw;
    // Deki makes the look of a module's widget, a skin, on the owner's word.
    const ask = placing && asks && (
      <Button size="compact-xs" variant="default" className={s.draw} leftSection={<IconSparkles size={13} />} data-widget-draw
        onClick={() => void press(undefined, asks, { screen: JSON.stringify({ screen: 'apps', project: id, size: `${w}x${h}` }) }).then((r) => { if (r.error) notifyError(r.error, asks.label); })}>
        {asks.label}
      </Button>
    );
    const extra = <>{ask}{corner}</>;
    // A module whose node is off is dimmed as waiting for it.
    const waits: Record<string, string> = p.waits ? { 'data-waits': p.waits } : {};
    const waitsLine = p.waits && <Text size="xs" fw={600} data-waits-for={p.waits}>{t('Waits for {{node}}', { node: p.waits })}</Text>;
    if (p.widgets?.length) {
      // A module with a widget is its living widget: its head over the surface the engine draws from its skin.
      return (
        <Tile to={open(p)} title={p.title} seed={id} living data={{ 'data-module': id, ...waits }} extra={extra}>
          <Living project={id} size={fits(p.widgets, w, h)} />
          <span className={s.widgetHead}><NamedIcon name={p.icon ?? 'box'} fallback={p.title} size={16} /><Text size="sm" fw={700} lineClamp={1} lh={1.25}>{p.title}</Text></span>
          {waitsLine}
        </Tile>
      );
    }
    return (
      <Tile to={open(p)} title={p.title} cover={cover} color={dark ? p.cover_dark_color || p.cover_color : p.cover_color || p.cover_dark_color}
        seed={id} data={{ 'data-module': id, ...waits }} extra={extra}>
        {!cover && <span className={s.icon} data-app-tile-icon><NamedIcon name={p.icon ?? 'box'} fallback={p.title} size={24} /></span>}
        <Title order={3} className={s.title}>{p.title}</Title>
        {waitsLine}
        <NavStatus m={p} words />
      </Tile>
    );
  };
  return (
    <div className={s.apps} data-apps data-placing={placing || undefined} data-folder-shown={shown ? true : undefined} onPointerDown={down} onPointerUp={stop} onPointerCancel={stop} onPointerMove={drift}
      onContextMenu={(e) => {
        // A long touch is the menu of a link on a phone: here it opens the placing instead.
        if (!(e.target as HTMLElement).closest('[data-cell], [data-folder-item]')) return;
        e.preventDefault();
        stop();
        setPlacing(true);
      }}>
      {saved === EMPTY && <span hidden data-awaits />}
      {placing && (
        <div className={s.placingBar}>
          <Text size="sm" c="dimmed">{t('Drag a card to any cell or onto another to make a folder; its corner and its menu set its size')}</Text>
        </div>
      )}
      <div ref={containerRef} className={s.room} data-cols={cols}>
        {mounted && (
          <GridLayout width={width} layout={cells.map((c) => ({ ...c, minW: least(c.i, cols).w, minH: 1, maxW: cols }))} compactor={OVER}
            gridConfig={{ cols, rowHeight: cell.height, margin: [cell.gap, cell.gap], containerPadding: [0, 0] }}
            dragConfig={{ enabled: placing, threshold: 4, cancel: '[data-card-menu], [data-out], [data-widget-draw]' }}
            resizeConfig={{ enabled: placing, handles: ['se'] }}
            onDrag={(_l, _o, item, _p, e) => { dragged.current = Date.now(); hover(item ? target(item.i, e) : undefined); }}
            onDragStop={(layout, _, item, _p, e) => {
              const at = item && target(item.i, e);
              hover(undefined);
              if (item && at?.dataset.cell) gather(item.i, at.dataset.cell);
              else place(layout, item);
            }}
            onResizeStop={(layout, _, item) => place(layout, item)}>
            {cells.map((c) => {
              const p = menu.projects.find((x) => x.project === c.i);
              if (c.i === TODAY) {
                return (
                  <div key={c.i} data-cell={c.i}>
                    <Tile to={href({ screen: 'cockpit' })} title={t('Today')} seed="cockpit" big cover={of(scene, dark)}
                      color={(dark ? scene?.dark_color : undefined) || scene?.color} art={<CardDeki size={Math.min(phone ? 96 : 150, cell.height * 0.8)} room={room} />}>
                      <span className={s.today}><IconSun size={15} aria-hidden />{t('Today')}
                        <a href={href({ screen: 'settings' })} className={s.todaySettings} aria-label={t('Settings')} title={t('Settings')} data-today-settings><IconSettings size={16} /></a></span>
                      <Widget screen="today" size={`${c.w}x${c.h}`} rest={<Room onHeight={setRoom} />} />
                    </Tile>
                  </div>
                );
              }
              if (c.i.startsWith(FOLDER)) {
                const name = c.i.slice(FOLDER.length);
                return (
                  <div key={c.i} data-cell={c.i}>
                    <FolderTile name={name} modules={menu.projects.filter((m) => inFolder[named(m)] === name)}
                      onOpen={() => { if (Date.now() - dragged.current > 400) setShown(name); }}
                      extra={placing && <CardMenu id={c.i} w={c.w} h={c.h} cols={cols} least={least(c.i, cols)} onSize={resize}
                        folder={name} onRename={(to) => rename(name, to)} onDelete={() => unfold(name)} />} />
                  </div>
                );
              }
              return (
                <div key={c.i} data-cell={c.i}>
                  {p && draw(c.i, p, c.w, c.h, placing && <CardMenu id={c.i} w={c.w} h={c.h} cols={cols} least={least(c.i, cols)} onSize={resize}
                    folders={folders} onFolder={(f) => into(c.i, f)} onHide={() => into(c.i, OFF)} />)}
                </div>
              );
            })}
          </GridLayout>
        )}
      </div>
      <FolderOpen name={shown} placing={placing} modules={menu.projects.filter((m) => shown && inFolder[named(m)] === shown)}
        onOut={out} onClose={() => setShown(undefined)} />
      <div className={s.arrangeDock}>
        <ActionIcon className={s.arrange} size={48} variant={placing ? 'filled' : 'default'} onClick={() => setPlacing(!placing)}
          aria-label={t('Arrange the cards')} aria-pressed={placing} title={t(placing ? 'Done' : 'Arrange the cards')} data-placing-toggle data-placing-done={placing || undefined}>
          {placing ? <IconCheck size={22} /> : <IconPencil size={22} />}
        </ActionIcon>
      </div>
    </div>
  );
}

// OFF is the folder of the modules taken off the home, named in the owner's words where it shows.
const OFF = 'More';

// SIZES are the sizes a card takes from its menu, in cells.
const SIZES: [number, number][] = [[1, 1], [2, 1], [1, 2], [2, 2], [3, 2], [4, 2]];

// CardMenu is the pencil of a card while the owner arranges them: its size, its folder, or off the home; of a folder,
// its name and its delete.
function CardMenu({ id, w, h, cols, least: min, onSize, folders, onFolder, onHide, folder, onRename, onDelete }: {
  id: string; w: number; h: number; cols: number; least: { w: number; h: number }; onSize: (id: string, w: number, h: number) => void;
  folders?: string[]; onFolder?: (folder: string) => void; onHide?: () => void;
  folder?: string; onRename?: (name: string) => void; onDelete?: () => void;
}) {
  const { t } = useTranslation();
  const [name, setName] = useState('');
  const [title, setTitle] = useState(folder ?? '');
  const sizes = SIZES.filter(([sw, sh]) => sw <= cols && sw >= min.w && sh >= min.h);
  return (
    <Menu position="bottom-end" withinPortal shadow="md" closeOnItemClick>
      <Menu.Target>
        <ActionIcon className={s.cardMenu} size={32} variant="default" aria-label={t('Card')} data-card-menu={id}
          onPointerDown={(e) => e.stopPropagation()}><IconDots size={16} /></ActionIcon>
      </Menu.Target>
      <Menu.Dropdown miw={200} data-card-menu-list={id}>
        <Menu.Label>{t('Size')}</Menu.Label>
        <div className={s.sizes}>
          {sizes.map(([sw, sh]) => (
            <Button key={`${sw}x${sh}`} size="compact-xs" variant={sw === w && sh === h ? 'filled' : 'default'} onClick={() => onSize(id, sw, sh)} data-size={`${sw}x${sh}`}
              aria-pressed={sw === w && sh === h} aria-label={t('{{w}} by {{h}} cells', { w: sw, h: sh })}>{sw}×{sh}</Button>
          ))}
        </div>
        {onFolder && (
          <>
            <Menu.Divider />
            <Menu.Label>{t('Into a folder')}</Menu.Label>
            {(folders ?? []).map((f) => <Menu.Item key={f} leftSection={<IconFolder size={15} />} onClick={() => onFolder(f)} data-into={f}>{f === OFF ? t(OFF) : f}</Menu.Item>)}
            <div className={s.newFolder}>
              <TextInput size="xs" placeholder={t('New folder')} aria-label={t('New folder')} value={name} onChange={(e) => setName(e.currentTarget.value)} maxLength={40}
                onKeyDown={(e) => { if (e.key === 'Enter' && name.trim()) onFolder(name.trim()); }} data-new-folder
                rightSection={<ActionIcon size="sm" variant="subtle" disabled={!name.trim()} onClick={() => onFolder(name.trim())} aria-label={t('New folder')}><IconFolderPlus size={14} /></ActionIcon>} />
            </div>
          </>
        )}
        {onHide && <><Menu.Divider /><Menu.Item leftSection={<IconEyeOff size={15} />} onClick={onHide} data-hide>{t('Off the home')}</Menu.Item></>}
        {onRename && (
          <>
            <Menu.Divider />
            <Menu.Label>{t('Rename')}</Menu.Label>
            <div className={s.newFolder}>
              <TextInput size="xs" aria-label={t('Rename')} value={title} onChange={(e) => setTitle(e.currentTarget.value)} maxLength={40}
                onKeyDown={(e) => { if (e.key === 'Enter' && title.trim()) onRename(title.trim()); }} data-rename-folder={folder}
                rightSection={<ActionIcon size="sm" variant="subtle" disabled={!title.trim()} onClick={() => onRename(title.trim())} aria-label={t('Rename')}><IconCheck size={14} /></ActionIcon>} />
            </div>
          </>
        )}
        {onDelete && <><Menu.Divider /><Menu.Item leftSection={<IconFolderX size={15} />} onClick={onDelete} data-delete-folder={folder}>{t('Delete the folder')}</Menu.Item></>}
      </Menu.Dropdown>
    </Menu>
  );
}

// FolderTile is a folder of modules on the home: its name over the modules it holds; a press opens it.
function FolderTile({ name, modules, onOpen, extra }: { name: string; modules: MenuEntry[]; onOpen: () => void; extra?: ReactNode }) {
  const { t } = useTranslation();
  const title = name === OFF ? t(OFF) : name;
  return (
    <div className={s.card} data-card data-surface="card" data-app-tile data-folder={name} style={{ '--hue': hue(FOLDER + name) } as CSSProperties}>
      <button type="button" className={s.open} aria-label={title} onClick={onOpen} data-folder-opens={name} />
      <div className={s.folder}>
        <span className={s.folderHead}><IconFolder size={16} /><Text size="sm" fw={700} truncate>{title}</Text></span>
        <div className={s.folderList}>
          {modules.map((m) => (
            <span key={m.project} className={s.folderRow} data-folder-module={m.project}>
              <NamedIcon name={m.icon ?? 'box'} fallback={m.title} size={16} /><Text size="sm" truncate>{m.title}</Text>
            </span>
          ))}
        </div>
      </div>
      {extra}
    </div>
  );
}

// FolderOpen is a folder opened over the home, its modules each a link; while the owner arranges the cards a module
// comes out to the cell it is dragged to past the folder's edge, or by its button.
function FolderOpen({ name, modules, placing, onOut, onClose }: {
  name?: string; modules: MenuEntry[]; placing: boolean; onOut: (id: string, at?: { x: number; y: number }) => void; onClose: () => void;
}) {
  const { t } = useTranslation();
  const panel = useRef<HTMLDivElement>(null);
  const [drag, setDrag] = useState<{ id: string; x: number; y: number; dx: number; dy: number }>();
  const up = (e: React.PointerEvent) => {
    if (!drag) return;
    setDrag(undefined);
    const r = panel.current?.getBoundingClientRect();
    if (r && (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom)) {
      onClose();
      onOut(drag.id, { x: e.clientX, y: e.clientY });
    }
  };
  const title = name === OFF ? t(OFF) : name;
  return (
    <Modal opened={!!name && modules.length > 0} onClose={onClose} withCloseButton={false} centered size="lg" padding={0}
      styles={{ content: { overflow: 'visible' }, body: { overflow: 'visible' } }}>
      <div ref={panel} className={s.opened} data-folder-open={name} data-placing={placing || undefined} data-dragging={drag ? true : undefined}>
        <div className={s.openedHead}>
          <Title order={3} size="h4">{title}</Title>
          <CloseButton onClick={onClose} aria-label={t('Close')} />
        </div>
        {placing && <Text size="sm" c="dimmed">{t('Drag a card out of the folder to put it on the home')}</Text>}
        <div className={s.openedItems}>
          {modules.map((m) => {
            const id = m.project ?? '';
            const moving = drag?.id === id;
            const body = <><span className={s.openedIcon}><NamedIcon name={m.icon ?? 'box'} fallback={m.title} size={24} /></span><Text size="sm" fw={600} lineClamp={2} ta="center">{m.title}</Text></>;
            if (!placing) return <a key={id} href={open(m)} className={s.openedItem} onClick={onClose} data-folder-item={id}>{body}</a>;
            return (
              <div key={id} className={s.openedItem} data-folder-item={id} data-moving={moving || undefined}
                style={moving ? { translate: `${drag.dx}px ${drag.dy}px` } : undefined}
                onPointerDown={(e) => { e.currentTarget.setPointerCapture(e.pointerId); setDrag({ id, x: e.clientX, y: e.clientY, dx: 0, dy: 0 }); }}
                onPointerMove={(e) => { if (moving) setDrag({ ...drag, dx: e.clientX - drag.x, dy: e.clientY - drag.y }); }}
                onPointerUp={up} onPointerCancel={() => setDrag(undefined)}>
                {body}
                <ActionIcon size="sm" variant="default" className={s.openedOut} onClick={() => onOut(id)} aria-label={t('Out of the folder')} title={t('Out of the folder')}
                  onPointerDown={(e) => e.stopPropagation()} data-out={id}><IconFolderUp size={14} /></ActionIcon>
              </div>
            );
          })}
        </div>
      </div>
    </Modal>
  );
}

// settle keeps the card of id where it is and moves each card it covers to the first free cells from where it stood.
function settle(cells: Cell[], id: string, cols: number): Cell[] {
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
