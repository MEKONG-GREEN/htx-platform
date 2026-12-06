import { Redis, type RedisOptions } from 'ioredis';

/**
 * Client Redis cho BullMQ. Từ BullMQ 6, ioredis là phụ thuộc tùy chọn: truyền `{ url }` mà thiếu ioredis
 * thì Worker lỗi "could not load the optional 'ioredis' package" và không nhận job nào.
 * Worker cần `maxRetriesPerRequest: null` vì dùng lệnh chặn chờ job.
 */
export function createRedisConnection(url: string, options: RedisOptions = {}): Redis {
  return new Redis(url, { ...options, maxRetriesPerRequest: null });
}
