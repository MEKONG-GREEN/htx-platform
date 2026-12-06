import path from 'node:path';
import { z } from 'zod';

const DEV_JWT_SECRET = 'dev-only-secret-change-me-dev-only-secret';

const EnvSchema = z
  .object({
    NODE_ENV: z.enum(['development', 'test', 'production']).default('development'),
    API_PORT: z.coerce.number().int().default(4000),
    API_DATABASE_URL: z.string().default('postgresql://htx:htx@localhost:5432/htx'),
    API_JWT_SECRET: z.string().min(32).default(DEV_JWT_SECRET),
    API_ACCESS_TOKEN_TTL_SECONDS: z.coerce
      .number()
      .int()
      .default(15 * 60),
    API_REFRESH_TOKEN_TTL_DAYS: z.coerce.number().int().default(30),
    API_CORS_ORIGINS: z.string().default('http://localhost:3000'),
    API_LOG_LEVEL: z.enum(['fatal', 'error', 'warn', 'info', 'debug', 'trace']).default('info'),
    /** Bật Swagger /docs. Mặc định: bật khi không phải production. */
    API_ENABLE_DOCS: z.enum(['true', 'false']).optional(),
  })
  .refine((env) => env.NODE_ENV !== 'production' || env.API_JWT_SECRET !== DEV_JWT_SECRET, {
    message: 'Production phải đặt API_JWT_SECRET riêng',
    path: ['API_JWT_SECRET'],
  });

export type Env = z.infer<typeof EnvSchema>;

let cached: Env | undefined;

/** Đọc và kiểm tra biến môi trường một lần; sai thì dừng app ngay khi khởi động. */
export function loadEnv(): Env {
  if (cached) return cached;
  try {
    process.loadEnvFile(path.join(import.meta.dirname, '../../../../.env'));
  } catch {
    // Không có file .env (CI, server): dùng biến môi trường có sẵn.
  }
  cached = EnvSchema.parse(process.env);
  return cached;
}
