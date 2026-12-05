import path from 'node:path';
import { z } from 'zod';

const EnvSchema = z.object({
  NODE_ENV: z.enum(['development', 'test', 'production']).default('development'),
  WORKER_REDIS_URL: z.string().default('redis://localhost:6379'),
  /** fake: chỉ ghi log, không gửi SMS thật (mặc định ở local và staging). */
  WORKER_SMS_PROVIDER: z.enum(['fake', 'esms']).default('fake'),
  WORKER_LOG_LEVEL: z.enum(['error', 'warn', 'info', 'debug']).default('info'),
});

export type WorkerEnv = z.infer<typeof EnvSchema>;

export function loadEnv(): WorkerEnv {
  try {
    process.loadEnvFile(path.join(import.meta.dirname, '../../../.env'));
  } catch {
    // Không có .env: dùng biến môi trường có sẵn.
  }
  return EnvSchema.parse(process.env);
}
