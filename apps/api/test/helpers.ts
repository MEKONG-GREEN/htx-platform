import type { INestApplication } from '@nestjs/common';
import request from 'supertest';
import { SEED_PHONES } from '@htx/db';
import { createApp } from '../src/app.factory.js';

export const PASSWORD = process.env.SEED_PASSWORD ?? 'Htx@2026';

export async function startApp(): Promise<INestApplication> {
  const app = await createApp();
  await app.init();
  return app;
}

export async function loginAs(
  app: INestApplication,
  who: keyof typeof SEED_PHONES,
): Promise<{ accessToken: string; refreshToken: string }> {
  const res = await request(app.getHttpServer())
    .post('/v1/auth/login')
    .send({ phone: SEED_PHONES[who], password: PASSWORD, deviceId: 'e2e' })
    .expect(200);
  return res.body as { accessToken: string; refreshToken: string };
}
