import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { ChatData } from './chatData';
import type { Topic } from '../lib/catalog.gen';
import { useMenuData } from '../hooks/useMenu';
import type { BlockPort } from '../screen/port';

// MORE is the option that shows every topic; LAST how many the history shows before it.
export const MORE = '+';
const LAST = 10;

// useTopics lists the history, the open topic and then the last ones, all after Show all; a topic is picked by the
// chat's in through its port, 0 a new one.
export function useTopics(value: ChatData, port: BlockPort | undefined) {
  const { t } = useTranslation();
  const menu = useMenuData();
  const [all, setAll] = useState(false);
  const pick = (topic: string) => {
    if (topic === MORE) return setAll(true);
    port?.read('in', { topic: topic === 'new' ? 0 : Number(topic) });
  };
  const topic = value.topic;
  // The topic open comes first, then the last ones.
  const open = value.topics.find((x) => x.id === topic?.id) ?? value.archived.find((x) => x.id === topic?.id) ?? topic;
  const rest = value.topics.filter((x) => x.id !== topic?.id);
  const archivedRest = value.archived.filter((x) => x.id !== topic?.id);
  const total = rest.length + archivedRest.length + (open ? 1 : 0);
  const entry = (p?: string) => menu.projects.find((m) => m.project === p);
  const option = (x: Topic) => ({ value: String(x.id), label: x.title });
  const room = open ? LAST - 1 : LAST;
  const shown = [...(open ? [open] : []), ...(all ? rest : rest.slice(0, room))];
  const archived = all ? archivedRest.map(option) : [];
  const more = !all && (rest.length > room || archivedRest.length > 0) ? [{ value: MORE, label: t('Show all ({{n}})', { n: total }) }] : [];
  const options = [...shown.map(option), ...more, ...(archived.length ? [{ group: t('Archived'), items: archived }] : [])];
  const byId = new Map([...(topic ? [topic] : []), ...value.topics, ...value.archived].map((x) => [String(x.id), x]));
  return {
    pick,
    options,
    topicOf: (id: string) => byId.get(id),
    iconOf: (project?: string) => (project ? entry(project)?.icon ?? 'box' : undefined),
  };
}
