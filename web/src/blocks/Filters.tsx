import { createContext, useContext, useEffect, useId, useState, type ReactNode } from 'react';
import { Button, Group, Pill, Popover, Select, Stack, Text, TextInput } from '@mantine/core';
import { useDebouncedCallback } from '@mantine/hooks';
import { IconAdjustmentsHorizontal, IconSearch } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { setParam, useRoute } from '../app/router';
import { keepParam } from '../screen/place';
import type { Data } from '../lib/catalog.gen';
import type { BlockPort } from '../screen/port';
import { glyph } from '../theme/scales';
import { Value } from '../ui/Value';

type Picked = NonNullable<Data['filters']>[number];

const ALL = '\u0000all';

// FilterPlace is where a filter of the top stands: in the row, under More, or in the row as the chip of its pick.
export const FilterPlace = createContext<'row' | 'more' | 'chip'>('row');

// Filter is the one pick of a filter, of a block or at the top of a screen: its label tied to a drop-down of its
// values, All first, a field shown as tags offering them as its tags; it shows the owner's pick at once.
export function Filter({ f, label, value, onPick, attrs }: { f: Picked; label?: string; value?: string; onPick: (v: string) => void; attrs?: Record<string, string> }) {
  const { t } = useTranslation();
  const id = useId();
  const place = useContext(FilterPlace);
  const [mine, setMine] = useState<string>();
  const read = value ?? f.value ?? '';
  useEffect(() => setMine(undefined), [read]);
  const now = mine ?? read;
  const data = [{ value: ALL, label: t('All') }, ...f.options.map((o, i) => ({ value: o, label: f.labels?.[i] ?? o }))];
  const pick = (v: string) => {
    setMine(v);
    onPick(v);
  };
  if (place === 'chip') {
    if (!now) return null;
    const named = data.find((o) => o.value === now)?.label ?? now;
    return (
      <Pill withRemoveButton onRemove={() => pick('')} removeButtonProps={{ 'aria-label': t('Clear the filter') }} data-filter-chip={f.field}>
        {label ? `${label}: ${named}` : named}
      </Pill>
    );
  }
  const tag = f.format === 'tag';
  return (
    <Group gap="2xs" wrap="nowrap" justify={place === 'more' ? 'space-between' : undefined}>
      {label && <Text component="label" htmlFor={id} size="xs" c="dimmed" fw="var(--mantine-font-weight-medium)">{label}</Text>}
      <Select id={id} size="xs" w="calc(var(--deck-control-sm) * 5)" data={data} value={now || ALL} allowDeselect={false}
        comboboxProps={{ withinPortal: place !== 'more' }} {...attrs} data-value={now}
        styles={tag && now ? { input: { textTransform: 'uppercase' } } : undefined}
        renderOption={tag ? ({ option }) => option.value === ALL ? option.label : <Value v={option.label} s={{ format: 'tag' }} /> : undefined}
        onChange={(v) => pick(!v || v === ALL ? '' : v)} />
    </Group>
  );
}

// MoreFilters holds the filters picked seldom under one button beside the row; a click in their drop-downs keeps it
// open.
export function MoreFilters({ count, children }: { count: number; children: ReactNode }) {
  const { t } = useTranslation();
  return (
    <Popover position="bottom-start" shadow="md" withinPortal>
      <Popover.Target>
        <Button size="xs" variant="subtle" color="gray" leftSection={<IconAdjustmentsHorizontal {...glyph('sm')} />} data-filters-more={count}>{t('More')}</Button>
      </Popover.Target>
      <Popover.Dropdown>
        <FilterPlace.Provider value="more"><Stack gap="xs">{children}</Stack></FilterPlace.Provider>
      </Popover.Dropdown>
    </Popover>
  );
}

// Filters narrow a block by the values its source has and by the words the owner types; a pick reads the block
// again with it, or, of a param of the screen, goes into the address, which reads the screen again in place.
export function Filters({ filters, port }: { filters?: Picked[]; port?: BlockPort }) {
  const { t } = useTranslation();
  const route = useRoute();
  if (!filters?.length || !port) return null;
  const pick = (field: string, value: string) => {
    if (!filters.find((f) => f.field === field)?.param) return port.read('filter', { field, value });
    keepParam(route, field);
    setParam(field, value || null);
  };
  return (
    <Group gap="sm" wrap="wrap">
      {filters.map((f) => f.search ? <Search key={f.field} value={f.value ?? ''} onSearch={(v) => pick(f.field, v)} placeholder={t('Search')} /> : (
        <Filter key={f.field} f={f} label={f.label} onPick={(v) => pick(f.field, v)} attrs={{ 'data-filter': f.field }} />
      ))}
    </Group>
  );
}

// Search sends the words typed once the owner stops typing.
function Search({ value, onSearch, placeholder }: { value: string; onSearch: (v: string) => void; placeholder: string }) {
  const [text, setText] = useState(value);
  const send = useDebouncedCallback(onSearch, 300);
  return (
    <TextInput size="xs" w="calc(var(--deck-control-sm) * 7)" value={text} placeholder={placeholder} leftSection={<IconSearch {...glyph('sm')} />} data-search
      onChange={(e) => { setText(e.currentTarget.value); send(e.currentTarget.value.trim()); }} />
  );
}
