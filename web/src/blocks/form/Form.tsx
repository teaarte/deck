import { createContext, useContext, useRef, useState } from 'react';
import { Alert, Button, Group, Loader, Select, Stack, Text } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { DialogClose } from '../../screen/dialogContext';
import { outcome } from '../../screen/act';
import { openTopic } from '../../chat/chatStore';
import { press, useBlockContext } from '../../screen/press';
import { Kept } from '../../lib/api';
import { sharedSent } from '../../lib/share';
import { errorText } from '../../lib/notify';
import { Failed } from '../../ui/actions/Failed';
import type { FormValue as Generated } from '../../lib/catalog.gen';
import { useMountedRef } from '../../hooks/useMountedRef';
import { Field } from './Field';
import { Result } from './Result';
import { buildInput, type Schema } from './schema';
import { useFormValues } from './useFormValues';
import { FINAL, followRun, watchRun, type RunState } from '../../ui/actions/pressStore';

type FormCommand = Omit<Generated['commands'][number], 'input' | 'result'> & { input?: Schema; result?: Schema };
export type FormValue = Omit<Generated, 'commands'> & { commands: FormCommand[] };

// Outcome is where the run of the form stands.
type Outcome = RunState & { process?: number };

// Still is set around a form answered already: it shows the values it was sent with and takes no other.
export const Still = createContext(false);

// Form asks for the input of a command by its schema, calls it and shows the result under the form.
export function Form({ value }: { value: FormValue }) {
  const { t } = useTranslation();
  const still = useContext(Still);
  const inDialog = useContext(DialogClose);
  const close = value.keep_open ? undefined : inDialog;
  const [picked, setPicked] = useState(value.commands.length === 1 ? value.commands[0].name : '');
  const cmd = value.commands.find((c) => c.name === picked);
  const alive = useMountedRef();
  const ctx = useBlockContext();
  const form = useFormValues(value.values as Record<string, unknown> | undefined, value.record, cmd, alive);
  const [busy, setBusy] = useState(false);
  const [out, setOut] = useState<Outcome>();
  // failed is why the press of run or keep did not go through.
  const [failed, setFailed] = useState({ at: '', error: '' });
  const running = useRef(false);
  // key is the key of a submit until it gets an answer, so a submit again after a lost one is the same call.
  const key = useRef(new Kept());
  const props = cmd?.input?.properties ?? {};
  const fields = [...(cmd?.order ?? []).filter((k) => k in props), ...Object.keys(props).filter((k) => !cmd?.order?.includes(k))];
  const required = new Set(cmd?.input?.required ?? []);
  const ro = new Set(value.readonly ?? []);
  // An edit of a record sends the fields as the JSON of one; so does an answer in the chat, which edits nothing.
  const edit = !!value.send?.input && value.record !== undefined;
  const project = cmd?.project ?? value.project;

  const submit = async () => {
    if (!cmd || running.current) return;
    running.current = true;
    setFailed({ at: '', error: '' });
    setBusy(true);
    setOut(undefined);
    try {
      // The fixed fields are not drawn; their values go as the server gave them.
      const data = { ...await buildInput(props, form.values, form.files,
        { project: project ?? '', record: edit ? (value.values as Record<string, unknown> | undefined) ?? {} : undefined }), ...value.fixed };
      const k = key.current.for(data);
      const sent = value.send?.input
        ? await press(ctx, value.send, { [value.send.input]: JSON.stringify(data) }, k)
        : await press(ctx, { command: cmd.name }, data, k);
      key.current.answered(sent.lost);
      if (sent.error) {
        setFailed({ at: 'run', error: sent.error });
        return;
      }
      const res = sent.result;
      const hidden = Object.keys(props).filter((k) => props[k].writeOnly);
      if (hidden.length && alive.current) form.forget(hidden);
      if (Object.values(form.files).some((f) => f.length)) await sharedSent();
      const { started, topic } = outcome(sent);
      // A command that answers with a chat topic, such as one telling the master, opens it.
      if (topic) openTopic(topic);
      if (!started) {
        // An answer in the chat shows in the chat; the form folds.
        if (alive.current && !(value.send && !edit)) setOut({ state: 'done', result: res });
        close?.();
        return;
      }
      // In a dialog the dialog closes on a started process; the cockpit and the process page follow it.
      if (close) {
        close();
        return;
      }
      // The run is followed past what its press waited for, until it ends.
      const show = (p: RunState) => { if (alive.current) setOut({ state: p.state, result: p.result, error: p.error, process: started }); };
      show({ state: 'running' });
      const end = await watchRun(started);
      if (end) show(end);
      if (!end || !FINAL.includes(end.state)) await followRun(started, show, alive);
    } catch (e) {
      setFailed({ at: 'run', error: errorText(e) });
    } finally {
      running.current = false;
      if (alive.current) setBusy(false);
    }
  };

  return (
    <Stack gap="sm" data-form={cmd?.name ?? ''}>
      {value.commands.length > 1 && (
        <Select label={t('Command')} data={value.commands.map((c) => ({ value: c.name, label: `${c.title} (${c.name})` }))}
          value={picked || null} onChange={(v) => { setPicked(v ?? ''); form.reset(); setOut(undefined); }} data-pick />
      )}
      {cmd?.description && <Text size="sm" c="dimmed">{cmd.description}</Text>}
      {cmd && fields.map((name) => [name, props[name]] as const).map(([name, s]) => (
        <Field key={cmd.name + name} name={name} schema={s} value={form.values[name]} files={form.files[name] ?? []}
          readOnly={still || ro.has(name)} required={required.has(name) && !edit && !still} choices={value.choices?.[name]}
          onValue={(v) => form.edit(name, v)} onFiles={(f) => form.attach(name, f)} />
      ))}
      {cmd && !still && (
        <Group>
          <Failed error={failed.at === 'run' ? failed.error : ''} onClose={() => setFailed({ at: '', error: '' })}>
            <Button onClick={submit} loading={busy} data-submit>{edit ? t('Save') : value.send?.label || t('Run')}</Button>
          </Failed>
        </Group>
      )}
      {out && (
        <Stack gap="xs" data-outcome={out.state}>
          {!FINAL.includes(out.state) && (
            <Group gap="xs"><Loader size="xs" /><Text size="sm" c="dimmed">{t('#{{id}}: {{state}}', { id: out.process, state: out.state })}</Text></Group>
          )}
          {out.state === 'done' && <Result value={out.result} schema={edit ? undefined : cmd?.result} />}
          {out.state !== 'done' && FINAL.includes(out.state) && <Alert color="red" title={out.state}>{out.error}</Alert>}
        </Stack>
      )}
    </Stack>
  );
}
