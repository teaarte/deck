import i18n from '../lib/i18n';
import type { Data } from '../lib/catalog.gen';
import type { Message, Node, Patch, Screen } from '../lib/protocol.gen';

export type { Message, Node } from '../lib/protocol.gen';

// VERSION is the version of the protocol this client speaks.
export const VERSION = 'deck/1';

const isScreen = (m: Message): m is Screen => 'root' in m;

// Store holds a screen of the protocol: its nodes and each block's data by the block's id. Every read takes a ticket;
// a block's data is never replaced by a read older than the one it shows, nor the nodes by an older whole read.
export class Store {
  root?: string;
  nodes: Record<string, Node> = {};
  data: Record<string, Data | undefined> = {};
  private tickets = 0;
  private fresh: Record<string, number> = {};
  private shape = 0;
  private heard = new Set<() => void>();

  ticket = () => ++this.tickets;

  // since is the ticket of the read that gave the data of a block, 0 for none.
  since = (id: string) => this.fresh[id] ?? 0;

  // listen calls f after every change; it gives the call that stops it.
  listen = (f: () => void) => {
    this.heard.add(f);
    return () => { this.heard.delete(f); };
  };

  // apply takes the messages of one read made with ticket; a message of another version, or a patch op other than
  // the one deck sends, the block's data whole at path "", throws and changes nothing.
  apply(msgs: Message[], ticket: number) {
    for (const m of msgs) {
      const odd = isScreen(m) ? undefined : (m.ops as { op: string; path: string }[]).find((o) => o.op !== 'add' || o.path !== '');
      if (m.version !== VERSION || odd) {
        const got = odd ? `${m.version} ${odd.op} "${odd.path}"` : m.version ?? '?';
        throw new Error(i18n.t('This screen speaks {{got}}; this client speaks {{want}}. Reload the page.', { got, want: VERSION }));
      }
    }
    let changed = false;
    for (const m of msgs) changed = (isScreen(m) ? this.screen(m, ticket) : this.patch(m, ticket)) || changed;
    if (changed) for (const f of this.heard) f();
  }

  // screen takes a whole read; a node or data equal to the one shown stays the same object, so it draws nothing.
  private screen(m: Screen, ticket: number) {
    let changed = false;
    if (ticket >= this.shape) {
      this.shape = ticket;
      changed = this.root !== m.root;
      this.root = m.root;
      const nodes: Record<string, Node> = {};
      let same = Object.keys(m.nodes).length === Object.keys(this.nodes).length;
      for (const [id, n] of Object.entries(m.nodes)) {
        const was = this.nodes[id];
        nodes[id] = was && equal(was, n) ? was : n;
        same &&= nodes[id] === was;
      }
      if (!same) {
        this.nodes = nodes;
        changed = true;
      }
    }
    for (const [id, d] of Object.entries(m.data)) changed = this.put(id, d, ticket) || changed;
    return changed;
  }

  private patch(m: Patch, ticket: number) {
    let changed = false;
    for (const o of m.ops) changed = this.put(m.block, o.value, ticket) || changed;
    return changed;
  }

  private put(id: string, d: Data | undefined, ticket: number) {
    if ((this.fresh[id] ?? 0) > ticket) return false;
    this.fresh[id] = ticket;
    if (equal(this.data[id], d)) return false;
    this.data[id] = d;
    return true;
  }
}

// equal says two values of a read are the same, stopping at their first difference.
function equal(a: unknown, b: unknown): boolean {
  if (a === b) return true;
  if (typeof a !== 'object' || typeof b !== 'object' || a === null || b === null || Array.isArray(a) !== Array.isArray(b)) return false;
  const x = a as Record<string, unknown>, y = b as Record<string, unknown>;
  const ks = Object.keys(x);
  return ks.length === Object.keys(y).length && ks.every((k) => k in y && equal(x[k], y[k]));
}
