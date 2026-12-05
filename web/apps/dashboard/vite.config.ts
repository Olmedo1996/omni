import { tanstackRouter } from '@tanstack/router-plugin/vite';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

// The router plugin must come before the React plugin. It reads tsr.config.json.
export default defineConfig({
  plugins: [tanstackRouter({ target: 'react', autoCodeSplitting: true }), react()],
  server: {
    port: 5173,
    strictPort: true,
    // In development the API runs on :8080; the dashboard calls relative /api/... URLs.
    proxy: { '/api': 'http://localhost:8080' },
  },
});
