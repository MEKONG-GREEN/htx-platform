'use client';

import Link from 'next/link';
import { type FormEvent, startTransition, useActionState, useEffect, useState } from 'react';
import type { Account, AccountRole, HtxRef } from '@htx/api-client';
import {
  DEFAULT_PERMISSIONS,
  MODULES,
  type ModuleKey,
  POSITIONS,
  type PermissionLevel,
  type Position,
  vi,
} from '@htx/shared';
import {
  DangerZone,
  DrawerFooter,
  ErrorBanner,
  Field,
  FormGrid,
  Input,
  Select,
  Strip,
  dangerButton,
} from '@/components/admin/form';
import {
  type AccountState,
  createAccount,
  loadViewable,
  resendActivation,
  resetPassword,
  setAccountStatus,
  updateAccount,
} from './actions';

const t = vi.account;

/** HTX chọn được khi tạo tài khoản, kèm module đã bật để khóa ô quyền module chưa bật (FN-07 B3). */
export interface HtxOption {
  id: string;
  name: string;
  enabledModules: ModuleKey[];
}

/** Thông tin đăng nhập giao cho người dùng khi công tắc OTP Tắt: số điện thoại và mật khẩu tạm (hiện một lần). */
function LoginInfo({ phone, password }: { phone?: string; password: string }) {
  return (
    <div className="flex flex-col gap-2 rounded-md border border-primary-border bg-primary-soft px-3.5 py-3">
      <b className="text-[13px]">{t.loginInfo}</b>
      <dl className="m-0 grid grid-cols-[120px_1fr] items-center gap-x-3 gap-y-1.5 text-[13px]">
        {phone ? (
          <>
            <dt className="text-text-muted">{t.loginPhone}</dt>
            <dd className="m-0 font-bold select-all">{phone}</dd>
          </>
        ) : null}
        <dt className="text-text-muted">{t.tempPassword}</dt>
        <dd className="m-0">
          <code className="rounded bg-surface px-2 py-1 text-base font-bold tracking-wider select-all">
            {password}
          </code>
        </dd>
      </dl>
      <span className="text-xs text-text-muted">{t.loginNote}</span>
    </div>
  );
}

/** Kết quả một lần: thông tin đăng nhập (công tắc OTP Tắt) hoặc trạng thái gửi email. */
function Result({
  state,
  title,
  doneHref,
}: {
  state: AccountState;
  title: string;
  doneHref: string;
}) {
  const r = state.result;
  if (!r) return null;
  return (
    <div className="flex flex-1 flex-col gap-3 px-6 py-5" role="status">
      <b className="text-[15px] text-primary">✓ {title}</b>
      {r.password ? (
        <LoginInfo phone={r.phone} password={r.password} />
      ) : (
        <span className="text-[13px] text-text-secondary">
          {r.emailSent ? t.resultEmailSent : t.resultEmailFailed}
        </span>
      )}
      <Link href={doneHref} className="adm-btn self-start">
        {t.done}
      </Link>
    </div>
  );
}

/** Bảng quyền theo module: Không / Xem / Nhập; module HTX chưa bật hiện khóa "HTX chưa bật". */
function PermissionMatrix({
  enabled,
  initial,
  errors,
}: {
  enabled: readonly ModuleKey[];
  initial: Partial<Record<string, PermissionLevel>>;
  errors: Record<string, string>;
}) {
  const levels: PermissionLevel[] = ['none', 'view', 'edit'];
  return (
    <div className="flex flex-col divide-y divide-divider rounded-md border border-border">
      {MODULES.map((m) => {
        const on = enabled.includes(m);
        const err = errors[`permissions.${m}`];
        return (
          <div key={m} className="flex items-center gap-3 px-3 py-2">
            <span className={`flex-1 text-[13px] ${on ? 'font-semibold' : 'text-text-disabled'}`}>
              {vi.module[m]}
              {err ? <span className="ml-2 text-xs text-danger">{err}</span> : null}
            </span>
            {on ? (
              <div className="flex gap-1.5" role="radiogroup" aria-label={vi.module[m]}>
                {levels.map((l) => (
                  <label key={l} className="cursor-pointer">
                    <input
                      type="radio"
                      name={`perm.${m}`}
                      value={l}
                      defaultChecked={(initial[m] ?? 'none') === l}
                      className="peer sr-only"
                    />
                    <span className="adm-chip inline-flex items-center peer-checked:border-primary peer-checked:bg-primary peer-checked:text-surface">
                      {vi.permission[l]}
                    </span>
                  </label>
                ))}
              </div>
            ) : (
              <span className="text-xs text-text-muted">🔒 {t.moduleOff}</span>
            )}
          </div>
        );
      })}
    </div>
  );
}

