import { fileURLToPath } from 'node:url';

import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

// Routes are code-based, declared by each module (ADR-0036): no router plugin or generated tree.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  // scripts/check-bundle.mjs reads the manifest to measure the initial load.
  build: { manifest: true },
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  server: {
    port: 5173,
    strictPort: true,
    // In development the API runs on :8080; the dashboard calls relative /api/... URLs.
    // /webhooks too: the webhook URL of an inbox is built on APP_PUBLIC_URL (this server in development).
    proxy: { '/api': 'http://127.0.0.1:8080', '/webhooks': 'http://127.0.0.1:8080' },
  },
});
