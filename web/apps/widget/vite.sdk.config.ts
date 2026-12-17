import { defineConfig } from 'vite';

// sdk.js: the script a site loads with a classic <script> tag, so one IIFE file without imports.
export default defineConfig({
  build: {
    outDir: 'dist',
    emptyOutDir: false,
    lib: { entry: 'src/sdk/index.ts', formats: ['iife'], name: 'OmniWidget', fileName: () => 'sdk.js' },
  },
});
