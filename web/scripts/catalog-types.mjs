// Writes src/lib/catalog.gen.ts, the types of block data and of block props, and src/lib/protocol.gen.ts, the types of
// the protocol's messages, from schemas/catalog.json.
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
