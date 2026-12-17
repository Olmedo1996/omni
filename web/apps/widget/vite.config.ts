import { defineConfig } from 'vite';

import { devWidget } from './dev-server.ts';

// The iframe page (frame.html) and its assets, served under /widget/ by the API in production
// (WIDGET_ASSETS_DIR). sdk.js is a second build: vite.sdk.config.ts.
export default defineConfig({
  base: '/widget/',
  oxc: { jsx: { runtime: 'automatic', importSource: 'preact' } },
  plugins: [devWidget()],
  build: {
    manifest: true,
    rollupOptions: { input: 'frame.html' },
  },
  server: {
    port: 5174,
    strictPort: true,
    // The widget's API and socket run on the API (:8080) in development.
    proxy: { '/widget/v1': { target: 'http://127.0.0.1:8080', ws: true } },
  },
});
