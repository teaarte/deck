import type { ReactNode } from 'react';
import { ScrollArea, Stack } from '@mantine/core';
import type { ChatData } from './chatData';
import { Message } from './Message';
import type { useStickToBottom } from './useStickToBottom';

// Feed is the messages of the topic, kept at the bottom while the owner reads there, then what waits under them;
// empty is shown in place of no messages.
export function Feed({ messages, stick, empty, children }: {
  messages: ChatData['messages']; stick: ReturnType<typeof useStickToBottom>; empty: ReactNode; children?: ReactNode;
}) {
  return (
    <ScrollArea style={{ flex: 1, minHeight: 'calc(var(--deck-control-md) * 2)' }} viewportRef={stick.viewport} data-feed
      onWheel={stick.hand} onTouchMove={stick.hand} onKeyDown={stick.hand} onPointerDown={stick.hand} onScrollPositionChange={stick.onScroll}>
      <Stack gap="md" pr="xs" py="xs" mih="100%" ref={stick.content}>
        {!messages.length && empty}
        {messages.map((m) => <Message key={m.id} m={m} />)}
        {children}
      </Stack>
    </ScrollArea>
  );
}
