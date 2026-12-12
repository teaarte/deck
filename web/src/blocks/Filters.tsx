import { useEffect, useState } from 'react';
import { Group, Select, Text, TextInput } from '@mantine/core';
import { useDebouncedCallback } from '@mantine/hooks';
import { IconSearch } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { setParam, useRoute } from '../app/router';
import { keepParam } from '../screen/place';
import type { Data } from '../lib/catalog.gen';
import type { BlockPort } from '../screen/port';
import { glyph } from '../theme/scales';

type Picked = NonNullable<Data['filters']>[number];

const ALL = '\u0000all';

// Filter is the one pick of a filter, of a block or at the top of a screen: a drop-down of its values, All first; it
// shows the owner's pick at once, value when given, else the one read.
export function Filter({ f, label, value, onPick, attrs }: { f: Picked; label?: string; value?: string; onPick: (v: string) => void; attrs?: Record<string, string> }) {
  const { t } = useTranslation();
  const [mine, setMine] = useState<string>();
  const read = value ?? f.value ?? '';
  useEffect(() => setMine(undefined), [read]);
  const now = mine ?? read;
  const data = [{ value: ALL, label: t('All') }, ...f.options.map((o, i) => ({ value: o, label: f.labels?.[i] ?? o }))];
  return (
    <Group gap="2xs" wrap="nowrap">
      {label && <Text size="xs" c="dimmed" fw="var(--mantine-font-weight-medium)">{label}</Text>}
      <Select size="xs" w="calc(var(--deck-control-sm) * 5)" data={data} value={now || ALL} allowDeselect={false} comboboxProps={{ withinPortal: true }} {...attrs} data-value={now}
        onChange={(v) => {
          const picked = !v || v === ALL ? '' : v;
          setMine(picked);
          onPick(picked);
        }} />
    </Group>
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
