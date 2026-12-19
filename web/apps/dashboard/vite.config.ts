import { createHash } from 'node:crypto';
import { readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig, type Plugin } from 'vite';

import { devProxy } from './dev-proxy.ts';

/**
 * Stamps dist/sw.js with a version taken from the build's manifest (spec 0030 §9.1): a new panel
 * brings a new service worker, so the browser installs it and the panel offers to reload.
 */
function versionServiceWorker(): Plugin {
  let outDir = 'dist';
  return {
    name: 'omni-version-sw',
    apply: 'build',
    configResolved(c) {
      outDir = c.build.outDir;
    },
    writeBundle() {
      const sw = join(outDir, 'sw.js');
      const manifest = readFileSync(join(outDir, '.vite', 'manifest.json'));
      const version = createHash('sha256').update(manifest).digest('hex').slice(0, 12);
      writeFileSync(sw, readFileSync(sw, 'utf8').replace("const VERSION = 'dev';", `const VERSION = '${version}';`));
    },
  };
}

// Routes are code-based, declared by each module (ADR-0036): no router plugin or generated tree.
export default defineConfig({
  plugins: [react(), tailwindcss(), versionServiceWorker()],
  // scripts/check-bundle.mjs reads the manifest to measure the initial load.
  build: { manifest: true },
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  server: {
    port: 5173,
    strictPort: true,
    proxy: devProxy,
  },
});
