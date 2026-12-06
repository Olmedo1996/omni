import { defineConfig } from 'orval';

// Generates web/packages/api-client from the bundled contract (make gen). Do not edit the output.
export default defineConfig({
  omni: {
    input: { target: '../contracts/openapi/dist/openapi.yaml' },
    output: {
      mode: 'split',
      target: 'packages/api-client/src/omni.ts',
      client: 'fetch',
      httpClient: 'fetch',
      baseUrl: '',
      mock: true,
      clean: true,
    },
  },
});
