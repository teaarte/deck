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
    for (const m of msgs) {
      if (isScreen(m)) this.screen(m, ticket);
      else this.patch(m, ticket);
    }
    for (const f of this.heard) f();
  }

  private screen(m: Screen, ticket: number) {
    if (ticket >= this.shape) {
      this.shape = ticket;
      this.root = m.root;
      this.nodes = m.nodes;
    }
    for (const [id, d] of Object.entries(m.data)) this.put(id, d, ticket);
  }

  private patch(m: Patch, ticket: number) {
    for (const o of m.ops) this.put(m.block, o.value, ticket);
  }

  private put(id: string, d: Data | undefined, ticket: number) {
    if ((this.fresh[id] ?? 0) > ticket) return;
    this.fresh[id] = ticket;
    this.data[id] = d;
  }
}
