import type { Action } from '../lib/catalog.gen';
import type { BlockPort } from '../screen/port';
import { press } from '../screen/press';

// opener is the button a click on a row presses: the move to a screen or the outside site of its primary button,
// else the move of its opener.
export const opener = (actions: Action[] | undefined) =>
  actions?.find((a) => a.primary && (a.screen || a.url)) ?? actions?.find((a) => a.role === 'opens' && a.screen);

// site is the host an outside url leads to, which a button or a row shows; '' for none.
export const site = (url: string | undefined) => {
  try {
    return url ? new URL(url).host : '';
  } catch {
    return '';
  }
};

// opens says a button is the row's plain opener, its open or a move to the page of its own record, which the row
// itself presses and so stands nowhere as a button; a call to act, as Add the key, stays one.
export const opens = (actions: Action[] | undefined) => {
  const act = opener(actions);
  const params = (act?.params ?? {}) as Record<string, unknown>;
  const plain = !!act && (act.role === 'opens' || !!act.url || !act.verb && act.record != null && !params.dialog && !params.tab);
  return (a: Action) => plain && a === act;
};

// rowOpen is what a click on a row, or Enter on it, does: press its opener through the port of its block; a line
// not of a table is a link to screen readers.
export function rowOpen(actions: Action[] | undefined, ctx: BlockPort | undefined, tableRow = false) {
  const act = opener(actions);
  if (!act) return {};
  const inner = (t: EventTarget) => !!(t as HTMLElement).closest('button, a, input, textarea, [role="button"], [role="combobox"]');
  return {
    'data-opens': true,
    tabIndex: 0,
    role: tableRow ? undefined : 'link',
    title: site(act.url) || undefined,
    style: { cursor: 'pointer' },
    onClick: (e: { target: EventTarget; currentTarget: EventTarget }) => {
      // A click from a portal, such as a picker's option, bubbles here through React but is not inside the row.
      if (!(e.currentTarget as Node).contains(e.target as Node)) return;
      if (inner(e.target) && e.target !== e.currentTarget) return;
      if (window.getSelection()?.toString()) return;
      void press(ctx, act);
    },
    onKeyDown: (e: { key: string; target: EventTarget; currentTarget: EventTarget }) => {
      if (e.key === 'Enter' && e.target === e.currentTarget) void press(ctx, act);
    },
  };
}
