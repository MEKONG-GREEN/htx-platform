import type { INestApplication } from '@nestjs/common';
import request from 'supertest';
import { SEED_IDS, SEED_PHONES } from '@htx/db';
import { loginAs, PASSWORD, startApp } from './helpers.js';

describe('auth (e2e)', () => {
  let app: INestApplication;
  beforeAll(async () => {
    app = await startApp();
  });
  afterAll(async () => {
    await app.close();
  });

  it('GET /health reports the database is up', async () => {
    const res = await request(app.getHttpServer()).get('/health').expect(200);
    expect(res.body).toEqual({ status: 'ok', db: true });
  });

  it('logs in with a phone written with spaces and returns effective permissions', async () => {
    const res = await request(app.getHttpServer())
      .post('/v1/auth/login')
      .send({ phone: '0939 117 871', password: PASSWORD })
      .expect(200);
    expect(res.body.user.fullName).toBe('Phan Văn Lộc');
    expect(res.body.memberships).toHaveLength(1);
    const tanPhu = res.body.memberships[0];
    expect(tanPhu.htxId).toBe(SEED_IDS.htxTanPhu);
    // HTX Tân Phú không bật module Nông hộ nên Giám đốc cũng không có quyền này.
    expect(tanPhu.permissions.plan).toBe('edit');
    expect(tanPhu.permissions.household).toBeUndefined();
  });

  it('returns a Vietnamese error in the common error shape', async () => {
    const res = await request(app.getHttpServer())
      .post('/v1/auth/login')
      .send({ phone: SEED_PHONES.mai, password: 'sai-mat-khau' })
      .expect(401);
    expect(res.body).toEqual({
      code: 'INVALID_CREDENTIALS',
      message: 'Số điện thoại hoặc mật khẩu không đúng',
    });
  });

  it('rejects invalid input with field details', async () => {
    const res = await request(app.getHttpServer())
      .post('/v1/auth/login')
      .send({ phone: '123', password: '' })
      .expect(400);
    expect(res.body.code).toBe('VALIDATION_FAILED');
    expect(res.body.details).toEqual(
      expect.arrayContaining([expect.objectContaining({ path: 'phone' })]),
    );
  });

  it('locks the account after 5 wrong passwords', async () => {
    const server = app.getHttpServer();
    for (let i = 0; i < 4; i++) {
      await request(server)
        .post('/v1/auth/login')
        .send({ phone: SEED_PHONES.admin, password: 'sai' })
        .expect(401);
    }
    const fifth = await request(server)
      .post('/v1/auth/login')
      .send({ phone: SEED_PHONES.admin, password: 'sai' })
      .expect(423);
    expect(fifth.body.code).toBe('ACCOUNT_LOCKED');
    // Đúng mật khẩu vẫn bị chặn khi đang khóa.
    await request(server)
      .post('/v1/auth/login')
      .send({ phone: SEED_PHONES.admin, password: PASSWORD })
      .expect(423);
  });

  it('rotates refresh tokens and rejects reuse of an old one', async () => {
    const { refreshToken } = await loginAs(app, 'sang');
    const server = app.getHttpServer();
    const rotated = await request(server)
      .post('/v1/auth/refresh')
      .send({ refreshToken })
      .expect(200);
    expect(rotated.body.refreshToken).not.toBe(refreshToken);
    await request(server).post('/v1/auth/refresh').send({ refreshToken }).expect(401);
    // Token mới cũng bị thu hồi vì token cũ bị dùng lại (nghi lộ token).
    await request(server)
      .post('/v1/auth/refresh')
      .send({ refreshToken: rotated.body.refreshToken })
      .expect(401);
  });

  it('requires a token for protected endpoints', async () => {
    const res = await request(app.getHttpServer()).get('/v1/auth/memberships').expect(401);
    expect(res.body.code).toBe('UNAUTHENTICATED');
  });
});
