import { useLocalStorage } from '@mantine/hooks';
import { useState } from 'react';
import { useChatPanel } from '../chat/chatStore';
import { createStore } from '../lib/store';

// sliding is how many pixels the screen's column widens by, narrowing below 0, while the chat slides; none when still.
export const sliding = createStore<number | undefined>(undefined);

// useChatLayout is the layout this device keeps: the chat open, full or its width, and whether it slides out now.
export function useChatLayout() {
  const { open: chat, setOpen: setChat } = useChatPanel();
  const [full, setFull] = useLocalStorage({ key: 'deck-chat-full', defaultValue: false });
  const [width, setWidth] = useLocalStorage({ key: 'deck-chat-width', defaultValue: 420 });
  const [leaving, setLeaving] = useState(false);
  return { chat, setChat, full, setFull, width, setWidth, leaving, setLeaving };
}
