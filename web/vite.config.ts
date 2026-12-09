import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { defineConfig, type Plugin } from 'vite';
import react from '@vitejs/plugin-react';

// extApps puts the MCP Apps library in the build: the second origin serves it to custom blocks as /ext-apps.js.
const extApps = (): Plugin => ({
  name: 'deck-ext-apps',
  generateBundle() {
    const file = createRequire(import.meta.url).resolve('@modelcontextprotocol/ext-apps/app-with-deps');
    this.emitFile({ type: 'asset', fileName: 'ext-apps.js', source: readFileSync(file) });
  },
});

// icons puts each Tabler outline icon in the build as icons/<name>.json, which the client loads one by one.
const icons = (): Plugin => ({
  name: 'deck-icons',
  generateBundle() {
    const file = new URL('./node_modules/@tabler/icons/tabler-nodes-outline.json', import.meta.url);
    const all = JSON.parse(readFileSync(file, 'utf8')) as Record<string, unknown>;
    for (const [name, nodes] of Object.entries(all)) {
      this.emitFile({ type: 'asset', fileName: `icons/${name}.json`, source: JSON.stringify(nodes) });
    }
  },
});

export default defineConfig({
  plugins: [react(), extApps(), icons()],
  base: '/',
  build: { outDir: 'dist', emptyOutDir: true, chunkSizeWarningLimit: 1500 },
});
