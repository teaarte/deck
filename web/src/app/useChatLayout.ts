import { useLocalStorage } from '@mantine/hooks';
import { useEffect, useState, type RefObject } from 'react';
import { useChatPanel } from '../chat/chatStore';
import { createStore } from '../lib/store';
import { flip } from '../motion/animate';
import { still } from '../motion/still';

// widened tells how many pixels the screen's column widened by at once, narrowing below 0, as the chat slid; the dock follows.
export const widened = createStore(0);

// useFollow moves a part centred on the screen's column, the dock or the island, from the centre it had as the column
// took its width at once, so it glides there by transform.
export function useFollow(at: RefObject<HTMLElement | null>) {
  useEffect(() => widened.subscribe(() => {
    const el = at.current;
    const r = el?.getBoundingClientRect();
    if (el && r) flip(el, new DOMRect(r.x - widened.get() / 2, r.y, r.width, r.height));
  }), [at]);
}

// useChatLayout is the layout this device keeps: the chat open, full or its width, and whether it slides out now; a
// close beside the screen is leaving in the draw that closes it, so its slide starts on the press's frame.
export function useChatLayout(phone: boolean) {
  const { open: chat, setOpen: setChat } = useChatPanel();
  const [full, setFull] = useLocalStorage({ key: 'deck-chat-full', defaultValue: false });
  const [width, setWidth] = useLocalStorage({ key: 'deck-chat-width', defaultValue: 420 });
  const [leaving, setLeaving] = useState(false);
  const [was, setWas] = useState(chat);
  if (was !== chat) {
    setWas(chat);
    setLeaving(!chat && !phone && !still());
  }
  return { chat, setChat, full, setFull, width, setWidth, leaving, setLeaving };
}
