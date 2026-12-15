import { useEffect, useRef, useState, type RefObject } from 'react';
import { sharedFiles } from '../../lib/share';
import { useRoute } from '../../app/router';
import { draftOf, dropDraft, keepDraft } from '../../screen/draft';
import { isFile, isSecret, type Schema } from './schema';

// useFormValues holds what the owner typed over the values the server sends: a field the owner changed stays theirs
// until the server holds the same, and a form for files on the share screen takes the files shared to deck.
export function useFormValues(server: Record<string, unknown> | undefined, record: unknown, cmd: { name: string; input?: Schema } | undefined,
  alive: RefObject<boolean>, draft?: string) {
  // A form in a dialog starts from its draft and keeps it until sent, no secret in it.
  const [edited, setEdited] = useState<Record<string, unknown>>(() => draftOf(draft) ?? {});
  const [files, setFiles] = useState<Record<string, File[]>>({});
  // keeping is false once the form is sent, until the owner types again.
  const keeping = useRef(true);
  const shown = useRef(record);
  useEffect(() => {
    if (shown.current === record) return;
    shown.current = record;
    setEdited({});
  }, [record]);
  useEffect(() => {
    if (!draft || !keeping.current) return;
    const props = cmd?.input?.properties ?? {};
    keepDraft(draft, Object.fromEntries(Object.entries(edited).filter(([k]) => !props[k] || !isSecret(props[k]))));
  }, [edited, draft]);
  useEffect(() => {
    setEdited((e) => {
      const kept = Object.entries(e).filter(([k, v]) => String(v) !== String(server?.[k]));
      return kept.length === Object.keys(e).length ? e : Object.fromEntries(kept);
    });
  }, [server]);
  const route = useRoute();
  const sharing = !route.project && route.screen === 'share';
  useEffect(() => {
    const field = sharing && cmd && Object.entries(cmd.input?.properties ?? {}).find(([, s]) => isFile(s))?.[0];
    if (!field) return;
    void sharedFiles().then((got) => { if (got.length && alive.current) setFiles((f) => (f[field]?.length ? f : { ...f, [field]: got })); });
  }, [cmd?.name, sharing]);
  return {
    values: { ...(server ?? {}), ...edited },
    files,
    edit: (name: string, v: unknown) => { keeping.current = true; setEdited((o) => ({ ...o, [name]: v })); },
    attach: (name: string, f: File[]) => setFiles((o) => ({ ...o, [name]: f })),
    forget: (names: string[]) => setEdited((o) => Object.fromEntries(Object.entries(o).filter(([k]) => !names.includes(k)))),
    reset: () => { setEdited({}); setFiles({}); },
    sent: () => { keeping.current = false; if (draft) dropDraft(draft); },
  };
}
