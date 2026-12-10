import { ActionIcon, Drawer, Group, Text, Tooltip } from '@mantine/core';
import { IconActivity, IconArrowsMaximize, IconArrowsMinimize, IconSparkles, IconX } from '@tabler/icons-react';
import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { flushSync } from 'react-dom';
import { useTranslation } from 'react-i18next';
import { ChatWidget } from '../chat/Chat';
import { useTurnLive } from '../chat/chatStore';
import { useResizable } from '../hooks/useResizable';
import { DekiHead, useMascot, useMasterName } from '../ui/deki/Deki';
import { still } from '../motion/still';
import { ease, motion } from '../motion/tokens';
import s from './shell.module.css';
import { sliding, type useChatLayout } from './useChatLayout';

type Layout = ReturnType<typeof useChatLayout>;

// ChatPanel is the chat with the master, deck's chat widget mounted whole: a panel beside the screen that its left edge
// resizes, or on a phone a sheet over it.
export function ChatPanel({ phone, layout, onClose, onDragging }: {
  phone: boolean; layout: Layout; onClose: () => void; onDragging: (on: boolean) => void;
}) {
  const { t } = useTranslation();
  const grip = useResizable({ min: 280, maxRatio: 0.7, value: layout.width, onCommit: layout.setWidth, onDragging });
  const mascot = useMascot();
  const name = useMasterName();
  const live = useTurnLive();
  // Once opened the chat stays drawn while closed, so it opens again as it was; closed, it reads what changed on opening.
  const [opened, setOpened] = useState(layout.chat);
  useEffect(() => { if (layout.chat) setOpened(true); }, [layout.chat]);
  const drawn = opened || layout.chat;
  const panel = drawn ? <ChatWidget visible={layout.chat} /> : null;
  const aside = useRef<HTMLElement>(null);
  const was = useRef(layout.chat);
  const { leaving, setLeaving } = layout;
  // The panel's right margin takes its width and gap back, so the screen's column and its dock narrow as it slides.
  const slide = (open: boolean) => {
    const el = aside.current;
    if (!el) return undefined;
    el.getAnimations().forEach((a) => a.cancel());
    const by = el.getBoundingClientRect().width + parseFloat(getComputedStyle(el).marginLeft);
    const frames = [{ marginRight: `${-by}px` }, { marginRight: '0px' }];
    sliding.set(open ? -by : by);
    // Sliding out the panel keeps its last frame until it is hidden, so the column never narrows again for a frame.
    const move = el.animate(open ? frames : frames.reverse(), { duration: motion('move'), easing: ease('out'), fill: open ? 'none' : 'forwards' });
    if (open) {
      const end = () => { if (el.getAnimations().length === 0) sliding.set(undefined); };
      move.finished.then(end, end);
    }
    return move;
  };
  // Closing keeps the panel drawn while it slides out: leaving holds it until the slide ends.
  useLayoutEffect(() => {
    if (phone || was.current === layout.chat) return;
    was.current = layout.chat;
    const moving = !still();
    setLeaving(!layout.chat && moving);
    if (layout.chat && moving) slide(true);
  }, [layout.chat, phone]);
  useLayoutEffect(() => {
    if (!leaving) return;
    const move = slide(false);
    if (!move) return setLeaving(false);
    // The slide ends once the panel is hidden: the screen's column then has the width it keeps.
    move.finished.then(() => {
      flushSync(() => setLeaving(false));
      move.cancel();
      sliding.set(undefined);
    }, () => undefined);
  }, [leaving]);
  const mark = mascot ? <DekiHead size={30} square /> : <span className={s.mark}><IconSparkles size={15} stroke={2} /></span>;
  const title = (
    <Group gap={8} wrap="nowrap" miw={0} fw={700}>
      {mark}<span className={s.asideTitle}>{name}</span>
      {live && <Group gap={3} wrap="nowrap" c="var(--mantine-color-green-text)" data-chat-live><IconActivity size={14} /><Text size="xs" fw={600} c="inherit">{t('working')}</Text></Group>}
    </Group>
  );
  if (phone) {
    return (
      <Drawer opened={layout.chat} onClose={() => layout.setChat(false)} size="100%" position="right" withCloseButton={false} padding="xs" data-chat-phone keepMounted
        styles={{ body: { height: '100%', display: 'flex', flexDirection: 'column' } }}>
        <Group justify="space-between" wrap="nowrap" px={6}>{title}<ActionIcon variant="subtle" color="gray" onClick={() => layout.setChat(false)} aria-label={t('Close the chat')} data-chat-close><IconX size={18} /></ActionIcon></Group>
        <div style={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column' }}>{panel}</div>
      </Drawer>
    );
  }
  if (!drawn) return null;
  const full = layout.full;
  return (
    <aside ref={aside} className={`${s.panel} ${s.aside}`} style={{ width: `min(${grip.width}px, calc(100vw - 440px))`, display: layout.chat || leaving ? undefined : 'none' }}
      data-chat-panel={layout.chat || undefined} data-panel data-surface="panel">
      <div className={s.grip} {...grip.props} data-dragging={grip.dragging || undefined} role="separator" aria-orientation="vertical" aria-label={t('Width of the chat')} />
      <div className={s.asideHead}>
        {title}
        <Group gap={0} wrap="nowrap">
          <Tooltip label={full ? t('Back to the screen') : t('Full screen')}>
            <ActionIcon variant="subtle" color="gray" size={28} onClick={() => layout.setFull(!full)} aria-label={full ? t('Back to the screen') : t('Full screen')} data-chat-full>
              {full ? <IconArrowsMinimize size={15} /> : <IconArrowsMaximize size={15} />}
            </ActionIcon>
          </Tooltip>
          <Tooltip label={t('Close the chat')}>
            <ActionIcon variant="subtle" color="gray" size={28} onClick={onClose} aria-label={t('Close the chat')} data-chat-close>
              <IconX size={16} />
            </ActionIcon>
          </Tooltip>
        </Group>
      </div>
      <div className={s.asideBody}>{panel}</div>
    </aside>
  );
}
