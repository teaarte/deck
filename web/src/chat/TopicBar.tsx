import { useState } from 'react';
import { ActionIcon, Button, Combobox, Group, Menu, Popover, Select, Stack, Text, Tooltip } from '@mantine/core';
import { IconCheck, IconCpu, IconMessage, IconPlus, IconWorld, IconWorldExclamation } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import type { ChatData } from './chatData';
import { ActionsMenu } from '../ui/actions/ActionsMenu';
import { Failed } from '../ui/actions/Failed';
import { usePress } from '../ui/actions/usePress';
import { Logo } from '../ui/logo/Logo';
import { NamedIcon } from '../ui/NamedIcon';
import { useMascotName } from '../ui/deki/Deki';
import { PaidSign } from './Turn';
import { MORE, type useTopics } from './useTopics';
import type { Topic } from '../lib/catalog.gen';
import { clock, formatted, relative, when } from '../lib/format';
import { useClock } from '../hooks/useClock';
import s from './chat.module.css';
import { glyph, icon } from '../theme/scales';

const check = (on: boolean) => (on ? <IconCheck {...glyph('sm')} /> : <span style={{ width: icon('sm') }} />);

// BusyDot marks a topic whose work goes on, amber when something waits for the owner.
function BusyDot({ topic }: { topic?: Topic }) {
  const { t } = useTranslation();
  if (!topic?.busy) return null;
  const label = topic.waits ? t('The topic waits for you') : t('The topic is working');
  return <span className={s.busyDot} data-waits={topic.waits || undefined} role="img" aria-label={label} title={label} data-topic-busy={topic.id} />;
}

// TopicLine is a topic in the history: its module's icon with a dot while its work goes on, its title, and below how
// long ago, the mark of the model of its last reply and the tokens it spent, or how long it works.
function TopicLine({ topic, label, checked, icon }: { topic?: Topic; label: string; checked: boolean; icon?: string }) {
  const { t } = useTranslation();
  const at = topic ? when(topic.updated_at) : undefined;
  const busy = !!topic?.busy;
  const now = useClock(1000, busy);
  const since = topic?.since ? Date.parse(topic.since) : NaN;
  return (
    <Group gap="sm" wrap="nowrap" w="100%" data-topic-line={topic?.id}>
      <span className={s.topicIcon}>{icon ? <NamedIcon name={icon} fallback={topic?.project ?? ''} size="sm" /> : <IconMessage {...glyph('sm')} />}<BusyDot topic={topic} /></span>
      <Stack gap={0} miw={0} className="deck-grow">
        <Text size="sm" fw={checked ? 'var(--mantine-font-weight-bold)' : 'var(--mantine-font-weight-medium)'} truncate data-topic-title>{label}</Text>
        {topic && (
          <Group gap="xs" wrap="nowrap" c="dimmed" fz="xs">
            {at && <span>{relative(at, Date.now())}</span>}
            {topic.logo && <><span>·</span><span title={topic.replied_on ?? topic.model} aria-label={topic.replied_on ?? topic.model} role="img" data-topic-model-mark><Logo names={topic.logo} size="xs" /></span></>}
            {busy && <><span>·</span><Text span fz="xs" c={topic.waits ? 'orange' : 'green'} data-topic-working>{topic.waits ? t('waits for you')
              : Number.isNaN(since) ? t('Running') : t('running {{time}}', { time: clock((now - since) / 1000) })}</Text></>}
            {!busy && (topic.tokens ?? 0) > 0 && <><span>·</span><span data-topic-tokens={topic.tokens}>{t("{{n}} tokens", { count: (topic.tokens ?? 0) >= 1000 ? 5 : topic.tokens, n: formatted(topic.tokens, { format: "compact" }) })}</span></>}
          </Group>
        )}
      </Stack>
      {checked && <IconCheck {...glyph('sm')} />}
    </Group>
  );
}

