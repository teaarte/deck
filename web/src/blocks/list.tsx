import { useContext, useEffect, useState, type DragEvent } from 'react';
import { Group, Stack, Text, UnstyledButton } from '@mantine/core';
import { IconAlertCircle, IconAlertTriangle, IconArrowRight, IconCheck, IconChevronRight } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import s from './list.module.css';
import { relative, show, tagColor, when } from '../lib/format';
import { useClock } from '../hooks/useClock';
import { ActionButton } from '../ui/actions/ActionButton';
import { ActionIconButton } from '../ui/actions/ActionIconButton';
import { usePress } from '../ui/actions/usePress';
import { Actions } from '../ui/actions/Actions';
import { Holding } from '../ui/actions/undo';
import { actionIcon } from '../ui/actions/ActionButton';
import { useVisibleActions } from '../ui/actions/useVisibleActions';
import { Deki, useMascot } from '../ui/deki/Deki';
import { Cover } from '../ui/Cover';
import { Deadline } from '../ui/Deadline';
import { Details } from '../ui/Details';
import { NamedIcon } from '../ui/NamedIcon';
import { Logo } from '../ui/logo/Logo';
import { QuestionPicker } from '../ui/QuestionPicker';
import { opener, opens as isOpener, rowOpen } from '../ui/rowOpen';
import type { Action, Data } from '../lib/catalog.gen';
import { press, useBlockContext } from '../screen/press';
import { Fit } from './around';
import { blockImpl } from './blockImpl';
import { plain } from '../protocol/plain';
import { Virtual } from '../ui/Virtual';
import { locale } from '../lib/i18n';
import { useRoute } from '../app/router';

export type Item = NonNullable<Data['items']>[number];

// list draws items: a title with its icon in the color of its tone, text, meta, time, details, questions and buttons;
// as cards, a board, one at a time with focus, or chips when no item has words under its title and each one button.
export const listPlain = plain<{ cards?: boolean; focus?: boolean }>('list', (p, d) => <Listed cards={p.cards} focus={p.focus} d={d} />, {
  empty: (p, d) => (p.focus ? <Done text={d.empty} /> : undefined),
  bare: (p, d) => (p.focus ? 'plain' : !p.cards && !d?.board && !!d?.items?.length && d.items.every(chip) ? 'row' : undefined),
});
export const list = blockImpl(listPlain);

function Listed({ cards, focus, d }: { cards?: boolean; focus?: boolean; d: Data }) {
  const fit = useContext(Fit);
  const items = d.items ?? [];
  if (fit) return <div data-fit-lines>{items.map((it, i) => <FitLine key={show(it.id) || i} it={it} />)}</div>;
  if (d.board) return <Board board={d.board} items={items} />;
  if (focus) return <Focus items={items} empty={d.empty} />;
  if (!cards && items.every(chip)) return <Chips items={items} />;
  return <Items items={items} cards={cards} />;
}

type BoardData = NonNullable<Data['board']>;

// Board lays the items in lanes of their field, each no higher than the screen; dropping one in a lane presses its
// button whose input is that field with the value of the lane, which on a phone picks the lane itself.
function Board({ board, items }: { board: BoardData; items: Item[] }) {
  const ctx = useBlockContext();
  const [moved, setMoved] = useState<Record<string, string>>({});
  useEffect(() => setMoved({}), [items]);
  const shown = items;
  const mover = (it: Item) => it.actions?.find((a) => a.input === board.field && a.command);
  const laneOf = (it: Item) => moved[show(it.id)] ?? it.lane ?? '';
  const movable = shown.some((it) => mover(it));
  const drop = (lane: string) => (e: DragEvent) => {
    e.preventDefault();
    const id = e.dataTransfer.getData('text/deck-item');
    const it = shown.find((x) => show(x.id) === id);
    const act = it && mover(it);
    if (!it || !act || laneOf(it) === lane) return;
    setMoved((m) => ({ ...m, [id]: lane }));
    void press(ctx, act, { [board.field]: lane }).then((r) => {
      if (r.error) setMoved((m) => {
        const { [id]: _, ...rest } = m;
        return rest;
      });
    });
  };
  // The one accent of the board is on the first card of the first lane that has one, never on a muted card.
  const lead = board.lanes.flatMap((l) => shown.filter((it) => laneOf(it) === l.value)).find((it) => it.tone !== 'muted');
  return (
    <div className={s.board} data-board={board.field}>
      {board.lanes.filter((l) => movable || shown.some((it) => laneOf(it) === l.value)).map((l) => {
        const here = shown.filter((it) => laneOf(it) === l.value);
        return (
          <div key={l.value} className={s.lane} data-lane={l.value} onDragOver={(e) => e.preventDefault()} onDrop={drop(l.value)}>
            <Group justify="space-between" className={s.laneHead}><Text fw={700} size="sm">{l.label}</Text><Text size="xs" c="dimmed">{here.length}</Text></Group>
            {here.map((it, i) => (
              <div key={show(it.id) || i} className={s.card} draggable={!!mover(it)} data-card={show(it.id)}
                onDragStart={(e) => e.dataTransfer.setData('text/deck-item', show(it.id))}>
                <Line it={it} quiet={it !== lead} />
              </div>
            ))}
          </div>
        );
      })}
    </div>
  );
}

