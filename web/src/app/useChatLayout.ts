import { useLocalStorage } from '@mantine/hooks';
import { useState } from 'react';
import { useChatPanel } from '../chat/chatStore';

// useChatLayout is the layout this device keeps: the chat open, full or its width, and whether it slides out now.
export function useChatLayout() {
  const { open: chat, setOpen: setChat } = useChatPanel();
  const [full, setFull] = useLocalStorage({ key: 'deck-chat-full', defaultValue: false });
  const [width, setWidth] = useLocalStorage({ key: 'deck-chat-width', defaultValue: 420 });
  const [leaving, setLeaving] = useState(false);
  return { chat, setChat, full, setFull, width, setWidth, leaving, setLeaving };
}
