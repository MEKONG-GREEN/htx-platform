'use client';

import { useActionState } from 'react';
import { vi } from '@htx/shared';
import { loginAction, type LoginState } from './actions';

/** `notice`: lời nhắc khi bị đưa về trang đăng nhập (ví dụ hết thời gian đặt mật khẩu mới), ẩn khi đã có lỗi đăng nhập. */
export function LoginForm({ notice }: { notice?: string | undefined }) {
  const [state, action, pending] = useActionState<LoginState, FormData>(loginAction, {});

  return (
    <form action={action} className="flex flex-col gap-4">
      {notice && !state.error ? (
        <p
          role="status"
          className="rounded-md bg-warning-soft px-3 py-2 text-sm font-normal text-warning"
        >
          {notice}
        </p>
      ) : null}
      <label className="flex flex-col gap-1 text-sm font-bold">
        {vi.auth.phone}
        <input
          name="phone"
          inputMode="tel"
          autoComplete="username"
          defaultValue={state.phone}
          placeholder={vi.auth.phonePlaceholder}
          className="h-12 rounded-md border-[1.5px] border-border bg-surface px-3 text-base font-normal outline-none focus:border-primary"
          required
        />
      </label>
      <label className="flex flex-col gap-1 text-sm font-bold">
        {vi.auth.password}
        <input
          name="password"
          type="password"
          autoComplete="current-password"
          className="h-12 rounded-md border-[1.5px] border-border bg-surface px-3 text-base font-normal outline-none focus:border-primary"
          required
        />
      </label>
      {state.error ? (
        <p
          role="alert"
          className="rounded-md border border-danger-border bg-danger-soft px-3 py-2 text-sm text-danger"
        >
          {state.error}
        </p>
      ) : null}
      <button
        type="submit"
        disabled={pending}
        className="mt-2 h-12 cursor-pointer rounded-md bg-primary font-bold text-white hover:bg-primary-pressed disabled:opacity-60"
      >
        {pending ? vi.common.loading : vi.auth.submit}
      </button>
    </form>
  );
}