function Items({ items, cards }: { items: Item[]; cards?: boolean }) {
  const line = (it: Item, i: number) => <Line key={show(it.id) || i} it={it} quiet={i > 0} />;
  if (items.some((it) => it.group)) return <Groups items={items} cards={cards} line={line} />;
  if (cards) {
    // Cards look alike: when one wears a cover, one without gets the placeholder of its letter.
    const lettered = items.some((it) => it.cover);
    const card = (it: Item, i: number) => <Line key={show(it.id) || i} it={it} quiet={i > 0} lettered={lettered} />;
    return <div className={s.cards} data-cards>{items.map(card)}</div>;
  }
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
          {g.name && <Text size="sm" fw={700} className={s.groupHead} data-group-head>{g.name}</Text>}
          <div className={cards ? s.cards : s.items} data-cards={cards || undefined}>{g.items.map(line)}</div>
        </section>
      ))}
    </Stack>
  );
}

const key = (it: Item) => show(it.id);

// Focus shows the items one at a time, the next two edges behind it: the one the address names first, Later puts the
// one shown last on this device, and one whose press waits to go steps aside until it goes or is taken back.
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
  const hold = (k: string) => (on: boolean) => setHeld((h) => (on ? [...h, k] : h.filter((x) => x !== k)));
  const next = order.length > 1 ? () => setLater([...later.filter((k) => k !== key(it)), key(it)]) : undefined;
  return (
    <div className={s.stack} data-focus data-left={order.length}>
      <div className={s.focusCard} key={key(it)} data-focus-card={key(it)}>
        <Group justify="space-between" gap="xs" className={s.focusHead}>
          <Text size="xs" fw={700} className={s.kind} data-kind>{it.kind}</Text>
          <Text size="xs" fw={600} c="dimmed" data-of>{t('{{n}} of {{of}}', { n: 1, of: order.length })}</Text>
        </Group>
        <Holding.Provider value={hold(key(it))}>
          <Line it={it} big max={5} later={next} />
        </Holding.Provider>
      </div>
      {order.length > 1 && <div className={s.edge} data-edge="1" />}
      {order.length > 2 && <div className={s.edge} data-edge="2" />}
    </div>
  );
}

// Done is a focus list with nothing left: Deki at rest and its empty text.
function Done({ text }: { text?: string }) {
  const { t } = useTranslation();
  const mascot = useMascot();
  return (
    <Stack align="center" gap="xs" className={s.done} data-focus-done>
      {mascot && <Deki pose="done" size={150} />}
      <Text fz={20} fw={700} ta="center">{text || t('Nothing here')}</Text>
    </Stack>
  );
}

// chip is an item drawn as a chip: no words under its title and one button beside its way to open.
const chip = (it: Item) => !it.text && !it.meta && !it.questions && (it.actions ?? []).filter((a) => !isOpener(it.actions)(a)).length === 1;

// Chips are items in a row: what runs, each with its icon, how long and its one button, such as Stop.
function Chips({ items }: { items: Item[] }) {
  return <div className={s.chips} data-chips>{items.map((it, i) => <Chip key={key(it) || i} it={it} />)}</div>;
}

function Chip({ it }: { it: Item }) {
  const ctx = useBlockContext();
  const [act] = useVisibleActions((it.actions ?? []).filter((a) => !isOpener(it.actions)(a)));
  return (
    <div className={s.chip} data-chip data-tone={it.tone} title={it.details} {...rowOpen(it.actions, ctx)}>
      {it.icon && <span className={s.chipIcon}><NamedIcon name={it.icon} fallback={it.title} size={15} /></span>}
      <Text size="sm" fw={600} truncate>{it.title}</Text>
      {it.marks?.map((m, i) => <Pill key={i} mark={m} />)}
      {it.since && <Since at={it.since} />}
      {act && <ActionIconButton act={act} icon={actionIcon(act)} variant="default" />}
    </div>
  );
}

