import { describe, expect, it } from 'vitest';
import { SmsJobSchema } from '../queues.js';
import { renderSms } from './sms.js';

describe('sms job', () => {
  it('renders the OTP template without Vietnamese diacritics (SMS-safe)', () => {
    const job = SmsJobSchema.parse({
      kind: 'sms',
      to: '0939117871',
      template: 'otp',
      params: { code: '123456' },
    });
    expect(renderSms(job)).toBe('Ma xac thuc HTX: 123456. Het han sau 5 phut.');
  });

  it('rejects invalid phone numbers', () => {
    expect(() =>
      SmsJobSchema.parse({ kind: 'sms', to: '123', template: 'otp', params: {} }),
    ).toThrow();
  });
});
