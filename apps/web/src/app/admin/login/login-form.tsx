'use client';

import { useActionState } from 'react';
import { vi } from '@htx/shared';
import { loginAction, type LoginState } from './actions';

export function LoginForm() {
  const [state, action, pending] = useActionState<LoginState, FormData>(loginAction, {});

  return (
    <form action={action} className="flex flex-col gap-4">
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
