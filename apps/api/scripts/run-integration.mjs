/**
 * Chạy test tích hợp API trên Postgres thật (DB riêng cho test, không dùng DB dev).
 *   TEST_DATABASE_URL mặc định: postgresql://htx:htx@localhost:5432/htx_test
 * Các bước: migrate deploy → seed (chạy lại được nhiều lần) → vitest e2e.
 */
import { execSync } from 'node:child_process';

const url = process.env.TEST_DATABASE_URL ?? 'postgresql://htx:htx@localhost:5432/htx_test';
const env = { ...process.env, API_DATABASE_URL: url, NODE_ENV: 'test' };
const run = (cmd) => execSync(cmd, { stdio: 'inherit', env });

run('pnpm --filter @htx/db migrate:deploy');
run('pnpm --filter @htx/db seed');
run('pnpm exec vitest run --config vitest.config.e2e.ts');
