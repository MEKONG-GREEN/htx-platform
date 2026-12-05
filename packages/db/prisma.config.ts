import path from 'node:path';
import { defineConfig } from 'prisma/config';

// Biến môi trường đặt ở file .env gốc repo (copy từ .env.example).
try {
  process.loadEnvFile(path.join(import.meta.dirname, '../../.env'));
} catch {
  // CI và server truyền biến môi trường trực tiếp, không có file .env.
}

export default defineConfig({
  schema: 'prisma/schema.prisma',
  migrations: {
    path: 'prisma/migrations',
    seed: 'tsx prisma/seed.ts',
  },
  datasource: {
    url: process.env.API_DATABASE_URL ?? '',
  },
});
