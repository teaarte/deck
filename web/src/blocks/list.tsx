import { useContext, useEffect, useState, type CSSProperties, type DragEvent, type ReactNode } from 'react';
import { Group, Stack, Text, UnstyledButton } from '@mantine/core';
import { IconAlertCircle, IconArrowRight, IconCheck, IconChevronRight, IconPointFilled } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import s from './list.module.css';
import { Compact } from './Block';
import { formatted, moment, relative, show, tagColor, when } from '../lib/format';
import { useClock } from '../hooks/useClock';
import { ActionIconButton } from '../ui/actions/ActionIconButton';
import { Failed } from '../ui/actions/Failed';
import { usePress } from '../ui/actions/usePress';
import { Actions } from '../ui/actions/Actions';
import { Holding } from '../ui/actions/usePress';
import { actionIcon } from '../ui/actions/ActionButton';
import { useVisibleActions } from '../ui/actions/useVisibleActions';
import { Deki, useMascot } from '../ui/deki/Deki';
import { Cover } from '../ui/Cover';
import { EntityCard } from '../ui/EntityCard';
import { Deadline } from '../ui/Deadline';
import { Details } from '../ui/Details';
import { NamedIcon } from '../ui/NamedIcon';
import { Logo } from '../ui/logo/Logo';
import { QuestionPicker } from '../ui/QuestionPicker';
import { opener, opens as isOpener, rowOpen, site } from '../ui/rowOpen';
import type { Action, Data } from '../lib/catalog.gen';
import { useBlockContext } from '../screen/press';
import { plain } from '../protocol/plain';
import { Virtual } from '../ui/Virtual';
import { glyph } from '../theme/scales';
import { useRoute } from '../app/router';

export type Item = NonNullable<Data['items']>[number];

// list draws items: a title with its icon in the color of its tone, text, meta, time, details, questions and buttons;
// as cards, the cards of entities, a board, one at a time with focus, or chips when no item has words under its title
// and each one button.
export const listPlain = plain<{ cards?: boolean; focus?: boolean; entity?: boolean }>('list', (p, d) => <Listed cards={p.cards} focus={p.focus} entity={p.entity} d={d} />, {
  empty: (p, d) => (p.focus ? <Done text={d.empty} /> : undefined),
  bare: (p, d) => (p.focus ? 'plain' : !p.cards && !p.entity && !d?.board && !!d?.items?.length && d.items.every(chip) ? 'row' : undefined),
});

function Listed({ cards, focus, entity, d }: { cards?: boolean; focus?: boolean; entity?: boolean; d: Data }) {
  const items = d.items ?? [];
  if (entity) return <Items items={items} entity />;
  if (d.board) return <Board board={d.board} items={items} />;
  if (focus) return <Focus items={items} empty={d.empty} />;
  if (!cards && items.every(chip)) return <Chips items={items} />;
  return <Items items={items} cards={cards} />;
}

type BoardData = NonNullable<Data['board']>;

