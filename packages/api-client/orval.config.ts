import { defineConfig } from 'orval';

// Sinh client từ hợp đồng API của backend Go (apps/backend/api/openapi.yaml) bằng `pnpm api:gen`.
// Không sửa tay src/generated.
export default defineConfig({
  htx: {
    input: { target: '../../apps/backend/api/openapi.yaml' },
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
