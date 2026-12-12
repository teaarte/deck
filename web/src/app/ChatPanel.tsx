import { ActionIcon, Drawer, Group, Text, Tooltip } from '@mantine/core';
import { IconActivity, IconArrowsMaximize, IconArrowsMinimize, IconSparkles, IconX } from '@tabler/icons-react';
import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { flushSync } from 'react-dom';
import { useTranslation } from 'react-i18next';
import { ChatWidget } from '../chat/Chat';
import { useTurnLive } from '../chat/chatStore';
import { usePhone } from '../hooks/usePhone';
import { useResizable } from '../hooks/useResizable';
import { DekiHead, useMascot, useMasterName } from '../ui/deki/Deki';
import { play } from '../motion/animate';
import { still } from '../motion/still';
import s from './shell.module.css';
import { widened, type useChatLayout } from './useChatLayout';
import { control, glyph } from '../theme/scales';
import { useSheet } from '../theme/look';

type Layout = ReturnType<typeof useChatLayout>;

// ChatPanel is the chat with the master, deck's chat widget mounted whole: a panel beside the screen that its left edge
// resizes, or on a phone a sheet over it.
export function ChatPanel({ layout, onClose, onDragging }: {
  layout: Layout; onClose: () => void; onDragging: (on: boolean) => void;
}) {
  const { t } = useTranslation();
  const phone = usePhone();
  const sheet = useSheet('right');
  const aside = useRef<HTMLElement>(null);
  // The panel is no narrower than its CSS, the side's width on the scales.
  const least = () => (aside.current ? parseFloat(getComputedStyle(aside.current).minWidth) : 0) || 0;
  const grip = useResizable({ min: least, maxRatio: 0.7, value: layout.width, onCommit: layout.setWidth, onDragging });
  const mascot = useMascot();
  const name = useMasterName();
  const live = useTurnLive();
  // Once opened the chat stays drawn while closed, so it opens again as it was; closed, it reads what changed on opening.
  const [opened, setOpened] = useState(layout.chat);
  useEffect(() => { if (layout.chat) setOpened(true); }, [layout.chat]);
  const drawn = opened || layout.chat;
  const panel = drawn ? <ChatWidget visible={layout.chat} /> : null;
  const was = useRef(layout.chat);
  const turn = useRef(0);
  const { leaving, setLeaving } = layout;
  // The column takes its width once as the chat comes or goes: the panel slides by transform, the dock follows the column.
  const slide = (el: HTMLElement, open: boolean) => {
    const r = el.getBoundingClientRect();
    const off = { transform: `translateX(${el.parentElement!.getBoundingClientRect().right - r.left}px)` };
    if (!layout.full) widened.set((open ? -1 : 1) * (r.width + parseFloat(getComputedStyle(el).marginLeft)));
    return play(el, open ? [off, { transform: 'none' }] : [{ transform: 'none' }, off], 'move', !open, open ? 'out' : 'in');
  };
  // The press's draw has the panel drawn and, closing, leaving: its slide starts before that frame is painted, and
  // leaving holds the panel until the slide ends.
  useLayoutEffect(() => {
    if (phone || was.current === layout.chat) return;
    was.current = layout.chat;
    const at = ++turn.current;
    const el = aside.current;
    el?.getAnimations().forEach((a) => a.cancel());
    if (!el || still()) return;
    if (layout.chat) return void slide(el, true);
    const move = slide(el, false);
    if (!move) return setLeaving(false);
    move.finished.then(() => {
      if (at !== turn.current) return;
      flushSync(() => setLeaving(false));
      move.cancel();
    }, () => undefined);
  }, [layout.chat, phone]);
  const mark = mascot ? <DekiHead size={control('sm')} square /> : <span className={s.mark}><IconSparkles {...glyph('sm')} /></span>;
  const title = (
    <Group gap="xs" wrap="nowrap" miw={0} fw="var(--mantine-font-weight-bold)">
      {mark}<span className={s.asideTitle}>{name}</span>
      {live && <Group gap="3xs" wrap="nowrap" c="var(--mantine-color-green-text)" data-chat-live><IconActivity {...glyph('sm')} /><Text size="xs" fw="var(--mantine-font-weight-medium)" c="inherit">{t('working')}</Text></Group>}
    </Group>
  );
  if (phone) {
    return (
      <Drawer opened={layout.chat} onClose={() => layout.setChat(false)} size="100%" position="right" withCloseButton={false} padding="xs" data-chat-phone keepMounted
        transitionProps={sheet}
        styles={{ body: { height: '100%', display: 'flex', flexDirection: 'column' } }}>
        <Group justify="space-between" wrap="nowrap" px="xs">{title}<ActionIcon variant="subtle" color="gray" onClick={() => layout.setChat(false)} aria-label={t('Close the chat')} data-chat-close><IconX {...glyph('md')} /></ActionIcon></Group>
        <div style={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column' }}>{panel}</div>
      </Drawer>
    );
  }
  if (!drawn) return null;
  const full = layout.full;
  // Sliding out the panel stands over the shell's edge, so the screen's column takes its width at once.
  const edge = (side: string) => `max(var(--deck-gap), env(safe-area-inset-${side}))`;
  const out = leaving ? { position: 'absolute', top: 'var(--deck-gap)', bottom: 'var(--deck-gap)', right: edge('right'), ...(full ? { left: edge('left'), width: 'auto' } : {}) } as const : {};
  return (
    <aside ref={aside} className={`${s.panel} ${s.aside}`} style={{ width: `min(${grip.width}px, calc(100vw - var(--deck-control-lg) * 10))`, display: layout.chat || leaving ? undefined : 'none', ...out }}
      data-chat-panel={layout.chat || undefined} data-panel data-surface="panel">
      <div className={s.grip} {...grip.props} data-dragging={grip.dragging || undefined} role="separator" aria-orientation="vertical" aria-label={t('Width of the chat')} />
      <div className={s.asideHead}>
        {title}
        <Group gap={0} wrap="nowrap">
          <Tooltip label={full ? t('Back to the screen') : t('Full screen')}>
            <ActionIcon variant="subtle" color="gray" size="sm" onClick={() => layout.setFull(!full)} aria-label={full ? t('Back to the screen') : t('Full screen')} data-chat-full>
              {full ? <IconArrowsMinimize {...glyph('sm')} /> : <IconArrowsMaximize {...glyph('sm')} />}
            </ActionIcon>
          </Tooltip>
          <Tooltip label={t('Close the chat')}>
            <ActionIcon variant="subtle" color="gray" size="sm" onClick={onClose} aria-label={t('Close the chat')} data-chat-close>
              <IconX {...glyph('sm')} />
            </ActionIcon>
          </Tooltip>
        </Group>
      </div>
      <div className={s.asideBody}>{panel}</div>
    </aside>
  );
}