// Board lays the items in lanes of their field, each no higher than the screen; dropping one in a lane presses its
// button whose input is that field with the value of the lane, which on a phone picks the lane itself.
function Board({ board, items }: { board: BoardData; items: Item[] }) {
  const [moved, setMoved] = useState<Record<string, string>>({});
  // refused is why the last move of a card was refused, said beside it back in its lane until closed or moved again.
  const [refused, setRefused] = useState<Record<string, string>>({});
  const unsaid = (id: string) => setRefused(({ [id]: _, ...rest }) => rest);
  useEffect(() => setMoved({}), [items]);
  const shown = items;
  const mover = (it: Item) => it.actions?.find((a) => a.input === board.field);
  const laneOf = (it: Item) => moved[show(it.id)] ?? it.lane ?? '';
  const movable = shown.some((it) => mover(it));
  const drop = (lane: string) => (e: DragEvent) => {
    e.preventDefault();
    const id = e.dataTransfer.getData('text/deck-item');
    const it = shown.find((x) => show(x.id) === id);
    if (!it || !mover(it) || laneOf(it) === lane) return;
    unsaid(id);
    setMoved((m) => ({ ...m, [id]: lane }));
  };
  const back = (id: string, error: string) => {
    setRefused((r) => ({ ...r, [id]: error }));
    setMoved(({ [id]: _, ...rest }) => rest);
  };
  // The one accent of the board is on the first card of the first lane that has one, never on a muted card.
  const lead = board.lanes.flatMap((l) => shown.filter((it) => laneOf(it) === l.value)).find((it) => it.tone !== 'muted');
  return (
    <div className={s.board} data-board={board.field}>
      {board.lanes.filter((l) => movable || shown.some((it) => laneOf(it) === l.value)).map((l) => {
        const here = shown.filter((it) => laneOf(it) === l.value);
        return (
          <div key={l.value} className={s.lane} data-lane={l.value} onDragOver={(e) => e.preventDefault()} onDrop={drop(l.value)}>
            <Group justify="space-between" className={s.laneHead}><Text fw="var(--mantine-font-weight-bold)" size="sm">{l.label}</Text><Text size="xs" c="dimmed">{here.length}</Text></Group>
            {here.map((it, i) => {
              const act = mover(it);
              const line = <Line it={it} quiet={it !== lead} />;
              if (!act) return <div key={show(it.id) || i} className={s.card} data-card={show(it.id)}>{line}</div>;
              return <Moving key={show(it.id) || i} id={show(it.id)} act={act} field={board.field} to={moved[show(it.id)]}
                refused={refused[show(it.id)]} onBack={(e) => back(show(it.id), e)} onSaid={() => unsaid(show(it.id))}>{line}</Moving>;
            })}
          </div>
        );
      })}
    </div>
  );
}

// Moving is a card of a board that moves: dropped in a lane, to, it presses its button with the lane, busy while that
// goes; a refused move puts it back, why beside it there.
function Moving({ id, act, field, to, refused, onBack, onSaid, children }: {
  id: string; act: Action; field: string; to?: string; refused?: string; onBack: (error: string) => void; onSaid: () => void; children: ReactNode;
}) {
  const { send, busy, error, clear } = usePress(act);
  useEffect(() => {
    if (to) void send({ [field]: to }).then((r) => { if (r?.error) onBack(r.error); });
  }, [to]);
  return (
    <Failed error={error || refused || ''} onClose={() => { clear(); onSaid(); }}>
      <div className={s.card} draggable data-card={id} aria-busy={busy || undefined}
        onDragStart={(e) => e.dataTransfer.setData('text/deck-item', id)}>{children}</div>
    </Failed>
  );
}

function Items({ items, cards, entity }: { items: Item[]; cards?: boolean; entity?: boolean }) {
  // Items look alike: when one wears a cover, one without gets the placeholder of its letter; a line wears it small.
  const lettered = items.some((it) => it.cover);
  const line = entity ? (it: Item, i: number) => <EntityCard key={show(it.id) || i} it={it} head={<EntityHead it={it} />} quiet={i > 0} />
    : (it: Item, i: number) => <Line key={show(it.id) || i} it={it} quiet={i > 0} lettered={lettered} small={!cards} />;
  cards = cards || entity;
  if (items.some((it) => it.group)) return <Groups items={items} cards={cards} line={line} />;
  if (cards) return <div className={s.cards} data-cards>{items.map(line)}</div>;
  return <Virtual items={items} row={56} gap={0} className={s.items} render={line} />;
}

// Groups are the items under the heading of their group, which the server put together.
function Groups({ items, cards, line }: { items: Item[]; cards?: boolean; line: (it: Item, i: number) => React.ReactNode }) {
  const groups: { name: string; items: Item[] }[] = [];
  items.forEach((it) => {
    const name = it.group ?? '';
    if (groups.at(-1)?.name !== name) groups.push({ name, items: [] });
    groups.at(-1)!.items.push(it);
  });
  return (
    <Stack gap="md" data-groups>
      {groups.map((g, gi) => (
        <section key={g.name || gi} data-group={g.name}>
          {g.name && <Text size="sm" fw="var(--mantine-font-weight-bold)" className={s.groupHead} data-group-head>{g.name}</Text>}
          <div className={cards ? s.cards : s.items} data-cards={cards || undefined}>{g.items.map(line)}</div>
        </section>
      ))}
    </Stack>
  );
}

const key = (it: Item) => show(it.id);

