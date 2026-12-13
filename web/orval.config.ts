import { defineConfig } from 'orval';

export default defineConfig({
  api: {
    input: '../api/openapi.yaml',
    output: {
      target: './src/lib/api/generated.ts',
      client: 'react-query',
      mode: 'single',
      override: {
        mutator: {
          path: './src/lib/api/http.ts',
          name: 'customFetch',
        },
      },
    },
  },
});
