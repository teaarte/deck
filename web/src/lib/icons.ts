import { createStore, useStore } from './store';

type Node = [string, Record<string, string>];
export type Nodes = Node[];

// Each Tabler outline icon loads alone, by its name, from the build's icons/<name>.json.
// An icon is null when its name is unknown or its load failed, absent while it loads.
const icons = createStore<Record<string, Nodes | null>>({});
const loading = new Set<string>();
const put = (name: string, got: Nodes | null) => icons.set({ ...icons.get(), [name]: got });
export function loadIcon(name: string) {
  if (loading.has(name) || name in icons.get()) return;
  if (!/^[a-z0-9-]+$/.test(name)) return put(name, null);
  loading.add(name);
  fetch(`${import.meta.env.BASE_URL}icons/${name}.json`)
    .then((r) => (r.ok ? r.json() : null))
    .catch(() => null)
    .then((got: unknown) => {
      loading.delete(name);
      put(name, Array.isArray(got) ? (got as Nodes) : null);
    });
}
export const useIcon = (name?: string) => useStore(icons, (all) => (name ? all[name] : null));
