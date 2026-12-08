'use client';

import { vi } from '@htx/shared';
import { ErrorBanner, Field, Strip, dangerButton, useDrawerForm } from '@/components/admin/form';
import { saveOtpSetting } from './actions';

const t = vi.otpSetting;

/** Form đổi công tắc OTP: luôn hỏi lý do; khi bật lại cho chọn bắt đổi mật khẩu (FN-08 luồng phụ). */
export function OtpForm({ enabled }: { enabled: boolean }) {
  const { state, onSubmit, pending } = useDrawerForm(saveOtpSetting);
  const next = !enabled;
  return (
    <form onSubmit={onSubmit} className="flex max-w-xl flex-col gap-4">
      <input type="hidden" name="enabled" value={String(next)} />
      <ErrorBanner errors={state.errors} message={state.message} />
      {next ? null : <Strip>{t.offEffect}</Strip>}
      <Field label={t.reason} required error={state.errors?.reason} htmlFor="reason">
        <input
          id="reason"
          name="reason"
          className="adm-inp"
          placeholder={t.reasonPh}
          maxLength={500}
        />
      </Field>
      {next ? (
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" name="requirePasswordChange" />
          {t.requireChange}
        </label>
      ) : null}
      <div>
        <button className={next ? 'adm-btn' : dangerButton} disabled={pending}>
          {next ? t.turnOn : t.turnOff}
        </button>
      </div>
    </form>
  );
}
