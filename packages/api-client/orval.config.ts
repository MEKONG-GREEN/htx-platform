import { defineConfig } from 'orval';

// Sinh client từ openapi.json (do `pnpm api:gen` xuất từ apps/api). Không sửa tay src/generated.
export default defineConfig({
  htx: {
    input: { target: './openapi.json' },
    output: {
      target: './src/generated/endpoints.ts',
      schemas: './src/generated/model',
      client: 'fetch',
      mode: 'single',
      clean: true,
      override: {
        mutator: { path: './src/fetcher.ts', name: 'htxFetch' },
      },
    },
  },
});
