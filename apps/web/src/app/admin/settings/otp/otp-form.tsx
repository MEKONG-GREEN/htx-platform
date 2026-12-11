'use client';

import { vi } from '@htx/shared';
import { ErrorBanner, Field, useDrawerForm } from '@/components/admin/form';
import { saveOtpSetting } from './actions';

const t = vi.otpSetting;

/** Form đổi công tắc OTP: luôn hỏi lý do; khi bật lại cho chọn bắt đổi mật khẩu (FN-08 luồng phụ). */
export function OtpForm({ enabled }: { enabled: boolean }) {
  const { state, onSubmit, pending } = useDrawerForm(saveOtpSetting);
  const next = !enabled;
  return (
    <form onSubmit={onSubmit} className="flex flex-1 flex-col gap-3.5">
      <input type="hidden" name="enabled" value={String(next)} />
      <ErrorBanner errors={state.errors} message={state.message} />
      {next ? null : (
        <p className="rounded-md bg-warning-soft px-3.5 py-2.5 text-[13px] text-warning">
          {t.offEffect}
        </p>
      )}
      <Field label={t.reason} required error={state.errors?.reason} htmlFor="reason">
        <input
          id="reason"
          name="reason"
          className={`adm-inp ${state.errors?.reason ? 'adm-inp-bad' : ''}`}
          placeholder={t.reasonPh}
          maxLength={500}
          required
        />
      </Field>
      {next ? (
        <label className="flex cursor-pointer items-start gap-2.5 rounded-md border-[1.5px] border-border px-3.5 py-3 text-sm has-checked:border-primary-border has-checked:bg-row-highlight">
          <input
            type="checkbox"
            name="requirePasswordChange"
            className="mt-0.5 size-4 accent-primary"
          />
          <span>{t.requireChange}</span>
        </label>
      ) : null}
      <div className="mt-auto flex justify-end">
        <button
          className={
            next
              ? 'adm-btn'
              : 'inline-flex h-10 cursor-pointer items-center rounded-md bg-danger px-[18px] text-sm font-bold text-surface disabled:opacity-60'
          }
          disabled={pending}
        >
          {next ? t.turnOn : t.turnOff}
        </button>
      </div>
    </form>
  );
}