// Focus shows the items one at a time over the edges of the next two: the one the address names first, Later puts the
// one shown last on this device, and one whose press that holds went through steps aside.
function Focus({ items, empty }: { items: Item[]; empty?: string }) {
  const { t } = useTranslation();
  const first = useRoute().params?.focus;
  const [later, setLater] = useState<string[]>([]);
  const [held, setHeld] = useState<string[]>([]);
  useEffect(() => setHeld((h) => h.filter((k) => items.some((it) => key(it) === k))), [items]);
  const live = items.filter((it) => !held.includes(key(it)));
  const named = [...live.filter((it) => key(it) === first), ...live.filter((it) => key(it) !== first)];
  const order = [...named.filter((it) => !later.includes(key(it))), ...later.flatMap((k) => live.filter((it) => key(it) === k))];
  const it = order[0];
  if (!it) return <Done text={empty} />;
  const hold = (k: string) => () => setHeld((h) => [...h, k]);
  const next = order.length > 1 ? () => setLater([...later.filter((k) => k !== key(it)), key(it)]) : undefined;
  return (
    <div className={s.stack} data-focus data-left={order.length}>
      {order.length > 2 && <div className={s.edge} data-edge="2" />}
      {order.length > 1 && <div className={s.edge} data-edge="1" />}
      <div className={s.focusCard} key={key(it)} data-focus-card={key(it)}>
        <Group justify="space-between" gap="xs" className={s.focusHead}>
          <Text size="xs" fw="var(--mantine-font-weight-bold)" className={s.kind} data-kind>{it.kind}</Text>
          <Text size="xs" fw="var(--mantine-font-weight-medium)" c="dimmed" data-of>{t('{{n}} of {{of}}', { n: 1, of: order.length })}</Text>
        </Group>
        <Holding.Provider value={hold(key(it))}>
          <Line it={it} big max={5} later={next} />
        </Holding.Provider>
      </div>
    </div>
  );
}

// ART is Deki's height in a focus list with nothing left, a size of art, not of the scales.
const ART = 150;

// Done is a focus list with nothing left: Deki at rest and its empty text.
function Done({ text }: { text?: string }) {
  const { t } = useTranslation();
  const mascot = useMascot();
  return (
    <Stack align="center" gap="xs" className={s.done} data-focus-done>
      {mascot && <Deki pose="done" size={ART} />}
      <Text size="xl" fw="var(--mantine-font-weight-bold)" ta="center">{text || t('Nothing here')}</Text>
    </Stack>
  );
}

// chip is an item drawn as a chip: no words under its title and one button beside its way to open.
const chip = (it: Item) => !it.text && !it.meta && !it.cron?.length && !it.questions && (it.actions ?? []).filter((a) => !isOpener(it.actions)(a)).length === 1;

// Chips are items in a row: what runs, each with its icon, how long and its one button, such as Stop.
function Chips({ items }: { items: Item[] }) {
  return <div className={s.chips} data-chips>{items.map((it, i) => <Chip key={key(it) || i} it={it} />)}</div>;
}

function Chip({ it }: { it: Item }) {
  const ctx = useBlockContext();
  const [act] = useVisibleActions((it.actions ?? []).filter((a) => !isOpener(it.actions)(a)));
  return (
    <div className={s.chip} data-chip data-tone={it.tone} title={it.details} {...rowOpen(it.actions, ctx)}>
      {it.icon && <span className={s.chipIcon}><NamedIcon name={it.icon} fallback={it.title} size="sm" /></span>}
      <Text size="sm" fw="var(--mantine-font-weight-medium)" truncate>{it.title}</Text>
      {site(opener(it.actions)?.url) && <Text size="xs" c="dimmed" truncate data-site>{site(opener(it.actions)?.url)}</Text>}
      {it.marks?.map((m, i) => <Pill key={i} mark={m} />)}
      {it.since && <Since at={it.since} />}
      {act && <ActionIconButton act={act} icon={actionIcon(act)} variant="default" />}
    </div>
  );
}

// TONES are the icons of a tone for a line without its own icon, so a tone is not color alone; warn is a dot, no error.
const TONES: Record<string, typeof IconCheck> = { ok: IconCheck, warn: IconPointFilled, error: IconAlertCircle };

