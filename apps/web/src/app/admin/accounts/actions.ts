'use server';

import {
  type AccountRole,
  type HtxRef,
  type PermissionGrants,
  adminAccountsCreate,
  adminAccountsResendActivation,
  adminAccountsResetPassword,
  adminAccountsSetStatus,
  adminAccountsUpdate,
  adminLinkViewable,
} from '@htx/api-client';
import { MODULES, type Position } from '@htx/shared';
import { redirect } from 'next/navigation';
import { type FormState, adminAuth, field, formError, load, safeAdminPath } from '@/lib/admin';

/** Kết quả tạo tài khoản hoặc đặt lại mật khẩu: mật khẩu chỉ hiện một lần trong drawer (FN-08 BR-06). */
export interface AccountState extends FormState {
  result?: { name: string; phone?: string; password?: string | null; emailSent: boolean };
}

function permissions(form: FormData): PermissionGrants {
  const out: PermissionGrants = {};
  for (const m of MODULES) {
    const v = field(form, `perm.${m}`);
    if (v === 'view' || v === 'edit' || v === 'none') out[m] = v;
  }
  return out;
}

/** HTX có liên kết đang chạy mà HTX của người dùng được xem: lựa chọn của ô "Được xem dữ liệu của HTX" (FN-07 B4). */
export async function loadViewable(htxId: string): Promise<HtxRef[]> {
  if (!htxId) return [];
  return (await load((o) => adminLinkViewable(htxId, o))).items;
}

/** Ô "Được xem dữ liệu của HTX" chỉ gửi khi form có hiện ô này; không gửi là giữ nguyên. */
function viewHtxIds(form: FormData): string[] | null {
  if (field(form, 'viewHtx.shown') !== '1') return null;
  return form.getAll('viewHtxIds').map(String);
}

function profile(form: FormData) {
  const role = (field(form, 'role') ?? '') as AccountRole;
  return {
    viewHtxIds: role === 'admin' ? null : viewHtxIds(form),
    fullName: field(form, 'fullName') ?? '',
    email: field(form, 'email') ?? null,
    role,
    position: role === 'staff' ? ((field(form, 'position') ?? null) as Position | null) : null,
    permissions: role === 'staff' ? permissions(form) : null,
  };
}

/** Tạo tài khoản (FN-07 B2–B5, FN-08 B2–B3). Không chuyển trang: drawer hiện kết quả và mật khẩu một lần. */
export async function createAccount(_prev: AccountState, form: FormData): Promise<AccountState> {
  const opts = await adminAuth();
  try {
    const { data } = await adminAccountsCreate(
      {
        ...profile(form),
        phone: field(form, 'phone') ?? '',
        htxId: field(form, 'htxId') ?? null,
        // Công tắc OTP Tắt: hệ thống tự tạo mật khẩu tạm, hiện cho Admin một lần.
        password: null,
      },
      opts,
    );
    return {
      result: {
        name: data.account.fullName,
        phone: data.account.phone,
        password: data.password,
        emailSent: data.emailSent,
      },
    };
  } catch (err) {
    return formError(err);
  }
}

/** Sửa tài khoản: họ tên, email, vai trò, chức vụ, quyền module (FN-07, FN-08 luồng phụ). */
export async function updateAccount(_prev: AccountState, form: FormData): Promise<AccountState> {
  const id = field(form, 'id') ?? '';
  const opts = await adminAuth();
  let name: string;
  try {
    name = (await adminAccountsUpdate(id, profile(form), opts)).data.fullName;
  } catch (err) {
    return formError(err);
  }
  redirectBack(form, 'saved', name);
}

/** Khóa, mở khóa (FN-07 BR-04). */
export async function setAccountStatus(form: FormData): Promise<void> {
  const id = field(form, 'id') ?? '';
  const status = field(form, 'status') === 'active' ? 'active' : 'inactive';
  const opts = await adminAuth();
  let name: string;
  try {
    name = (await adminAccountsSetStatus(id, { status }, opts)).data.fullName;
  } catch (err) {
    redirectBack(form, 'error', formError(err).message ?? '');
  }
  redirectBack(form, status === 'active' ? 'unlocked' : 'locked', name);
}

/** Đặt lại mật khẩu một tài khoản; công tắc OTP Tắt thì hệ thống tạo mật khẩu tạm, hiện một lần trong drawer. */
export async function resetPassword(_prev: AccountState, form: FormData): Promise<AccountState> {
  const id = field(form, 'id') ?? '';
  const opts = await adminAuth();
  try {
    const { data } = await adminAccountsResetPassword({ accountIds: [id], password: null }, opts);
    const r = data.items[0];
    return {
      result: { name: r?.fullName ?? '', password: r?.password, emailSent: !!r?.emailSent },
    };
  } catch (err) {
    return formError(err);
  }
}

/** Gửi lại email mật khẩu tạm khi lần trước lỗi (FN-07 ngoại lệ). */
export async function resendActivation(_prev: AccountState, form: FormData): Promise<AccountState> {
  const id = field(form, 'id') ?? '';
  const opts = await adminAuth();
  try {
    const { data } = await adminAccountsResendActivation(id, opts);
    return { result: { name: data.fullName, emailSent: data.emailSent } };
  } catch (err) {
    return formError(err);
  }
}

/** Về trang danh sách (giữ bộ lọc trong `back`), bỏ tham số mở drawer, thêm thông báo. */
function redirectBack(form: FormData, done: string, name: string): never {
  const path = safeAdminPath(field(form, 'path'), '/admin/accounts');
  const q = new URLSearchParams(field(form, 'back') ?? '');
  for (const k of ['new', 'edit']) q.delete(k);
  q.set('done', done);
  q.set('n', name);
  redirect(`${path}?${q}`);
}
