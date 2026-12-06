// Writes src/lib/catalog.gen.ts, the types of block data and props, and src/lib/protocol.gen.ts, of the protocol's
// messages, from schemas/catalog.json; src/lib/frame.gen.ts, of the results of the frame's reads, from schemas/frame.json.
import { compile } from 'json-schema-to-typescript';
import { readFileSync, writeFileSync } from 'node:fs';

const { $defs, components } = JSON.parse(readFileSync(new URL('../../schemas/catalog.json', import.meta.url), 'utf8'));
// MESSAGES are the $defs of the protocol's messages; the rest are of block data.
const MESSAGES = ['version', 'message', 'screen', 'patch', 'jsonPatch', 'patchOp', 'node', 'widget', 'outField', 'series', 'skin', 'skinLook', 'amount', 'readState'];
const title = (name) => name[0].toUpperCase() + name.slice(1);
const options = (file) => ({ bannerComment: `// Code generated from schemas/catalog.json by scripts/catalog-types.mjs. DO NOT EDIT.${file}`, additionalProperties: false, unreachableDefinitions: true });
// shown is what the master writes, which the server reads: the client gets it as block data.
const { values, shown, ...rest } = $defs;
const defs = Object.fromEntries(Object.entries(rest).filter(([k]) => !MESSAGES.includes(k)));
delete values.description;
for (const [name, v] of Object.entries(values)) defs[title(name) + 'Value'] = v;
// A prop as a block draws it: children are ids, the data and the other data a block reads are the value at their path.
const drawn = (p, key) => {
  if (key === 'data' || p.$ref?.endsWith('/DynamicValue') && p.description?.startsWith('value:')) return { $ref: '#/$defs/data' };
  if (p.$ref?.endsWith('/ChildList')) return { type: 'array', items: { type: 'string' }, description: p.description };
  return p;
};
for (const [name, c] of Object.entries(components)) {
  const properties = Object.fromEntries(Object.entries(c.properties).map(([k, p]) => [k, drawn(p, k)]));
  defs[title(name) + 'Props'] = { type: 'object', additionalProperties: false, required: (c.required ?? []).filter((k) => k !== 'data'), properties };
}
const refs = (ds) => Object.fromEntries(Object.keys(ds).map((k) => [k, { $ref: '#/$defs/' + k }]));
const ts = await compile({ title: 'Catalog', type: 'object', $defs: defs, properties: refs(defs) }, 'Catalog', options(''));
writeFileSync(new URL('../src/lib/catalog.gen.ts', import.meta.url), ts.replace(/export type Action1 = Action;\n/g, ''));

// The messages name block data and a button by the types of catalog.gen.ts.
const named = { '#/$defs/data': 'Data', '#/$defs/action': 'Action' };
const name = (v) => (Array.isArray(v) ? v.map(name) : v && typeof v === 'object'
  ? (named[v.$ref] ? { tsType: named[v.$ref] } : Object.fromEntries(Object.entries(v).map(([k, x]) => [k, name(x)]))) : v);
const messages = Object.fromEntries(MESSAGES.map((k) => [k, name($defs[k])]));
const pts = await compile({ title: 'Protocol', type: 'object', $defs: messages, properties: refs(Object.fromEntries(MESSAGES.map((k) => [k, 1]))) }, 'Protocol',
  options("\nimport type { Action, Data } from './catalog.gen';"));
writeFileSync(new URL('../src/lib/protocol.gen.ts', import.meta.url), pts);

// src/lib/frame.gen.ts is the types of the results of the reads the frame calls, from schemas/frame.json; a button in
// them, an object of the fields of the catalog's action, is the Action of catalog.gen.ts.
const frame = JSON.parse(readFileSync(new URL('../../schemas/frame.json', import.meta.url), 'utf8'));
const pressKeys = Object.keys($defs.action.properties).sort().join(' ');
const press = (v) => (Array.isArray(v) ? v.map(press) : v && typeof v === 'object'
  ? (v.properties && Object.keys(v.properties).sort().join(' ') === pressKeys ? { tsType: 'Action' } : Object.fromEntries(Object.entries(v).map(([k, x]) => [k, press(x)]))) : v);
const reads = Object.fromEntries(Object.entries(frame.$defs).map(([k, v]) => [k.split('_').map(title).join(''), press(v)]));
const fts = await compile({ title: 'Frame', type: 'object', $defs: reads, properties: refs(reads) }, 'Frame',
  { ...options(''), bannerComment: "// Code generated from schemas/frame.json by scripts/catalog-types.mjs. DO NOT EDIT.\nimport type { Action } from './catalog.gen';" });
writeFileSync(new URL('../src/lib/frame.gen.ts', import.meta.url), fts);
