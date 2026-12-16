'use client';

import { useActionState, useState } from 'react';
import { vi } from '@htx/shared';
import { logoutAction } from '../actions';
import { type NewPasswordState, newPasswordAction } from './actions';

const t = vi.newPassword;
const input =
  'h-12 rounded-md border-[1.5px] bg-surface px-3 text-base font-normal outline-none focus:border-primary';

/** Form đặt mật khẩu mới: hai ô mật khẩu, lỗi tô đỏ đúng ô; Đăng xuất nếu không muốn đổi lúc này. */
export function NewPasswordForm() {
  const [state, action, pending] = useActionState<NewPasswordState, FormData>(
    newPasswordAction,
    {},
  );
  return (
    <div className="flex flex-col gap-4">
      <form action={action} className="flex flex-col gap-4" noValidate>
        <Field name="password" label={t.password} hint={t.hint} error={state.password} autoFocus />
        <Field name="confirm" label={t.confirm} error={state.confirm} />
        {state.form ? (
          <p
            role="alert"
            className="rounded-md border border-danger-border bg-danger-soft px-3 py-2 text-sm text-danger"
          >
            {state.form}
          </p>
        ) : null}
        <button
          type="submit"
          disabled={pending}
          className="mt-2 h-12 cursor-pointer rounded-md bg-primary font-bold text-white hover:bg-primary-pressed disabled:opacity-60"
        >
          {pending ? vi.common.loading : t.save}
        </button>
      </form>
      <form action={logoutAction}>
        <button
          type="submit"
          className="h-11 w-full cursor-pointer rounded-md border-[1.5px] border-border font-bold text-text-muted"
        >
          {vi.auth.signOut}
        </button>
      </form>
    </div>
  );
}

function Field({
  name,
  label,
  hint,
  error,
  autoFocus,
}: {
  name: string;
  label: string;
  hint?: string;
  error?: string;
  autoFocus?: boolean;
}) {
  const [show, setShow] = useState(false);
  const describedBy = error ? `${name}-error` : hint ? `${name}-hint` : undefined;
  return (
    <label className="flex flex-col gap-1 text-sm font-bold">
      {label}
      <span className="relative flex">
        <input
          name={name}
          type={show ? 'text' : 'password'}
          autoComplete="new-password"
          autoFocus={autoFocus}
          required
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy}
          className={`${input} w-full pr-16 ${error ? 'border-danger' : 'border-border'}`}
        />
        {/* Hiện/Ẩn mật khẩu như màn đăng nhập mobile (PasswordField). */}
        <button
          type="button"
          onClick={() => setShow((v) => !v)}
          aria-pressed={show}
          className="absolute inset-y-0 right-0 cursor-pointer px-3 text-sm font-bold text-primary"
        >
          {show ? vi.main.hide : vi.main.show}
        </button>
      </span>
      {error ? (
        <span id={`${name}-error`} className="text-[13px] font-normal text-danger">
          {error}
        </span>
      ) : hint ? (
        <span id={`${name}-hint`} className="text-[13px] font-normal text-text-muted">
          {hint}
        </span>
      ) : null}
    </label>
  );
}