// TopicBar picks the topic of the chat and the model it answers on, shown as its mark, starts a new one, and holds
// its buttons; it shrinks to the width it has.
export function TopicBar({ value, topics, model, setModel }: {
  value: ChatData; topics: ReturnType<typeof useTopics>; model: string; setModel: (m: string) => void;
}) {
  const { t } = useTranslation();
  const deki = useMascotName();
  const [opened, setOpened] = useState(false);
  // choice takes the model the owner picked for the topic; why it was not taken shows under the model's button.
  const choice = usePress(value.choose ?? {});
  const failed = choice.error && `${t('The model was not changed')}: ${choice.error}`;
  const topic = value.topic;
  const own = topic ? topic.model ?? '' : model;
  const picked = topic ? topics.topicOf(String(topic.id)) ?? topic : undefined;
  const others = [...value.topics, ...value.archived].filter((x) => x.busy && x.id !== topic?.id);
  const shown = own || value.model || '';
  // named is a model by the words the owner reads it by, which the server gives.
  const named = (m: string) => value.options?.find((o) => o.value === m)?.label ?? m;
  // line is a model by its name and its note in short, such as its price and speed, which goes under the name where
  // both do not fit; mark is the mark of the model, with its provider's small in the corner when via.
  const line = (m: string, name: string) => (
    <span className={s.modelLine}>
      <span>{name}</span>
      {value.notes?.[m] && <Text component="span" size="xs" c="dimmed" data-model-note>{value.notes[m]}</Text>}
    </span>
  );
  const mark = (m?: string, via = false) => (m ? <>
    <Logo names={value.logos?.[m] ?? m} via={via ? value.groups?.[m] : undefined} size="sm" />{value.paid?.[m] && <PaidSign />}</> : undefined);
  // groups are the models of the menu under their providers, each group where its first model stands.
  const groups = new Map<string, string[]>();
  for (const m of (value.models ?? []).filter((x) => x !== value.model || own === x)) {
    const g = value.groups?.[m] ?? '';
    groups.set(g, [...(groups.get(g) ?? []), m]);
  }
  const choose = (m: string) => {
    if (!topic) return setModel(m);
    if (value.choose) void choice.send({ model: m });
  };
  return (
    <Group gap="2xs" wrap="nowrap" miw={0}>
      <Select size="sm" className="deck-fill" placeholder={t('New topic')} data={topics.options} value={topic ? String(topic.id) : null}
        onChange={(v) => { topics.pick(v ?? 'new'); if (v === MORE) setTimeout(() => setOpened(true)); }} data-topics
        dropdownOpened={opened} onDropdownOpen={() => setOpened(true)} onDropdownClose={() => setOpened(false)}
        leftSection={topic?.project || picked?.busy ? <span className={s.pickedIcon}>{topic?.project ? <NamedIcon name={topics.iconOf(topic.project)} fallback={topic.project} size="sm" /> : <IconMessage {...glyph('sm')} />}<BusyDot topic={picked} /></span> : undefined}
        rightSection={others.length ? <Group gap="2xs" wrap="nowrap"><span className={s.busyDot} data-waits={others.some((x) => x.waits) || undefined} role="img" aria-label={t('Another topic is working')} title={t('Another topic is working')} data-topics-busy /><Combobox.Chevron size="xs" /></Group> : undefined}
        rightSectionWidth={others.length ? 'var(--deck-control-md)' : undefined} rightSectionPointerEvents="none"
        renderOption={({ option, checked }) => option.value === MORE
          ? <Text size="sm" c="var(--mantine-primary-color-filled)" fw="var(--mantine-font-weight-medium)" data-topics-more>{option.label}</Text>
          : <TopicLine topic={topics.topicOf(option.value)} label={option.label} checked={!!checked} icon={topics.iconOf(topics.topicOf(option.value)?.project)} />}
        searchable nothingFoundMessage={t('No topics')} maxDropdownHeight="calc(var(--deck-control-sm) * 13)"
        comboboxProps={{ width: 340, position: 'bottom-start', styles: { dropdown: { maxWidth: 'calc(100vw - 16px)' } } }} />
      {picked?.opens && <Opens opens={picked.opens} />}
      {picked?.read && (
        <Popover position="bottom" withArrow shadow="md" withinPortal>
          <Popover.Target>
            <ActionIcon variant="subtle" color="orange" size="sm" aria-label={t('Its replies read text from outside: {{from}}', { from: picked.read })} data-topic-read>
              <IconWorldExclamation {...glyph('sm')} />
            </ActionIcon>
          </Popover.Target>
          <Popover.Dropdown maw="calc(var(--deck-control-md) * 8)" data-topic-read-why>
            <Text size="sm">{t('Its replies read text from outside: {{from}}', { from: picked.read })}</Text>
          </Popover.Dropdown>
        </Popover>
      )}
      {(value.models?.length ?? 0) > 0 && (
        <Failed error={failed} onClose={choice.clear}>
          <span className={s.modelPick}>
            <Menu position="bottom-end" shadow="md" withinPortal>
              <Tooltip label={`${t('Model of this topic')}: ${named(shown)}`}>
                <Menu.Target>
                  <Button size="sm" variant="light" px="xs" loading={choice.busy} aria-label={`${t('Model of this topic')}: ${shown}`} data-topic-model={shown} data-own={own ? true : undefined}>
                    <span className={s.modelMark}>{shown ? mark(shown, true) : <IconCpu {...glyph('xs')} />}</span>
                  </Button>
                </Menu.Target>
              </Tooltip>
              <Menu.Dropdown data-topic-models maw="calc(100vw - var(--mantine-spacing-md))">
                <Menu.Label>{t('Model of this topic')}</Menu.Label>
                <Menu.Item leftSection={<Group gap="xs" wrap="nowrap">{check(!own)}{mark(value.model, true)}</Group>} onClick={() => choose('')} data-model="">
                  {line(value.model ?? '', t("{{name}}'s own ({{model}})", { name: deki, model: named(value.model ?? '') }))}
                </Menu.Item>
                {[...groups].map(([g, ms]) => (
                  <div key={g} data-model-group={g}>
                    {g && <Menu.Label><Group gap="xs" wrap="nowrap"><Logo names={g} size="xs" letter={false} />{g}</Group></Menu.Label>}
                    {ms.map((m) => (
                      <Menu.Item key={m} leftSection={<Group gap="xs" wrap="nowrap">{check(own === m)}{mark(m)}</Group>} onClick={() => choose(m)} title={m} data-model={m}>
                        {line(m, named(m))}
                      </Menu.Item>
                    ))}
                  </div>
                ))}
              </Menu.Dropdown>
            </Menu>
          </span>
        </Failed>
      )}
      <Tooltip label={t('New topic')}>
        <ActionIcon variant="subtle" color="gray" size="sm" onClick={() => topics.pick('new')} aria-label={t('New topic')} data-new-topic><IconPlus {...glyph('sm')} /></ActionIcon>
      </Tooltip>
      {topic && <ActionsMenu actions={[value.archive!, value.delete!].filter(Boolean)} />}
    </Group>
  );
}

// Opens is what the open work of a topic holds open, beside its name: the mark of the CLI whose login it runs on, else
// the first host its box reaches with how many more.
function Opens({ opens }: { opens: NonNullable<Topic['opens']> }) {
  const { t } = useTranslation();
  const hosts = opens.hosts ?? [];
  const text = opens.login ? t('With the login of {{cli}}', { cli: opens.login }) : t('With the network: {{hosts}}', { hosts: hosts.join(', ') });
  return (
    <Popover position="bottom" withArrow shadow="md" withinPortal>
      <Popover.Target>
        <button type="button" className={s.opens} aria-label={text} data-topic-opens={opens.login || hosts[0]}>
          {opens.login ? <Logo names={opens.login} size="sm" /> : <IconWorld {...glyph('sm')} />}
          {!opens.login && <span className={s.opensHost}>{hosts[0]}{hosts.length > 1 ? ` +${hosts.length - 1}` : ''}</span>}
        </button>
      </Popover.Target>
      <Popover.Dropdown maw="calc(var(--deck-control-md) * 8)" data-topic-opens-why><Text size="sm">{text}</Text></Popover.Dropdown>
    </Popover>
  );
}
