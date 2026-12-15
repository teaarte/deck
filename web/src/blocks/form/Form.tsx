import { createContext, useContext, useRef, useState } from 'react';
import { Alert, Button, Collapse, Group, Loader, Select, Stack, Text } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { DialogClose } from '../../screen/dialogContext';
import { DraftAt } from '../../screen/draft';
import { outcome } from '../../screen/act';
import { openTopic } from '../../chat/chatStore';
import { press, useBlockContext } from '../../screen/press';
import { errorText, Kept } from '../../lib/api';
import { sharedSent } from '../../lib/share';
import { Failed } from '../../ui/actions/Failed';
import { Details } from '../../ui/Details';
import type { FormValue as Generated } from '../../lib/catalog.gen';
import { useMountedRef } from '../../hooks/useMountedRef';
import { Field } from './Field';
import { Result } from './Result';
import { buildInput, isSecret, type Schema } from './schema';
import { useFormValues } from './useFormValues';
import { FINAL, followRun, watchRun, type RunState } from '../../ui/actions/pressStore';

// blank says a field holds nothing the owner gave: no text, no item, no file.
const blank = (v: unknown, files?: File[]) => (v === undefined || v === null || v === '' || (Array.isArray(v) && !v.length)) && !files?.length;

// atFields are the fields a refusal of the input names, each with what it says of it: "missing property 'model'" or
// "tpm: got string, want number" after "input of <command>: ".
export function atFields(error: string, fields: string[]): Record<string, string> {
  const out: Record<string, string> = {};
  const [, said] = error.split(/input of [\w.]+: /);
  for (const part of (said ?? '').split('; ')) {
    const missing = /^missing propert(?:y|ies) (.+)$/.exec(part);
    if (missing) {
      for (const n of fields) if (missing[1].includes(`'${n}'`)) out[n] = '';
      continue;
    }
    const at = /^(\w+)(?:\/\S*)?: (.+)$/.exec(part);
    if (at && fields.includes(at[1])) out[at[1]] = at[2];
  }
  return out;
}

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
  const at = useContext(DraftAt);
  const form = useFormValues(value.values as Record<string, unknown> | undefined, value.record, cmd, alive,
    at && cmd && !still ? `${at}\n${cmd.name}` : undefined);
  const [busy, setBusy] = useState(false);
  const [out, setOut] = useState<Outcome>();
  // failed is why the press of run or keep did not go through.
  const [failed, setFailed] = useState({ at: '', error: '' });
  // wrong are the fields to fix before the call goes, each with what is wrong; more opens the folded fields.
  const [wrong, setWrong] = useState<Record<string, string>>({});
  const [more, setMore] = useState(false);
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
  // A form of more than five fields shows those it needs, the required ones, those given a value and those offered
  // values to pick; the rest fold.
  const given = (value.values ?? {}) as Record<string, unknown>;
  const folds = !edit && !still && fields.length > 5;
  const main = folds ? fields.filter((n) => required.has(n) || !blank(given[n]) || !!value.choices?.[n]) : fields;
  const rest = fields.filter((n) => !main.includes(n));
  // The command's description and those of its fields, written for agents too, stand folded under the details.
  const details = [cmd?.description ?? '', ...fields.filter((n) => props[n].description).map((n) => `${props[n].title || n}: ${props[n].description}`)]
    .filter(Boolean).join('\n\n');
  const mark = (marks: Record<string, string>) => {
    setWrong(Object.fromEntries(Object.entries(marks).map(([n, why]) => [n, why || t('Fill this in')])));
    if (Object.keys(marks).some((n) => rest.includes(n))) setMore(true);
  };

  const submit = async () => {
    if (!cmd || running.current) return;
    const empty = edit || still ? [] : fields.filter((n) => required.has(n) && blank(form.values[n], form.files[n]));
    if (empty.length) {
      mark(Object.fromEntries(empty.map((n) => [n, ''])));
      return;
    }
    setWrong({});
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
        : await press(ctx, cmd.action, data, k);
      key.current.answered(sent.lost);
      if (sent.error) {
        const at = atFields(sent.error, fields);
        if (Object.keys(at).length) mark(at);
        else setFailed({ at: 'run', error: sent.error });
        return;
      }
      form.sent();
      const res = sent.result;
      const hidden = Object.keys(props).filter((k) => isSecret(props[k]));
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

  const unmark = (name: string) => { if (wrong[name] !== undefined) setWrong(({ [name]: _, ...others }) => others); };
  const field = (name: string) => cmd && (
    <Field key={cmd.name + name} name={name} schema={props[name]} value={form.values[name]} files={form.files[name] ?? []}
      readOnly={still || ro.has(name)} required={required.has(name) && !edit && !still} choices={value.choices?.[name]}
      error={wrong[name]} onValue={(v) => { unmark(name); form.edit(name, v); }} onFiles={(f) => { unmark(name); form.attach(name, f); }} />
  );

  return (
    <Stack gap="sm" data-form={cmd?.name ?? ''}>
      {value.commands.length > 1 && (
        <Select label={t('Command')} data={value.commands.map((c) => ({ value: c.name, label: c.title }))}
          value={picked || null} onChange={(v) => { setPicked(v ?? ''); form.reset(); setOut(undefined); }} data-pick />
      )}
      {cmd && main.map(field)}
      {cmd && rest.length > 0 && (
        <>
          <Button variant="subtle" size="compact-sm" onClick={() => setMore((o) => !o)} data-folded={!more} style={{ alignSelf: 'flex-start' }}>
            {t('More')} ({rest.length})
          </Button>
          <Collapse expanded={more}><Stack gap="sm">{rest.map(field)}</Stack></Collapse>
        </>
      )}
      {details && <Details text={details} />}
      {cmd && !still && (
        <Group>
          <Failed error={failed.at === 'run' ? failed.error : ''} onClose={() => setFailed({ at: '', error: '' })}>
            <Button onClick={submit} loading={busy} data-submit>{value.send?.label || cmd.action.label || t('Run')}</Button>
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