/**
 * Thêm, sửa tài khoản (FN-07 B2–B5, FN-08 B2). fixedHtx: tab Người dùng của một HTX (chỉ vai trò trong HTX);
 * htxOptions: màn Tài khoản (có vai trò Admin và ô chọn HTX).
 */
/**
 * Form tài khoản dùng chung cho FN-07 (trong một HTX) và FN-08 (mọi tài khoản). Lỗi (WebNguoiDungLoi,
 * WebTaiKhoanLoi) là ErrorBanner và ô tô đỏ; tạo xong (WebNguoiDungXong, WebTaiKhoanXong) là Result.
 */
function AccountForm({
  value,
  fixedHtx,
  htxOptions = [],
  otpOn,
  path,
  back,
  cancelHref,
}: {
  value?: Account;
  fixedHtx?: HtxOption;
  htxOptions?: HtxOption[];
  otpOn: boolean;
  path: string;
  back: string;
  cancelHref: string;
}) {
  // Như useDrawerForm nhưng state có thêm result (mật khẩu hiện một lần, FN-08 BR-06).
  const [state, action, pending] = useActionState<AccountState, FormData>(
    value ? updateAccount : createAccount,
    {},
  );
  const onSubmit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const data = new FormData(e.currentTarget);
    startTransition(() => action(data));
  };
  const err = state.errors ?? {};
  const [role, setRole] = useState<AccountRole>(value?.role ?? 'staff');
  const [htxId, setHtxId] = useState(value?.htxId ?? fixedHtx?.id ?? '');
  const [position, setPosition] = useState<Position | ''>(value?.position ?? '');
  const htx = fixedHtx ?? htxOptions.find((h) => h.id === htxId);
  const enabled = htx?.enabledModules ?? [];
  // FN-07 B4: lựa chọn là HTX có liên kết đang chạy mà HTX này được xem; HTX đã chọn trước đó vẫn giữ để bỏ chọn được.
  const [viewable, setViewable] = useState<HtxRef[]>([]);
  useEffect(() => {
    let live = true;
    loadViewable(htx?.id ?? '')
      .then((items) => {
        if (live) setViewable(items);
      })
      .catch(() => {
        if (live) setViewable([]);
      });
    return () => {
      live = false;
    };
  }, [htx?.id]);
  const viewOptions = [
    ...viewable,
    ...(value?.viewHtx ?? []).filter((v) => !viewable.some((x) => x.id === v.id)),
  ];
  const initialPerms: Partial<Record<string, PermissionLevel>> =
    value && value.role === 'staff' && position === (value.position ?? '')
      ? value.permissions
      : position
        ? DEFAULT_PERMISSIONS[position]
        : {};
  const roles: AccountRole[] = value
    ? value.role === 'admin'
      ? ['admin']
      : ['manager', 'staff']
    : fixedHtx
      ? ['manager', 'staff']
      : ['admin', 'manager', 'staff'];

  if (state.result) {
    return <Result state={state} title={t.created(state.result.name)} doneHref={cancelHref} />;
  }
  return (
    <>
      <form id="account" onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
        {value ? <input type="hidden" name="id" value={value.id} /> : null}
        <input type="hidden" name="back" value={back} />
        <input type="hidden" name="path" value={path} />
        {fixedHtx ? <input type="hidden" name="htxId" value={fixedHtx.id} /> : null}
        <ErrorBanner errors={state.errors} message={state.message} />
        {value ? null : <Strip>{otpOn ? t.otpOnNote : t.otpOffNote}</Strip>}
        <FormGrid>
          <Field label={t.fullName} required wide error={err.fullName} htmlFor="fullName">
            <Input name="fullName" defaultValue={value?.fullName} bad={!!err.fullName} />
          </Field>
          <Field
            label={t.phone}
            required={!value}
            error={err.phone}
            hint={value ? t.phoneLocked : undefined}
            htmlFor="phone"
          >
            {value ? (
              <span className="adm-inp py-2.5 text-text-muted">{value.phone}</span>
            ) : (
              <Input
                name="phone"
                inputMode="numeric"
                placeholder={vi.auth.phonePlaceholder}
                bad={!!err.phone}
              />
            )}
          </Field>
          <Field
            label={t.email}
            required={otpOn && (!value || !!value.email)}
            error={err.email}
            hint={otpOn ? t.emailHintOn : t.emailHintOff}
            htmlFor="email"
          >
            <Input
              name="email"
              type="email"
              defaultValue={value?.email ?? undefined}
              bad={!!err.email}
            />
          </Field>
          <Field label={t.roleLabel} required error={err.role} htmlFor="role">
            <Select
              name="role"
              defaultValue={role}
              options={roles.map((r) => ({ value: r, label: t.role[r] }))}
              onChange={(v) => setRole(v as AccountRole)}
              bad={!!err.role}
            />
          </Field>
          {role !== 'admin' && !fixedHtx ? (
            <Field label={t.htx} required={!value} error={err.htxId} htmlFor="htxId">
              {value ? (
                <span className="adm-inp py-2.5 text-text-muted">{value.htxName}</span>
              ) : (
                <Select
                  name="htxId"
                  defaultValue={htxId}
                  placeholder={vi.admin.choose}
                  options={htxOptions.map((h) => ({ value: h.id, label: h.name }))}
                  onChange={setHtxId}
                  bad={!!err.htxId}
                />
              )}
            </Field>
          ) : null}
          {role === 'staff' ? (
            <Field label={t.position} hint={t.positionHint} error={err.position} htmlFor="position">
              <Select
                name="position"
                defaultValue={position}
                placeholder={vi.admin.choose}
                options={POSITIONS.map((p) => ({ value: p, label: vi.position[p] }))}
                onChange={(v) => setPosition(v as Position | '')}
                bad={!!err.position}
              />
            </Field>
          ) : null}
          {role !== 'admin' && htx ? (
            <Field label={t.viewHtx} wide error={err.viewHtxIds} hint={t.viewHtxHint}>
              <input type="hidden" name="viewHtx.shown" value="1" />
              <div className="flex flex-wrap gap-2" role="group">
                <span className="adm-chip inline-flex items-center border-primary bg-primary text-surface opacity-70">
                  {t.viewOwn(htx.name)}
                </span>
                {viewOptions.map((o) => (
                  <label key={o.id} className="cursor-pointer">
                    <input
                      type="checkbox"
                      name="viewHtxIds"
                      value={o.id}
                      defaultChecked={(value?.viewHtx ?? []).some((v) => v.id === o.id)}
                      className="peer sr-only"
                    />
                    <span className="adm-chip inline-flex items-center peer-checked:border-primary peer-checked:bg-primary peer-checked:text-surface peer-focus-visible:ring-2 peer-focus-visible:ring-primary-border">
                      {o.name}
                    </span>
                  </label>
                ))}
              </div>
            </Field>
          ) : null}
          <Field label={t.permissions} required={role === 'staff'} wide error={err.permissions}>
            {role === 'admin' ? (
              <span className="text-[13px] text-text-muted">{t.adminPerms}</span>
            ) : role === 'manager' ? (
              <span className="text-[13px] text-text-muted">{t.managerPerms}</span>
            ) : htx ? (
              <PermissionMatrix
                key={`${htx.id}-${position}`}
                enabled={enabled}
                initial={initialPerms}
                errors={err}
              />
            ) : (
              <span className="text-[13px] text-text-muted">
                {vi.admin.choose} {t.htx}
              </span>
            )}
          </Field>
        </FormGrid>
      </form>
      {value ? <AccountActions value={value} otpOn={otpOn} path={path} back={back} /> : null}
      <DrawerFooter
        cancelHref={cancelHref}
        saveLabel={value ? vi.admin.saveChanges : fixedHtx ? t.createUser : t.create}
        pending={pending}
        form="account"
      />
    </>
  );
}

