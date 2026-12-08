import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vitest/config';

// Test logic thuần (src/logic), không chạy component React Native.
export default defineConfig({
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  test: { include: ['src/**/*.test.ts'] },
});
