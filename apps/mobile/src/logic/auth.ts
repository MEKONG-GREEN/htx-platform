import { ApiClientError, type Membership } from '@htx/api-client';
import { refreshRejected, vi } from '@htx/shared';

/** Câu lỗi đăng nhập (FN-09 ngoại lệ, AC-02: sai mật khẩu hiện số lần thử còn lại). */
export function loginErrorText(err: unknown): string {
  if (err instanceof ApiClientError) {
    if (err.code === 'INVALID_CREDENTIALS') {
      const left = (err.details as { remainingAttempts?: unknown } | undefined)?.remainingAttempts;
      return typeof left === 'number' ? vi.main.wrong(left) : vi.error.INVALID_CREDENTIALS;
    }
    if (err.code === 'ACCOUNT_LOCKED') return `${vi.error.ACCOUNT_LOCKED}. ${vi.main.locked}`;
    return err.message;
  }
  if (err instanceof TypeError) return vi.form.offline;
  if (err instanceof Error) return err.message;
  return vi.error.INTERNAL_ERROR;
}

/** Màn tiếp theo sau đăng nhập: mật khẩu tạm phải đổi trước (FN-09 B3, AC-03), còn lại vào Chọn vai trò (B4). */
export function afterLogin(user: { mustChangePassword: boolean }): '/DoiMatKhau' | '/ChonVaiTro' {
  return user.mustChangePassword ? '/DoiMatKhau' : '/ChonVaiTro';
}

/** Kiểm mật khẩu mới (FN-10 BR-01, ngoại lệ "Hai mật khẩu chưa giống nhau"). */
export function checkNewPassword(
  password: string,
  confirm: string,
): { password?: string; confirm?: string } {
  const out: { password?: string; confirm?: string } = {};
  if (password.length < 8 || !/\p{L}/u.test(password) || !/\d/.test(password))
    out.password = vi.newPassword.weak;
  if (confirm !== password) out.confirm = vi.newPassword.mismatch;
  return out;
}

/** OTP 6 số (FN-10 BR-02). */
export function isOtp(s: string): boolean {
  return /^\d{6}$/.test(s);
}

/** Gửi lại OTP sau 60 giây (FN-10 luồng phụ): số giây còn phải chờ. */
export const OTP_RESEND_SECONDS = 60;
export function resendLeft(sentAt: number, now: number): number {
  return Math.max(0, Math.ceil((sentAt + OTP_RESEND_SECONDS * 1000 - now) / 1000));
}

export type RoleKey = Membership['role'];

export interface RoleCard {
  role: RoleKey;
  label: string;
  /** Vai trò được gán: chọn được, kèm HTX (FN-11 B1). */
  membership: Membership | null;
  last: boolean;
  sub: string | null;
}

/**
 * Thẻ vai trò màn ChonVaiTro: luôn hiện 2 vai trò phía HTX (FN-11 mô tả); vai trò chưa gán vẫn hiện nhưng chọn thì
 * cảnh báo (AC-01). Admin không có HTX nên không vai trò nào chọn được (BR-01).
 */
export function roleCards(memberships: readonly Membership[]): RoleCard[] {
  return (['manager', 'staff'] as const).map((role) => {
    const m = memberships.find((x) => x.role === role) ?? null;
    let sub: string | null = null;
    if (m)
      sub =
        m.householdCount != null
          ? vi.chooseRole.households(m.htxName, m.householdCount)
          : m.htxName;
    return { role, label: vi.role[role], membership: m, last: m?.lastSelectedAt != null, sub };
  });
}

/** Tài khoản chỉ được gán một vai trò thì vào thẳng vai trò đó, bỏ qua màn Chọn vai trò. */
export function onlyRole(cards: readonly RoleCard[]): RoleCard | null {
  const assigned = cards.filter((c) => c.membership);
  return assigned.length === 1 ? (assigned[0] ?? null) : null;
}

/**
 * HTX đang chọn phải thuộc tài khoản đang đăng nhập. Bản cũ có lỗi ghi nhầm HTX của tài khoản đăng nhập trước
 * (mọi API trả 403): gặp thì quay về HTX đầu tiên và cho chọn lại vai trò.
 */
export function validHtx<
  T extends { htxId: string | null; roleChosen: boolean; memberships: { htxId: string }[] },
>(session: T): T {
  if (session.memberships.some((m) => m.htxId === session.htxId)) return session;
  return { ...session, htxId: session.memberships[0]?.htxId ?? null, roleChosen: false };
}

/**
 * Làm mới phiên lỗi thì có xóa phiên (đăng xuất) không: chỉ khi API từ chối refresh token. Mất mạng, 5xx, 429, trang
 * HTML 502 của proxy là lỗi tạm: giữ phiên, thử lại sau.
 */
export function shouldClearSessionOnRefreshError(err: unknown): boolean {
  return err instanceof ApiClientError && refreshRejected(err.status);
}
