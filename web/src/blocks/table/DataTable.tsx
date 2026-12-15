import { Fragment, useContext, useLayoutEffect, useRef, useState } from 'react';
import { ActionIcon, Group, Pagination, Select, Table, Text, TextInput, UnstyledButton } from '@mantine/core';
import { IconArrowDown, IconArrowUp, IconChevronRight, IconSearch, IconSelector } from '@tabler/icons-react';
import { useElementSize } from '@mantine/hooks';
import { useTranslation } from 'react-i18next';
import s from './table.module.css';
import { show, text, type Shown } from '../../lib/format';
import { usePhone } from '../../hooks/usePhone';
import { Actions } from '../../ui/actions/Actions';
import { ActionsMenu } from '../../ui/actions/ActionsMenu';
import { opener as openerOf, opens as isOpener, rowOpen, site } from '../../ui/rowOpen';
import { Value } from '../../ui/Value';
import { InWindow } from '../../ui/Window';
import { NamedIcon } from '../../ui/NamedIcon';
import { Logo } from '../../ui/logo/Logo';
import { useBlockContext } from '../../screen/press';
import { Cell } from './Cell';
import { Pick } from './Pick';
import { useTableView, type Row } from './useTableView';
import { glyph } from '../../theme/scales';

type Column = Shown & { label: string; pick?: string };

const SIZES = ['10', '25', '50', '100'];
// MAIN is how many columns a row shows in its line, first by their order; the rest open under it.
const MAIN = { desktop: 4, phone: 2 };
// NARROW is the widest a table needs; narrower, as in a half-width block, it wraps and keeps a row's buttons in "…".
const NARROW = 720;

const empty = (v: unknown) => text(v).trim() === '' || (Array.isArray(v) && v.length === 0);

