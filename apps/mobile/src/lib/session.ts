import * as SecureStore from 'expo-secure-store';
import { authLogout, authRefresh } from '@htx/api-client';
import type { LoginResponse } from '@htx/shared';

const KEY = 'htx.session';

export interface Session {
  accessToken: string;
  refreshToken: string;
  user: LoginResponse['user'];
  memberships: LoginResponse['memberships'];
  /** HTX đang làm việc, gửi theo header X-Htx-Id. */
  htxId: string | null;
  /** Đã chọn vai trò ở màn ChonVaiTro (FN-11); mở lại app thì vào thẳng trang chủ. */
  roleChosen: boolean;
}

let current: Session | null = null;

/** Token lưu trong SecureStore (Keychain/Keystore), không lưu trong SQLite hay AsyncStorage. */
export async function loadSession(): Promise<Session | null> {
  if (current) return current;
  const raw = await SecureStore.getItemAsync(KEY);
  current = raw ? (JSON.parse(raw) as Session) : null;
  return current;
}

export async function saveSession(login: LoginResponse): Promise<Session> {
  // Giữ HTX đang chọn nếu người dùng vẫn thuộc HTX đó (khi làm mới token).
  const keep = login.memberships.some((m) => m.htxId === current?.htxId) ? current?.htxId : null;
  current = {
    accessToken: login.accessToken,
    refreshToken: login.refreshToken,
    user: login.user,
    memberships: login.memberships,
    htxId: keep ?? login.memberships[0]?.htxId ?? null,
    roleChosen: keep != null && current?.roleChosen === true,
  };
  await SecureStore.setItemAsync(KEY, JSON.stringify(current));
  return current;
}

let refreshing: Promise<boolean> | null = null;

/**
 * Đổi refresh token lấy cặp token mới khi access token hết hạn (api-client gọi khi gặp 401).
 * Nhiều request cùng hết hạn chỉ làm mới một lần: API coi việc dùng lại refresh token cũ là bị lộ
 * và thu hồi mọi phiên của máy. Refresh bị từ chối thì xóa phiên, người dùng đăng nhập lại.
 */
export function refreshSession(): Promise<boolean> {
  refreshing ??= (async () => {
    const session = await loadSession();
    if (!session) return false;
    try {
      const { data } = await authRefresh({ refreshToken: session.refreshToken });
      await saveSession(data);
      return true;
    } catch (err) {
      if (err instanceof TypeError) return false; // mất mạng: giữ phiên, thử lại sau
      await clearSession();
      return false;
    }
  })().finally(() => {
    refreshing = null;
  });
  return refreshing;
}

export async function clearSession(): Promise<void> {
  current = null;
  await SecureStore.deleteItemAsync(KEY);
}

/** Đăng xuất: thu hồi refresh token trên API (lỗi mạng vẫn đăng xuất trên máy), rồi xóa phiên. */
export async function signOut(): Promise<void> {
  const session = await loadSession();
  if (session) {
    await authLogout(
      { refreshToken: session.refreshToken },
      { headers: { Authorization: `Bearer ${session.accessToken}` } },
    ).catch(() => undefined);
  }
  await clearSession();
}

/** Ghi vai trò đã chọn (HTX làm việc) trên máy. */
export async function setRoleChosen(htxId: string): Promise<Session | null> {
  const session = await loadSession();
  if (!session) return null;
  current = { ...session, htxId, roleChosen: true };
  await SecureStore.setItemAsync(KEY, JSON.stringify(current));
  return current;
}

export const getAccessToken = () => current?.accessToken;
export const getHtxId = () => current?.htxId;
