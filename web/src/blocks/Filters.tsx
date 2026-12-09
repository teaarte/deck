import { useState } from 'react';
import { Chip, Group, Text, TextInput } from '@mantine/core';
import { useDebouncedCallback } from '@mantine/hooks';
import { IconSearch } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { setParam, useRoute } from '../app/router';
import { keepParam } from '../screen/place';
import type { Data } from '../lib/catalog.gen';
import type { BlockPort } from '../screen/port';

type Picked = NonNullable<Data['filters']>[number];

const ALL = '\u0000all';

// Filter is the one pick of a filter, of a block or of the side panel: its values as chips, All first, one picked.
export function Filter({ f, label, onPick, attrs }: { f: Picked; label?: string; onPick: (v: string) => void; attrs?: Record<string, string> }) {
  const { t } = useTranslation();
  return (
    <Group gap={6} wrap="wrap" data-value={f.value ?? ''} {...attrs}>
      {label && <Text size="xs" c="dimmed" fw={600}>{label}</Text>}
      <Chip.Group value={f.value || ALL} onChange={(v) => onPick(v === ALL ? '' : v)}>
        <Chip size="xs" value={ALL} data-chip-value="">{t('All')}</Chip>
        {f.options.map((o, i) => <Chip key={o} size="xs" value={o} data-chip-value={o}>{f.labels?.[i] ?? o}</Chip>)}
      </Chip.Group>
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
    <TextInput size="xs" w={220} value={text} placeholder={placeholder} leftSection={<IconSearch size={14} />} data-search
      onChange={(e) => { setText(e.currentTarget.value); send(e.currentTarget.value.trim()); }} />
  );
}
