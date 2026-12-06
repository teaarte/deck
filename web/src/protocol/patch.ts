import type { PatchOp } from '../lib/protocol.gen';

type Doc = unknown;

// pointer is the tokens of a JSON Pointer (RFC 6901), none for the whole document.
const pointer = (p: string): string[] => {
  if (p === '') return [];
  if (!p.startsWith('/')) throw new Error('not a JSON Pointer: ' + p);
  return p.slice(1).split('/').map((t) => t.replace(/~1/g, '/').replace(/~0/g, '~'));
};

const isObj = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null;

// parent walks to the container of the last token of path.
function parent(doc: Doc, path: string): { box: Record<string, unknown> | unknown[]; key: string } {
  const ts = pointer(path);
  if (ts.length === 0) throw new Error('no parent of the whole document');
  let at: unknown = doc;
  for (const t of ts.slice(0, -1)) {
    if (!isObj(at)) throw new Error('no path ' + path);
    at = Array.isArray(at) ? at[Number(t)] : at[t];
  }
  if (!isObj(at)) throw new Error('no path ' + path);
  return { box: at, key: ts[ts.length - 1] };
}

const get = (doc: Doc, path: string): unknown => {
  let at: unknown = doc;
  for (const t of pointer(path)) {
    if (!isObj(at) || !(t in at)) throw new Error('no path ' + path);
    at = Array.isArray(at) ? at[Number(t)] : at[t];
  }
  return at;
};

function put(doc: Doc, path: string, value: unknown, insert: boolean): Doc {
  if (path === '') return value;
  const { box, key } = parent(doc, path);
  if (Array.isArray(box)) {
    const i = key === '-' ? box.length : Number(key);
    if (!Number.isInteger(i) || i < 0 || i > box.length) throw new Error('no index ' + path);
    box.splice(i, insert ? 0 : 1, value);
  } else box[key] = value;
  return doc;
}

function drop(doc: Doc, path: string): Doc {
  const { box, key } = parent(doc, path);
  if (Array.isArray(box)) box.splice(Number(key), 1);
  else if (key in box) delete box[key];
  else throw new Error('no path ' + path);
  return doc;
}

// applyPatch is doc after the ops of a JSON Patch (RFC 6902), a new value; doc stays as it was, and a failed op throws.
export function applyPatch<T>(doc: T, ops: PatchOp[]): T {
  let d: Doc = doc === undefined ? undefined : structuredClone(doc);
  for (const o of ops) {
    switch (o.op) {
      case 'add': d = put(d, o.path, o.value, true); break;
      case 'replace': get(d, o.path); d = put(d, o.path, o.value, false); break;
      case 'remove': d = drop(d, o.path); break;
      case 'move': { const v = get(d, o.from!); d = put(drop(d, o.from!), o.path, v, true); break; }
      case 'copy': d = put(d, o.path, structuredClone(get(d, o.from!)), true); break;
      case 'test':
        if (JSON.stringify(get(d, o.path)) !== JSON.stringify(o.value)) throw new Error('test failed at ' + o.path);
        break;
    }
  }
  return d as T;
}
