import { Worker } from 'bullmq';
import { pino } from 'pino';
import { loadEnv } from './env.js';
import { fakeSmsSender, renderSms } from './jobs/sms.js';
import { QUEUES, SmsJobSchema } from './queues.js';
import { createRedisConnection } from './redis.js';

const env = loadEnv();
const log = pino({ level: env.WORKER_LOG_LEVEL });
const sms = fakeSmsSender(log); // TODO: thêm nhà cung cấp SMS thật khi WORKER_SMS_PROVIDER=esms

const connection = createRedisConnection(env.WORKER_REDIS_URL);

const notifyWorker = new Worker(
  QUEUES.notify,
  async (job) => {
    const data = SmsJobSchema.parse(job.data);
    // Job có thể chạy lại khi lỗi: dùng job.id làm khóa chống gửi trùng ở nhà cung cấp.
    await sms.send(data.to, renderSms(data));
  },
  { connection, concurrency: 5 },
);

notifyWorker.on('failed', (job, err) => log.error({ jobId: job?.id, err }, 'Job lỗi'));
log.info({ queues: Object.values(QUEUES) }, 'Worker đã chạy');

const shutdown = async () => {
  await notifyWorker.close();
  connection.disconnect();
  process.exit(0);
};
process.on('SIGTERM', () => void shutdown());
process.on('SIGINT', () => void shutdown());
