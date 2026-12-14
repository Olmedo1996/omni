import { fileURLToPath } from 'node:url';

import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

import { devProxy } from './dev-proxy.ts';

// Routes are code-based, declared by each module (ADR-0036): no router plugin or generated tree.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  // scripts/check-bundle.mjs reads the manifest to measure the initial load.
  build: { manifest: true },
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  server: {
    port: 5173,
    strictPort: true,
    proxy: devProxy,
  },
});
