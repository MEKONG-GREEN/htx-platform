import { randomUUID } from 'node:crypto';
import type { INestApplication } from '@nestjs/common';
import request from 'supertest';
import { SEED_IDS } from '@htx/db';
import { loginAs, startApp } from './helpers.js';

const TP_001 = '3c4d5e6f-0000-4000-8000-000000000003';

describe('households (e2e): phân quyền theo HTX', () => {
  let app: INestApplication;
  let sang: string; // Tổ kỹ thuật ở cả 2 HTX, Nông hộ chỉ được Xem
  let loc: string; // Giám đốc HTX Tân Phú
  let mai: string; // Giám đốc HTX Cây Trôm

  beforeAll(async () => {
    app = await startApp();
    sang = (await loginAs(app, 'sang')).accessToken;
    loc = (await loginAs(app, 'loc')).accessToken;
    mai = (await loginAs(app, 'mai')).accessToken;
  });
  afterAll(async () => {
    await app.close();
  });

  const get = (token: string, htxId: string, path = '/v1/households') =>
    request(app.getHttpServer())
      .get(path)
      .set('Authorization', `Bearer ${token}`)
      .set('X-Htx-Id', htxId);

  it('lists only households of the HTX in X-Htx-Id', async () => {
    const res = await get(sang, SEED_IDS.htxCayTrom).expect(200);
    expect(res.body.items.length).toBeGreaterThan(0);
    for (const h of res.body.items) expect(h.htxId).toBe(SEED_IDS.htxCayTrom);
  });

  it('cross-HTX: a member of another HTX cannot read', async () => {
    const res = await get(loc, SEED_IDS.htxCayTrom).expect(403);
    expect(res.body.code).toBe('FORBIDDEN');
  });

  it('cross-HTX: reading another HTX household by id returns NOT_FOUND', async () => {
    const res = await get(sang, SEED_IDS.htxCayTrom, `/v1/households/${TP_001}`).expect(404);
    expect(res.body.code).toBe('NOT_FOUND');
  });

  it('a module turned off for the HTX blocks access', async () => {
    const res = await get(sang, SEED_IDS.htxTanPhu).expect(403);
    expect(res.body.code).toBe('MODULE_DISABLED');
  });

  it('requires X-Htx-Id on module endpoints', async () => {
    await request(app.getHttpServer())
      .get('/v1/households')
      .set('Authorization', `Bearer ${sang}`)
      .expect(400);
  });

  it('view permission cannot create', async () => {
    await request(app.getHttpServer())
      .post('/v1/households')
      .set('Authorization', `Bearer ${sang}`)
      .set('X-Htx-Id', SEED_IDS.htxCayTrom)
      .set('Idempotency-Key', randomUUID())
      .send({ id: randomUUID(), code: 'X', headName: 'X', landAreaHa: '1' })
      .expect(403);
  });

  it('create requires Idempotency-Key and replays the same response on retry', async () => {
    const server = app.getHttpServer();
    const body = {
      id: randomUUID(),
      code: `E2E-${Date.now()}`,
      headName: 'Hộ thử nghiệm',
      landAreaHa: '1.25',
    };
    const post = (key?: string) => {
      const r = request(server)
        .post('/v1/households')
        .set('Authorization', `Bearer ${mai}`)
        .set('X-Htx-Id', SEED_IDS.htxCayTrom);
      return key ? r.set('Idempotency-Key', key) : r;
    };

    const missing = await post().send(body).expect(400);
    expect(missing.body.code).toBe('IDEMPOTENCY_KEY_REQUIRED');

    const key = randomUUID();
    const first = await post(key).send(body).expect(201);
    const retry = await post(key).send(body).expect(201);
    expect(retry.body).toEqual(first.body);
    expect(first.body).toMatchObject({
      code: body.code,
      landAreaHa: '1.25',
      htxId: SEED_IDS.htxCayTrom,
    });

    const list = await get(
      mai,
      SEED_IDS.htxCayTrom,
      `/v1/households?q=${encodeURIComponent('thử nghiệm')}&pageSize=100`,
    ).expect(200);
    expect(list.body.items.filter((h: { code: string }) => h.code === body.code)).toHaveLength(1);
  });
});
