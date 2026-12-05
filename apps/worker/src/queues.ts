import { z } from 'zod';

/** Tên queue và schema dữ liệu job. API đẩy job theo đúng schema này. */
export const QUEUES = { notify: 'notify' } as const;

export const SmsJobSchema = z.object({
  kind: z.literal('sms'),
  to: z.string().regex(/^0\d{9}$/),
  template: z.enum(['otp', 'task_reminder']),
  params: z.record(z.string(), z.string()),
});
export type SmsJob = z.infer<typeof SmsJobSchema>;
