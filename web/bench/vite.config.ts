import { resolve } from 'node:path';
import { defineConfig } from 'vite';

// The bench pages: living cards (index), the shader host (shader) and its frame on the second origin (frame).
export default defineConfig({
  build: {
    rollupOptions: {
      input: Object.fromEntries(['index', 'shader', 'frame'].map((p) => [p, resolve(import.meta.dirname, `${p}.html`)])),
    },
  },
});
