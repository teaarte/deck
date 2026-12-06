import type { Data } from '../lib/catalog.gen';
import { Chat } from '../chat/Chat';
import { chatData } from '../chat/chatData';
import { blockImpl } from './blockImpl';
import { plain } from '../protocol/plain';

export const chatPlain = plain<{ topics?: Data; turn?: Data }>('chat', (p, d, port) => (
  <Chat value={chatData(p.topics, d, p.turn)} port={port} />
));
export const chat = blockImpl(chatPlain);
