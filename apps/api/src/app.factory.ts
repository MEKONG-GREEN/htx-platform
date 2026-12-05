import type { INestApplication } from '@nestjs/common';
import { NestFactory } from '@nestjs/core';
import { Logger } from 'nestjs-pino';
import { AppModule } from './app.module.js';
import { loadEnv } from './config/env.js';

/** Dựng app với cùng cấu hình cho server, test và script xuất OpenAPI. */
export async function createApp(): Promise<INestApplication> {
  const env = loadEnv();
  const app = await NestFactory.create(AppModule, { bufferLogs: true });
  app.useLogger(app.get(Logger));
  app.setGlobalPrefix('v1', { exclude: ['health'] });
  app.enableCors({ origin: env.API_CORS_ORIGINS.split(',').map((s) => s.trim()) });
  app.enableShutdownHooks();
  return app;
}
