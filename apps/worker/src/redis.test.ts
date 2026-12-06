import { Worker } from 'bullmq';
import { describe, expect, it } from 'vitest';
import { createRedisConnection } from './redis.js';

describe('createRedisConnection', () => {
  it('tạo được Worker BullMQ mà không lỗi thiếu ioredis', async () => {
    // Không nối Redis thật: lazyConnect và không thử lại.
    const connection = createRedisConnection('redis://127.0.0.1:1', {
      lazyConnect: true,
      retryStrategy: () => null,
    });
    const errors: Error[] = [];
    const worker = new Worker('test', async () => {}, { connection, autorun: false });
    worker.on('error', (err) => errors.push(err));
    await new Promise((resolve) => setTimeout(resolve, 50));

    expect(errors.map((e) => e.message).filter((m) => m.includes('ioredis'))).toEqual([]);
    expect(connection.options.maxRetriesPerRequest).toBeNull();

    await worker.close(true);
    connection.disconnect();
  });
});