// TONES are the icons of a tone for a line without its own icon, so a tone is not color alone.
const TONES: Record<string, typeof IconCheck> = { ok: IconCheck, warn: IconAlertTriangle, error: IconAlertCircle };

// mark is the icon of a line: its own, else that of its tone, so a tone is not color alone.
function mark(it: Item) {
  const Tone = it.tone ? TONES[it.tone] : undefined;
  if (it.logo) return <span className={s.itemIcon} data-logo-of={it.logo}><Logo names={it.logo} size={18} /></span>;
  return it.icon ? <span className={s.itemIcon}><NamedIcon name={it.icon} fallback={it.title} size={17} /></span>
    : Tone ? <span className={s.itemIcon} data-tone-icon><Tone size={17} /></span> : null;
}

// lineOpen is the press of a line of a card, which is no stop of the keyboard: the card is the link.
const lineOpen = (actions: Item['actions'], ctx: ReturnType<typeof useBlockContext>) => {
  const { tabIndex: _, role: __, onKeyDown: ___, ...click } = rowOpen(actions, ctx) as Record<string, unknown>;
  return click;
};

// FitLine is an item in a widget: one line of its title and one of its time, text and meta, its first button beside
// them, words cut at the end rather than wrapped; a narrow line shows the button as its icon.
function FitLine({ it }: { it: Item }) {
  const ctx = useBlockContext();
  const open = opener(it.actions);
  // A plain open button goes, as on a screen; a line of a card is no button of its own, so the opener stays.
  // A yes needs what it allows in sight: a line that cuts its text, one of many lines or long, offers none.
  const cut = !!it.text && (it.text.includes('\n') || it.text.length > 80);
  const [act] = useVisibleActions((it.actions ?? []).filter((a) => (!a.input || a.primary) && !(a === open && a.verb === 'open' && !a.primary)
    && !(cut && a.verb?.startsWith('allow'))));
  const under = [it.text, it.meta].filter(Boolean).join(' · ');
  return (
    <div className={s.fitLine} data-item data-tone={it.tone} {...lineOpen(it.actions, ctx)}>
      {it.cover ? <Cover cover={it.cover} className={s.fitCover} /> : mark(it)}
      <div className={s.fitWords}>
        <Text fw={600} size="sm" truncate className={s.fitTitle}>{it.title}</Text>
        {(it.since || under) && (
          <Text size="xs" truncate className={`${s.meta} ${s.fitUnder}`}>
            {it.since && <Since at={it.since} inline />}{it.since && under ? ' · ' : ''}{under}
          </Text>
        )}
      </div>
      {act && (
        <span className={s.fitAct}>
          <span className={s.fitWide}><ActionButton act={act} quiet /></span>
          <span className={s.fitNarrow}><ActionIconButton act={act} icon={actionIcon(act)} variant="default" /></span>
        </span>
      )}
    </div>
  );
}