/** Khóa/mở khóa, đặt lại mật khẩu, gửi lại email (FN-07, FN-08 luồng phụ). */
function AccountActions({
  value,
  otpOn,
  path,
  back,
}: {
  value: Account;
  otpOn: boolean;
  path: string;
  back: string;
}) {
  const [reset, resetAction, resetting] = useActionState<AccountState, FormData>(resetPassword, {});
  const [resend, resendAction, resending] = useActionState<AccountState, FormData>(
    resendActivation,
    {},
  );
  const run = (action: (f: FormData) => void) => () => {
    const f = new FormData();
    f.set('id', value.id);
    startTransition(() => action(f));
  };
  const done = reset.result ?? resend.result;
  const message = reset.message ?? resend.message;
  return (
    <div className="flex flex-none flex-col gap-2.5 border-t border-divider px-6 py-3.5">
      {done ? (
        <div role="status" className="flex flex-col gap-2 text-[13px]">
          <b className="text-primary">✓ {t.resetDone}</b>
          {done.password ? (
            <LoginInfo phone={value.phone} password={done.password} />
          ) : (
            <span className="text-text-secondary">
              {done.emailSent ? t.resultEmailSent : t.resultEmailFailed}
            </span>
          )}
        </div>
      ) : null}
      {message && !done ? (
        <div role="alert" className="text-[13px] text-danger">
          {message}
        </div>
      ) : null}
      <DangerZone note={t.resetNote}>
        <button
          type="button"
          onClick={run(resetAction)}
          className={dangerButton}
          disabled={resetting}
        >
          {t.reset}
        </button>
      </DangerZone>
      {otpOn && value.activationEmailFailed ? (
        <DangerZone note={t.resendNote}>
          <button
            type="button"
            onClick={run(resendAction)}
            className={dangerButton}
            disabled={resending}
          >
            {t.resend}
          </button>
        </DangerZone>
      ) : null}
      <form action={setAccountStatus}>
        <input type="hidden" name="id" value={value.id} />
        <input type="hidden" name="path" value={path} />
        <input type="hidden" name="back" value={back} />
        <input
          type="hidden"
          name="status"
          value={value.status === 'active' ? 'inactive' : 'active'}
        />
        <DangerZone note={value.status === 'active' ? t.lockNote : t.unlockNote}>
          <button type="submit" className={dangerButton}>
            {value.status === 'active' ? t.lock : t.unlock}
          </button>
        </DangerZone>
      </form>
    </div>
  );
}

type AccountFormProps = Parameters<typeof AccountForm>[0];

/** Artboard WebThemTaiKhoan (FN-08 B2, B3): ngăn kéo bên phải, chọn vai trò và HTX. */
export function WebThemTaiKhoan(props: Omit<AccountFormProps, 'value' | 'fixedHtx'>) {
  return <AccountForm {...props} />;
}

/** Artboard WebSuaTaiKhoan (FN-08 luồng phụ: sửa vai trò, khóa, đặt lại mật khẩu). */
export function WebSuaTaiKhoan(props: Omit<AccountFormProps, 'fixedHtx'> & { value: Account }) {
  return <AccountForm {...props} />;
}

/** Artboard WebThemNguoiDung (FN-07 B2..B5): thêm người dùng trong một HTX. */
export function WebThemNguoiDung(props: Omit<AccountFormProps, 'value'> & { fixedHtx: HtxOption }) {
  return <AccountForm {...props} />;
}

/** Artboard WebSuaNguoiDung (FN-07 luồng phụ: sửa quyền, khóa / mở khóa). */
export function WebSuaNguoiDung(props: AccountFormProps & { value: Account; fixedHtx: HtxOption }) {
  return <AccountForm {...props} />;
}