// mark is the icon of a line: its own, else that of its tone, so a tone is not color alone.
function mark(it: Item) {
  const Tone = it.tone ? TONES[it.tone] : undefined;
  if (it.logo) return <span className={s.itemIcon} data-logo-of={it.logo}><Logo names={it.logo} size="sm" /></span>;
  return it.icon ? <span className={s.itemIcon}><NamedIcon name={it.icon} fallback={it.title} size="sm" /></span>
    : Tone ? <span className={s.itemIcon} data-tone-icon><Tone {...glyph('sm')} /></span> : null;
}

// Line is one item of a list; later is the way to put it last, in a focus list.
export function Line({ it, big, quiet, max, later, lettered, small }: { it: Item; big?: boolean; quiet?: boolean; max?: number; later?: () => void; lettered?: boolean; small?: boolean }) {
  const { t } = useTranslation();
  const ctx = useBlockContext();
  const compact = useContext(Compact);
  const answer = it.questions ? it.actions?.find((a) => a.input) : undefined;
  const own = isOpener(it.actions);
  // The button that opens goes: a click on the line opens it, the chevron at its end says so.
  // A mark with the icon of a button of its item is that button, drawn as a badge beside the title.
  const badge = (m: Mark) => (m.icon ? it.actions?.find((a) => a.icon === m.icon && a !== answer && !own(a)) : undefined);
  const badges = (it.marks ?? []).map(badge).filter((a) => !!a);
  const rest = (it.actions ?? []).filter((a) => a !== answer && !own(a) && !badges.includes(a));
  const opens = rowOpen(it.actions, ctx);
  const until = (it.actions ?? []).map((a) => a.until).filter(Boolean).sort()[0];
  const thumb = small && (it.cover || lettered);
  // The schedules of a line are said in words before its meta; a line that opens a site says its host after it.
  const meta = [...(it.cron ?? []).map((c) => formatted(c, { format: 'cron' })), it.meta, site(opener(it.actions)?.url)].filter(Boolean).join(' · ');
  const marked = thumb ? (
    <span className={s.thumb} data-thumb>
      {it.cover ? <Cover cover={it.cover} className={s.thumbCover} /> : <Letter title={it.title} className={s.thumbCover} />}
    </span>
  ) : mark(it);
  const since = it.since ? when(it.since) : undefined;
  return (
    <div className={s.item} data-item data-tone={it.tone} data-compact={compact || undefined} data-big={big || undefined} data-marked={marked ? true : undefined}
      title={since && moment(since)} {...opens}>
      {!small && (it.cover ? <Cover cover={it.cover} className={s.cover} /> : lettered && <Letter title={it.title} className={s.cover} />)}
      <Group gap="xs" wrap="nowrap" align="flex-start" className={s.head}>
        {marked}
        <Stack gap="3xs" miw={0} className={`deck-grow ${s.body}`}>
          <Group gap="xs" wrap="wrap" className={s.titleRow}>
            <Text className={s.itemTitle}>{it.title}</Text>
            {it.marks?.map((m, i) => {
              const act = badge(m);
              return act ? <Badged key={i} mark={m} act={act} /> : <Pill key={i} mark={m} />;
            })}
          </Group>
          {it.text && <Text size="sm" c="var(--deck-text-2)" className="deck-pre">{it.text}</Text>}
          {(meta || it.since || until) && (
            <Group gap="xs" wrap="wrap">
              {until && <Deadline until={until} />}
              {it.since && <Since at={it.since} />}
              {meta && <Text size="xs" c="dimmed" className={s.meta}>{meta}</Text>}
            </Group>
          )}
          {!!it.logos?.length && <Logos names={it.logos} />}
        </Stack>
        {'onClick' in opens && <span className={s.opensMark} aria-hidden><IconChevronRight {...glyph('sm')} /></span>}
      </Group>
      <div className={s.under}>
        {it.details && <Details text={it.details} />}
        {it.questions && <QuestionPicker questions={it.questions} act={answer} quiet={quiet} />}
        {later ? (
          <Group gap="xs" wrap="wrap">
            <Actions actions={rest} max={max ?? 4} quiet={quiet} />
            <UnstyledButton className={s.later} onClick={later} data-later>{t('Later')}<IconArrowRight {...glyph('sm')} /></UnstyledButton>
          </Group>
        ) : <Actions actions={rest} max={max ?? (big ? 4 : 3)} quiet={quiet} />}
      </div>
    </div>
  );
}

