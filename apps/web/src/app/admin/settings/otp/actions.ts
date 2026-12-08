'use server';

import { adminSetOtpEnabled } from '@htx/api-client';
import { type FormState, field, mutate } from '@/lib/admin';

/** Bật / Tắt công tắc "Gửi OTP và email kích hoạt" kèm lý do (FN-08 BR-04, luồng phụ). */
export async function saveOtpSetting(_prev: FormState, form: FormData): Promise<FormState> {
  const enabled = field(form, 'enabled') === 'true';
  return mutate(
    (o) =>
      adminSetOtpEnabled(
        {
          enabled,
          reason: field(form, 'reason') ?? '',
          requirePasswordChange: enabled && field(form, 'requirePasswordChange') === 'on',
        },
        o,
      ),
    `/admin/settings/otp?done=${enabled ? 'on' : 'off'}`,
  );
}
