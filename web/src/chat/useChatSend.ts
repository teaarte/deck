import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { press } from '../screen/press';
import type { BlockPort } from '../screen/port';
import { Kept } from '../lib/api';
import { notifyError } from '../lib/notify';
import type { ChatData } from './chatData';
import { chatScreen } from './chatStore';

// useChatSend sends a message once at a time through the chat's port with the screen of the owner unless detached and
// the quote it replies with; a retry of the same draft keeps its key, so the server takes it once.
export function useChatSend(value: ChatData, port: BlockPort | undefined, { before, files, model, quote, sent }: {
  before: () => void; files: () => Promise<string[] | undefined>; model: () => string;
  quote: () => { message: number; text?: string } | undefined; sent: (topic: number) => void;
}) {
  const { t } = useTranslation();
  const [busy, setBusy] = useState(false);
  const key = useRef(new Kept());
  const send = async (text: string, detached: boolean) => {
    const message = text.trim();
    if (!message || busy) return;
    setBusy(true);
    before();
    try {
      const ids = await files();
      const q = quote();
      // The draft is the call: the screen the owner is on when it goes again does not make it another.
      const draft = { text: message, ...(ids ? { files: ids } : {}), ...(model() ? { model: model() } : {}), ...(q ? { quote: JSON.stringify(q) } : {}) };
      const r = await press(port, value.send, { ...draft, ...(detached ? {} : { screen: chatScreen() }) }, key.current.for(draft));
      key.current.answered(r.lost);
      if (r.error !== undefined) throw new Error(r.error);
      sent((r.result as { topic: number }).topic);
    } catch (e) {
      notifyError(e, t('The message was not sent'));
    } finally {
      setBusy(false);
    }
  };
  return { busy, send, forgetKey: () => key.current.forget() };
}