// EntityHead is the top of an entity's card: its icon, name and marks, its state and what it serves.
function EntityHead({ it }: { it: Item }) {
  const meta = [it.meta, site(opener(it.actions)?.url)].filter(Boolean).join(' · ');
  return (
    <Group gap="xs" wrap="nowrap" align="flex-start" data-entity-head>
      {mark(it)}
      <Stack gap="3xs" miw={0} className="deck-grow">
        <Group gap="xs" wrap="wrap" className={s.titleRow}>
          <Text className={s.itemTitle}>{it.title}</Text>
          {it.marks?.map((m, i) => <Pill key={i} mark={m} />)}
        </Group>
        {it.text && <Text size="sm" c="var(--deck-text-2)" className="deck-pre" data-state>{it.text}</Text>}
        {(meta || it.since) && (
          <Group gap="xs" wrap="wrap">
            {it.since && <Since at={it.since} />}
            {meta && <Text size="xs" c="dimmed" className={s.meta}>{meta}</Text>}
          </Group>
        )}
        {!!it.logos?.length && <Logos names={it.logos} />}
      </Stack>
    </Group>
  );
}

// Since is how long ago the time a line counts from was, kept fresh.
function Since({ at, inline }: { at: string; inline?: boolean }) {
  const now = useClock(1000);
  const d = when(at);
  if (!d) return null;
  if (inline) return <span data-since>{relative(d, now)}</span>;
  return <Text size="xs" c="dimmed" className={s.meta} data-since>{relative(d, now)}</Text>;
}

// Logos is a row of the marks of the models a line names, such as those an account serves; one it does not know is left out.
function Logos({ names }: { names: string[] }) {
  return (
    <div className={s.logos} data-logos title={names.join(', ')}>
      {names.map((n) => <Logo key={n} names={n} size="sm" letter={false} />)}
    </div>
  );
}

type Mark = NonNullable<Item['marks']>[number];

// Pill is a small label beside the title of a line: a host a run reaches with its icon, a login with its mark; one
// of a limit fills as a bar by the share of it used.
function Pill({ mark }: { mark: Mark }) {
  const bar = typeof mark.used === 'number' ? { '--used': `${mark.used}%` } as CSSProperties : undefined;
  return (
    <span className={s.pill} data-pill={mark.text} data-used={mark.used} data-full={(mark.used ?? 0) >= 90 || undefined} style={bar}
      role={bar ? 'meter' : undefined} aria-valuenow={mark.used} aria-valuemin={bar ? 0 : undefined} aria-valuemax={bar ? 100 : undefined}>
      {mark.logo ? <Logo names={mark.logo} size="xs" /> : mark.icon ? <NamedIcon name={mark.icon} fallback={mark.text} size="xs" /> : null}
      <span className={s.pillText}>{mark.text}</span>
    </span>
  );
}

// Badged is a mark that presses its button, such as the secrets of a module that open their form.
function Badged({ mark, act }: { mark: Mark; act: Action }) {
  const { label, send, busy, error, clear } = usePress(act);
  return (
    <Failed error={error} onClose={clear}>
      <UnstyledButton className={s.pill} data-pill={mark.text} data-badge={act.icon} aria-label={label} title={label} disabled={busy}
        onClick={(e) => { e.stopPropagation(); void send(); }}>
        {mark.icon && <NamedIcon name={mark.icon} fallback={mark.text} size="xs" />}
        <span className={s.pillText}>{mark.text}</span>
      </UnstyledButton>
    </Failed>
  );
}

// Letter stands for the cover of an item without one: the first letter of its title on a color of its name, drawn
// by CSS so it is no text of the item.
function Letter({ title, className }: { title: string; className: string }) {
  const color = tagColor(title);
  return (
    <span className={`${className} ${s.letter}`} data-letter={[...title.trim()][0]?.toUpperCase() ?? '?'} aria-hidden
      style={{ color: `var(--mantine-color-${color}-7)`, background: `var(--mantine-color-${color}-light)` }} />
  );
}
