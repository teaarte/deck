import { createStore, useStore } from '../lib/store';

export interface ChatScreen {
  project?: string;
  screen: string;
  record?: number;
}

// ChatWish is what the shell wants of the chat: the owner's screen, which each message carries, the topic asked for
// until the chat shows it, and the voice wished for a new topic until a composer has the microphone in reach.
interface ChatWish {
  screen: ChatScreen;
  topic?: number | 'new';
  voice: boolean;
}

const wish = createStore<ChatWish>({ screen: { screen: 'cockpit' }, voice: false });

// setChatScreen is the screen the owner is on now.
export const setChatScreen = (screen: ChatScreen) => wish.set({ ...wish.get(), screen });

// chatScreen is the screen of the owner as a message carries it.
export function chatScreen(): string {
  const { screen: s } = wish.get();
  const out: Record<string, unknown> = { screen: s.screen };
  if (s.project) out.project = s.project;
  if (s.record) out[s.screen === 'process' && !s.project ? 'process' : 'record'] = s.record;
  return JSON.stringify(out);
}

// useChatWish is what the shell wants of the chat, drawn again when it changes.
export const useChatWish = () => useStore(wish);

// tookTopic says the chat shows the topic asked for; tookVoice that a composer has the microphone in reach.
export const tookTopic = () => wish.set({ ...wish.get(), topic: undefined });
export const tookVoice = () => wish.set({ ...wish.get(), voice: false });

const OPEN = 'deck-chat-open';
const read = () => {
  try {
    return JSON.parse(localStorage.getItem(OPEN) ?? 'false') === true;
  } catch {
    return false;
  }
};
const open = createStore(read());
window.addEventListener('storage', (e) => {
  if (e.key === OPEN) open.set(read());
});

// setChatOpen opens or closes the chat panel; the device keeps it.
export function setChatOpen(v: boolean) {
  localStorage.setItem(OPEN, JSON.stringify(v));
  open.set(v);
}

// openTopic shows a topic in the chat panel and opens the panel; a new one waits for the owner's voice.
export function openTopic(topic: number | 'new') {
  wish.set({ ...wish.get(), topic, voice: topic === 'new' });
  setChatOpen(true);
}

// useChatPanel is whether the chat panel is open, and its switch.
export function useChatPanel() {
  const isOpen = useStore(open);
  return { open: isOpen, setOpen: setChatOpen };
}

// The turn of the topic shown works; the head of the chat panel says so.
const live = createStore(false);
export const setTurnLive = (v: boolean) => live.set(v);
export const useTurnLive = () => useStore(live);
