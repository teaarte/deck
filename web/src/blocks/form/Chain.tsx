import { ActionIcon, Group, Input, Select, Stack, Text } from '@mantine/core';
import { IconArrowDown, IconArrowUp, IconX } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { glyph } from '../../theme/scales';
import { Mark, OptionLine, grouped, type Facts } from '../../ui/OptionLine';

type Choice = { value: string; label: string; facts?: Facts };

// Chain is a list of models in order, the first doing the work and the next taking it while it is down: each line
// with its mark and label moves up, down or out, and a picker below adds one of the choices not in it yet.
export function Chain({ name, label, required, error, readOnly, value, choices, onValue }: {
  name: string; label: string; required: boolean; error?: string; readOnly: boolean; value: string[]; choices: Choice[];
  onValue: (v: string[]) => void;
}) {
  const { t } = useTranslation();
  const of = new Map(choices.map((c) => [c.value, c]));
  const move = (i: number, to: number) => {
    const next = [...value];
    [next[i], next[to]] = [next[to], next[i]];
    onValue(next);
  };
  const left = choices.filter((c) => !value.includes(c.value));
  return (
    <Input.Wrapper label={label} required={required} error={error} data-field={name} data-chain data-wrong={error ? true : undefined}>
      <Stack gap="xs" mt="xs">
        {value.map((v, i) => (
          <Group key={v} gap="xs" wrap="nowrap" data-chain-link={v}>
            <Text size="sm" c="dimmed">{i + 1}</Text>
            <Mark facts={of.get(v)?.facts} />
            <Text size="sm" className="deck-grow" truncate>{of.get(v)?.label ?? v}</Text>
            {of.get(v)?.facts?.note && <Text size="xs" c="dimmed" style={{ whiteSpace: 'nowrap' }}>{of.get(v)?.facts?.note}</Text>}
            <ActionIcon variant="subtle" size="sm" aria-label={t('Move up')} disabled={readOnly || i === 0} onClick={() => move(i, i - 1)} data-chain-up>
              <IconArrowUp {...glyph('sm')} />
            </ActionIcon>
            <ActionIcon variant="subtle" size="sm" aria-label={t('Move down')} disabled={readOnly || i === value.length - 1} onClick={() => move(i, i + 1)} data-chain-down>
              <IconArrowDown {...glyph('sm')} />
            </ActionIcon>
            <ActionIcon variant="subtle" size="sm" aria-label={t('Remove')} disabled={readOnly} onClick={() => onValue(value.filter((x) => x !== v))} data-chain-remove>
              <IconX {...glyph('sm')} />
            </ActionIcon>
          </Group>
        ))}
        {left.length > 0 && !readOnly && (
          <Select placeholder={t(value.length === 0 ? 'Pick a model' : 'Add a fallback')} searchable value={null} data-chain-add
            data={grouped(left.map((c) => ({ value: c.value, label: c.label })), (o) => of.get(o.value)?.facts?.via)}
            renderOption={({ option: o }) => <OptionLine label={o.label} facts={of.get(o.value)?.facts} />}
            onChange={(v) => v && onValue([...value, v])} />
        )}
      </Stack>
    </Input.Wrapper>
  );
}
