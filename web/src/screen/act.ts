import { invoke, fetchFile, saveBlob, upload, type Effect } from '../lib/api';
import type { Action } from '../lib/catalog.gen';
import { openTopic } from '../chat/chatStore';
import { go } from '../app/router';
import { watchRun } from '../ui/actions/pressStore';
import { pushStep } from '../settings/push';

// Done is what a call of a pressed button gave: its data and what it did.
export interface Done { result?: unknown; effect?: Effect }

// act does what a pressed button means and gives the answer of its call, made with the key of the press; a failed call
// throws; a button naming a step of the browser takes it around its call, a picture's before it. A chat button opens its topic, a new one with its draft in the input, a download button downloads its file, a following one opens the run it started.
export async function act(c: Action, key?: string): Promise<Done> {
  if (c.chat && !c.command && !c.screen) {
    openTopic('new', c.draft);
    return {};
  }
  if (c.screen) {
    const params = c.params as Record<string, string> | undefined;
    go({ project: c.project || undefined, screen: c.screen, record: c.record, params: params && Object.keys(params).length ? params : undefined });
    return {};
  }
  if (c.browser === 'picture') {
    const file = await picked();
    if (!file) return {};
    const [f] = await upload('master', [file]);
    const scheme = document.documentElement.getAttribute('data-mantine-color-scheme') === 'dark' ? 'dark' : 'light';
    c = { ...c, params: { ...c.params, file: String(f.id), scheme } };
  }
  const step = pushStep(c.browser, async () => (await invoke<{ key: string }>('deck.push_key_get', {})).data.key);
  const { data, effect } = await step((extra) => invoke(c.command!, { ...c.params, ...extra }, key));
  const done = { result: data, effect };
  const o = outcome(done);
  if (o.started) void watchRun(o.started);
  if (c.role === 'follows' && o.started) go({ screen: 'process', record: o.started });
  if (c.chat && o.topic) openTopic(o.topic);
  if (c.download && o.file) saveBlob(await fetchFile('/api/files/' + o.file.id), o.file.name);
  return done;
}

// picked is the picture the owner picks by the browser's file picker; none when the picker closes without one.
function picked(): Promise<File | undefined> {
  return new Promise((done) => {
    const input = Object.assign(document.createElement('input'), { type: 'file', accept: 'image/*', hidden: true });
    const end = (f?: File) => { input.remove(); done(f); };
    input.addEventListener('change', () => end(input.files?.[0]));
    input.addEventListener('cancel', () => end());
    document.body.append(input);
    input.click();
  });
}

// LINE is how long the line of a result a press ends with is at most.
const LINE = 200;

// lineOf is the line a result says of itself: a text, else its text, line, message or summary; '' when it says none.
export function lineOf(result: unknown): string {
  const o = (result && typeof result === 'object' ? result : {}) as Record<string, unknown>;
  const said = [result, o.line, o.text, o.message, o.summary].find((v): v is string => typeof v === 'string' && v.trim() !== '');
  const first = said?.trim().split('\n')[0] ?? '';
  return first.length > LINE ? first.slice(0, LINE - 1) + '…' : first;
}

// Outcome is what an answer of a call names: the process it started, or joined as it was running already, the topic
// of the chat it made, the file it made.
export interface Outcome { started?: number; running?: boolean; topic?: number; file?: { id: number; name: string } }

// outcome reads the answer of a call, one way for every caller: deck says a call started a process, whose id its data
// holds, and a run already going says so beside it.
export function outcome(d: Done): Outcome {
  const o = (d.result && typeof d.result === 'object' ? d.result : {}) as Record<string, unknown>;
  const run = d.effect === 'started' && typeof o.process === 'number';
  return {
    started: run ? o.process as number : undefined,
    running: run && o.running === true,
    topic: typeof o.topic === 'number' ? o.topic : undefined,
    file: typeof o.file === 'number' ? { id: o.file, name: typeof o.name === 'string' ? o.name : 'file' } : undefined,
  };
}