// DataTable is a table block: the first columns in each line, the rest and the long texts in the row opened under
// it, no column every row leaves empty, its own search unless deck searches it, sort, pages, the buttons of each row.
export function DataTable({ columns, rows: fresh, searched }: { columns: Column[]; rows: Row[]; searched?: boolean }) {
  const { t } = useTranslation();
  const phone = usePhone();
  const [over, setOver] = useState(false);
  const rows = useSteady(fresh, over);
  const v = useTableView(rows);
  const { ref, width } = useElementSize();
  // A window's table is not a half-width block: its row keeps its buttons in sight; it scrolls in the window's place.
  const windowed = useContext(InWindow);
  const narrow = !phone && width > 0 && width < NARROW && !windowed;
  const ctx = useBlockContext();
  const [opened, setOpened] = useState<Record<string, boolean>>({});
  const pickOf = (r: Row, j: number) => columns[j]?.pick && r.actions?.find((a) => a.pick === columns[j].pick);
  // A row's buttons but its picks and its opener, which a click on the row presses.
  const own = (r: Row) => r.actions?.filter((a) => (!a.pick || !columns.some((c) => c.pick === a.pick)) && !isOpener(r.actions)(a));
  const acts = rows.some((r) => own(r)?.length);
  const shown = columns.map((_, j) => j).filter((j) => rows.some((r) => !empty(r.cells[j]) || pickOf(r, j) || !empty(r.details?.[j])));
  const main = shown.slice(0, phone ? MAIN.phone : MAIN.desktop);
  const rest = shown.slice(main.length);
  const more = (r: Row) => rest.some((j) => !empty(r.cells[j]) || pickOf(r, j)) || shown.some((j) => !empty(r.details?.[j]));
  const opens = rows.some(more);
  const head = useKeptWidths(main.join(',') + (opens ? '+' : '') + width);
  const cell = (r: Row, j: number) => {
    const pick = pickOf(r, j);
    if (pick) return <Pick act={pick} value={r.cells[j]} logo={columns[j]?.format === 'logo'} />;
    const value = <Value v={r.cells[j]} s={columns[j] ?? {}} tone={r.tones?.[j]} hint={columns[j]?.format === 'tag' ? r.details?.[j] : undefined} />;
    const icon = r.icons?.[j];
    const logo = r.logos?.[j];
    if (logo) return <span className={s.iconCell} data-logo-of={logo}><Logo names={logo} size="sm" />{value}</span>;
    return icon ? <span className={s.iconCell}><NamedIcon name={icon} fallback={text(r.cells[j])} size="sm" />{value}</span> : value;
  };
  return (
    <div data-table ref={ref} data-narrow={narrow || undefined} data-steady={over || undefined}
      onPointerEnter={(e) => setOver(e.pointerType === 'mouse')} onPointerLeave={() => setOver(false)}>
      {rows.length > 10 && !searched && (
        <TextInput size="xs" mb="sm" maw="calc(var(--deck-control-sm) * 9)" leftSection={<IconSearch {...glyph('sm')} />} placeholder={t('Search')}
          value={v.query} onChange={(e) => v.search(e.currentTarget.value)} data-table-search />
      )}
      <Table.ScrollContainer minWidth={narrow ? 0 : `calc(var(--deck-control-sm) * ${Math.min(22, 5 * main.length + (acts ? (phone ? 2 : 4) : 0))})`}
        type={windowed ? 'native' : undefined} data-table-scroll>
        <Table highlightOnHover verticalSpacing="sm" className={s.table} stickyHeader={windowed}>
          <Table.Thead>
            <Table.Tr ref={head}>
              {opens && <Table.Th className={s.toggleCol} />}
              {main.map((j) => (
                <Table.Th key={j} aria-sort={v.sort?.col === j ? (v.sort.desc ? 'descending' : 'ascending') : undefined}>
                  <UnstyledButton onClick={() => v.flip(j)} className={s.sort} data-sort={j}>
                    {columns[j].label}
                    {v.sort?.col === j ? (v.sort.desc ? <IconArrowDown {...glyph('xs')} /> : <IconArrowUp {...glyph('xs')} />) : <IconSelector {...glyph('xs')} className={s.sortHint} />}
                  </UnstyledButton>
                </Table.Th>
              ))}
              {acts && <Table.Th />}
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {v.slice.map((r, i) => {
              const key = show(r.id) || String(i);
              const open = !!opened[key];
              const flip = () => setOpened((o) => ({ ...o, [key]: !o[key] }));
              const opener = rowOpen(r.actions, ctx, true);
              // A row that opens a site says its host under its first cell.
              const host = site(openerOf(r.actions)?.url);
              const click = 'onClick' in opener ? opener : more(r) ? { style: { cursor: 'pointer' }, onClick: (e: { target: EventTarget }) => {
                if ((e.target as HTMLElement).closest('button, a, input, textarea, [role="button"], [role="combobox"]') || window.getSelection()?.toString()) return;
                flip();
              } } : {};
              return (
                <Fragment key={key}>
                  <Table.Tr {...click} data-row-open={open || undefined}>
                    {opens && (
                      <Table.Td className={s.toggleCol}>
                        {more(r) && (
                          <ActionIcon variant="subtle" color="gray" size="sm" onClick={flip} aria-expanded={open} aria-label={t(open ? 'Show less' : 'Show details')} data-row-toggle>
                            <IconChevronRight {...glyph('sm')} className={s.chevron} data-open={open || undefined} />
                          </ActionIcon>
                        )}
                      </Table.Td>
                    )}
                    {main.map((j, n) => (
                      <Table.Td key={j}>
                        {pickOf(r, j) ? cell(r, j) : <Cell>{cell(r, j)}</Cell>}
                        {n === 0 && host && <Text size="xs" c="dimmed" data-site>{host}</Text>}
                      </Table.Td>
                    ))}
                    {acts && <Table.Td className={s.rowActions}>{narrow ? <ActionsMenu actions={own(r)} /> : <Actions actions={own(r)} max={2} lead={phone} quiet={i > 0} />}</Table.Td>}
                  </Table.Tr>
                  {open && (
                    <Table.Tr className={s.more} data-row-more>
                      <Table.Td colSpan={main.length + (acts ? 1 : 0) + 1}>
                        <dl className={s.fields}>
                          {rest.filter((j) => !empty(r.cells[j]) || pickOf(r, j)).map((j) => (
                            <Fragment key={j}><dt>{columns[j].label}</dt><dd>{cell(r, j)}</dd></Fragment>
                          ))}
                          {shown.filter((j) => !empty(r.details?.[j])).map((j) => (
                            <Fragment key={'d' + j}><dt>{columns[j].label}</dt><dd className={s.long}>{r.details![j]}</dd></Fragment>
                          ))}
                        </dl>
                      </Table.Td>
                    </Table.Tr>
                  )}
                </Fragment>
              );
            })}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
      {!v.slice.length && v.query && <Text size="sm" c="dimmed" mt="sm">{t('Nothing matches')}</Text>}
      {v.shown.length > v.per && (
        <Group justify="space-between" mt="sm" data-table-pages>
          <Text size="xs" c="dimmed">{t('{{from}}–{{to}} of {{of}}', { from: (v.at - 1) * v.per + 1, to: Math.min(v.at * v.per, v.shown.length), of: v.shown.length })}</Text>
          <Group gap="xs">
            <Select size="xs" w="calc(var(--deck-control-sm) * 2.5)" data={SIZES} value={v.size} onChange={(x) => v.resize(x ?? '25')} aria-label={t('Rows on a page')} allowDeselect={false} />
            <Pagination size="sm" total={v.pages} value={v.at} onChange={v.setPage} />
          </Group>
        </Group>
      )}
    </div>
  );
}

// useSteady keeps the rows in their places while the pointer is over the table: a row takes its new values, a new
// row waits until the pointer leaves, so a press lands on the row it aimed at.
function useSteady(fresh: Row[], over: boolean): Row[] {
  const held = useRef(fresh);
  if (!over) {
    held.current = fresh;
    return fresh;
  }
  const now = new Map(fresh.map((r) => [show(r.id), r]));
  return held.current.map((r) => now.get(show(r.id)) ?? r);
}

// useKeptWidths keeps each column of a head row as wide as it was at its widest, so a filter that narrows the rows does
// not move the columns; the same columns at a new width of the table measure again.
function useKeptWidths(columns: string) {
  const ref = useRef<HTMLTableRowElement>(null);
  const kept = useRef<{ columns: string; widths: number[] }>({ columns: '', widths: [] });
  useLayoutEffect(() => {
    const cells = [...(ref.current?.children ?? [])] as HTMLElement[];
    if (kept.current.columns !== columns) {
      kept.current = { columns, widths: [] };
      cells.forEach((c) => { c.style.width = ''; });
    }
    cells.forEach((c, i) => {
      const w = Math.max(kept.current.widths[i] ?? 0, c.getBoundingClientRect().width);
      kept.current.widths[i] = w;
      c.style.width = `${w}px`;
    });
  });
  return ref;
}
