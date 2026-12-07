import type { Action } from '../lib/catalog.gen';
import type { OutField, Widget } from '../lib/protocol.gen';

export interface Laid { lead: OutField[]; lines: OutField[]; inputs: string[]; actions: Action[] }

// cells are the columns and rows of a size such as 2x1.
function cells(size: string): [number, number] {
  const [w, h] = size.split('x').map(Number);
  return [w > 0 ? w : 1, h > 0 ? h : 1];
}

// lay places a widget's out, in and actions at a size by its roles (lead, line, button, hide); the rest by order:
// the first field leads, a line for each cell more, buttons from 2 cells, inputs from 4.
export function lay(w: Widget, size: string): Laid {
  const roles = w.roles?.[size] ?? {};
  const [cols, rows] = cells(size);
  const room = cols * rows;
  const laid: Laid = { lead: [], lines: [], inputs: [], actions: [] };
  w.out.forEach((f, i) => {
    const r = roles[`out:${f.name}`] ?? (i === 0 ? 'lead' : i < room ? 'line' : 'hide');
    if (r === 'lead') laid.lead.push(f);
    else if (r === 'line') laid.lines.push(f);
  });
  const props = (w.in as { properties?: Record<string, unknown> } | undefined)?.properties ?? {};
  for (const name of Object.keys(props)) if ((roles[`in:${name}`] ?? (room >= 4 ? 'line' : 'hide')) !== 'hide') laid.inputs.push(name);
  (w.actions ?? []).forEach((a, i) => { if ((roles[`action:${i}`] ?? (room >= 2 ? 'button' : 'hide')) !== 'hide') laid.actions.push(a); });
  return laid;
}