// Line is one item of a list; later is the way to put it last, in a focus list.
export function Line({ it, big, quiet, max, later, lettered }: { it: Item; big?: boolean; quiet?: boolean; max?: number; later?: () => void; lettered?: boolean }) {
  const { t } = useTranslation();
  const ctx = useBlockContext();
  const answer = it.questions ? it.actions?.find((a) => a.input) : undefined;
  const own = isOpener(it.actions);
  // The button that opens goes: a click on the line opens it, the chevron at its end says so.
  // A mark with the icon of a button of its item is that button, drawn as a badge beside the title.
  const badge = (m: Mark) => (m.icon ? it.actions?.find((a) => a.icon === m.icon && a !== answer && !own(a)) : undefined);
  const badges = (it.marks ?? []).map(badge).filter((a) => !!a);
  const rest = (it.actions ?? []).filter((a) => a !== answer && !own(a) && !badges.includes(a));
  const opens = rowOpen(it.actions, ctx);
  const until = (it.actions ?? []).map((a) => a.until).filter(Boolean).sort()[0];
  const marked = mark(it);
  return (
    <div className={s.item} data-item data-tone={it.tone} data-big={big || undefined} data-marked={marked ? true : undefined}
      title={it.since ? when(it.since)?.toLocaleString(locale()) : undefined} {...opens}>
      {it.cover ? <Cover cover={it.cover} className={s.cover} /> : lettered && <Letter title={it.title} />}
      <Group gap={12} wrap="nowrap" align="flex-start">
        {marked}
        <Stack gap={2} miw={0} className="deck-grow">
          <Group gap={6} wrap="wrap" className={s.titleRow}>
            <Text fw={600} lh={1.35} className={s.itemTitle}>{it.title}</Text>
            {it.marks?.map((m, i) => {
              const act = badge(m);
              return act ? <Badged key={i} mark={m} act={act} /> : <Pill key={i} mark={m} />;
            })}
          </Group>
          {it.text && <Text size="sm" c="var(--deck-text-2)" lh={1.45} className="deck-pre">{it.text}</Text>}
          {(it.meta || it.since || until) && (
            <Group gap={8} wrap="wrap" mt={2}>
              {until && <Deadline until={until} />}
              {it.since && <Since at={it.since} />}
              {it.meta && <Text size="xs" c="dimmed" className={s.meta}>{it.meta}</Text>}
            </Group>
          )}
        </Stack>
        {'onClick' in opens && <IconChevronRight size={18} className={s.opensMark} aria-hidden />}
      </Group>
      <div className={s.under}>
        {it.details && <Details text={it.details} />}
        {it.parts && it.parts.length > 0 && (
          <Stack gap={6} data-parts>
            {it.parts.map((p) => <Part key={show(p.id)} part={p} />)}
          </Stack>
        )}
        {it.questions && <QuestionPicker questions={it.questions} act={answer} quiet={quiet} />}
        {later ? (
          <Group gap={6} wrap="wrap">
            <Actions actions={rest} max={max ?? 4} quiet={quiet} />
            <UnstyledButton className={s.later} onClick={later} data-later>{t('Later')}<IconArrowRight size={14} /></UnstyledButton>
          </Group>
        ) : <Actions actions={rest} max={max ?? (big ? 4 : 3)} quiet={quiet} />}
      </div>
    </div>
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

type Mark = NonNullable<Item['marks']>[number];

// Pill is a small label beside the title of a line: a host a run reaches with its icon, a login with its mark.
function Pill({ mark }: { mark: Mark }) {
  return (
    <span className={s.pill} data-pill={mark.text}>
      {mark.logo ? <Logo names={mark.logo} size={13} /> : mark.icon ? <NamedIcon name={mark.icon} fallback={mark.text} size={13} /> : null}
      <span className={s.pillText}>{mark.text}</span>
    </span>
  );
}

// Badged is a mark that presses its button, such as the secrets of a module that open their form.
function Badged({ mark, act }: { mark: Mark; act: Action }) {
  const { label, send, busy } = usePress(act);
  return (
    <UnstyledButton className={s.pill} data-pill={mark.text} data-badge={act.icon} aria-label={label} title={label} disabled={busy}
      onClick={(e) => { e.stopPropagation(); void send(); }}>
      {mark.icon && <NamedIcon name={mark.icon} fallback={mark.text} size={13} />}
      <span className={s.pillText}>{mark.text}</span>
    </UnstyledButton>
  );
}

// Letter stands for the cover of a card without one: the first letter of its title on a color of its name.
function Letter({ title }: { title: string }) {
  const color = tagColor(title);
  return (
    <span className={`${s.cover} ${s.letter}`} data-letter aria-hidden
      style={{ color: `var(--mantine-color-${color}-7)`, background: `var(--mantine-color-${color}-light)` }}>
      {[...title.trim()][0]?.toUpperCase() ?? '?'}
    </span>
  );
}

// Part is a part of an item with buttons of its own, such as one request of a work: a press of its own that waits
// steps the part aside, not the item, until it goes or is taken back.
function Part({ part }: { part: NonNullable<Item['parts']>[number] }) {
  const [held, setHeld] = useState(false);
  if (held) return null;
  return (
    <div className={s.part} data-part={show(part.id)}>
      <Text fw={600} size="sm">{part.title}</Text>
      {part.text && <Text size="xs" c="var(--deck-text-2)" className="deck-pre">{part.text}</Text>}
      <Holding.Provider value={setHeld}>
        <Actions actions={part.actions} max={3} quiet />
      </Holding.Provider>
    </div>
  );
}
