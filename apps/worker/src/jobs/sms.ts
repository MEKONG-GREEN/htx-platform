import type { Logger } from 'pino';
import type { SmsJob } from '../queues.js';

const TEMPLATES: Record<SmsJob['template'], (p: Record<string, string>) => string> = {
  otp: (p) => `Ma xac thuc HTX: ${p['code'] ?? ''}. Het han sau 5 phut.`,
  task_reminder: (p) => `Nhac viec: ${p['task'] ?? ''} han ${p['due'] ?? ''}.`,
};

export function renderSms(job: SmsJob): string {
  return TEMPLATES[job.template](job.params);
}

export interface SmsSender {
  send(to: string, text: string): Promise<void>;
}

/** Local/staging: không gửi thật, chỉ ghi log (ẩn bớt số điện thoại). */
export function fakeSmsSender(log: Logger): SmsSender {
  return {
    send(to, text) {
      log.info({ to: `${to.slice(0, 3)}****${to.slice(-3)}`, text }, 'SMS (giả lập)');
      return Promise.resolve();
    },
  };
}
