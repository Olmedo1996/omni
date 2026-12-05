import { defineConfig } from 'orval';

// Generates web/packages/api-client from the bundled contract (make gen). Do not edit the output.
export default defineConfig({
  omni: {
    input: { target: '../contracts/openapi/dist/openapi.yaml' },
    output: {
      mode: 'split',
      target: 'packages/api-client/src/omni.ts',
      client: 'react-query',
      httpClient: 'fetch',
      baseUrl: '',
      mock: true,
      clean: true,
      override: { query: { version: 5 } },
    },
  },
});
