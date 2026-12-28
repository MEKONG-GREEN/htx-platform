import * as Crypto from 'expo-crypto';
import * as SecureStore from 'expo-secure-store';
import { Platform } from 'react-native';
import { authLogout, authRefresh } from '@htx/api-client';
import type { LoginResponse } from '@htx/shared';
import { shouldClearSessionOnRefreshError, validHtx } from '@/logic/auth';
import { withTimeout } from '@/logic/timeout';

const KEY = 'htx.session';
const DEVICE_KEY = 'htx.device';

let device: string | null = null;

/**
 * Mã máy gửi khi đăng nhập: tạo một lần cho mỗi bản cài, lưu trong SecureStore. API phát hiện refresh token bị lộ thì
 * thu hồi mọi phiên của mã máy đó; dùng chung một mã cho mọi điện thoại cùng hệ điều hành thì đăng xuất cả máy khác.
 */
export async function deviceId(): Promise<string> {
  if (device) return device;
  device = await SecureStore.getItemAsync(DEVICE_KEY);
  if (!device) {
    device = `${Platform.OS}-${Crypto.randomUUID()}`;
    await SecureStore.setItemAsync(DEVICE_KEY, device);
  }
  return device;
}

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
  current = raw ? validHtx(JSON.parse(raw) as Session) : null;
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

let onExpired: (() => void) | null = null;

/** Việc cần làm khi phiên hết hạn hẳn (refresh bị từ chối): xóa dữ liệu đang xem, về màn đăng nhập. */
export function setSessionExpiredHandler(handler: (() => void) | null): void {
  onExpired = handler;
}

/**
 * Đổi refresh token lấy cặp token mới khi access token hết hạn (api-client gọi khi gặp 401).
 * Nhiều request cùng hết hạn chỉ làm mới một lần: API coi việc dùng lại refresh token cũ là bị lộ
 * và thu hồi mọi phiên của máy. Refresh bị từ chối thì xóa phiên, người dùng đăng nhập lại.
 */
export function refreshSession(): Promise<boolean> {
  refreshing ??= (async () => {
    const session = await loadSession();
    if (!session) return false;
    const startedAt = generation;
    try {
      const { data } = await authRefresh({ refreshToken: session.refreshToken });
      // Đã đăng xuất trong lúc chờ: không ghi phiên cũ đè lên phiên của người vừa đăng nhập.
      if (startedAt !== generation) return false;
      await saveSession(data);
      return true;
    } catch (err) {
      // Mất mạng, 5xx, 429, trang lỗi của proxy: giữ phiên, thử lại sau. Chỉ đăng xuất khi API từ chối refresh token.
      if (startedAt !== generation || !shouldClearSessionOnRefreshError(err)) return false;
      await clearSession();
      onExpired?.();
      return false;
    }
  })().finally(() => {
    refreshing = null;
  });
  return refreshing;
}

/**
 * Đếm số lần xóa phiên (đăng xuất, phiên hết hạn). Vòng gửi hàng đợi (src/lib/outbox.ts) so số này trước mỗi mục để
 * dừng khi phiên đổi giữa chừng, không gửi mục của người cũ bằng token của người mới.
 */
let generation = 0;
export const sessionGeneration = () => generation;

export async function clearSession(): Promise<void> {
  generation++;
  current = null;
  await SecureStore.deleteItemAsync(KEY);
}

/** Chờ máy chủ thu hồi phiên tối đa chừng này rồi thôi. */
const REVOKE_TIMEOUT_MS = 10_000;

const revoke = (session: Session): Promise<unknown> =>
  withTimeout(
    (signal) =>
      authLogout(
        { refreshToken: session.refreshToken },
        { headers: { Authorization: `Bearer ${session.accessToken}` }, signal },
      ),
    REVOKE_TIMEOUT_MS,
  );

/**
 * Đăng xuất: xóa phiên trên máy ngay, rồi báo máy chủ thu hồi refresh token ở phía sau. Không chờ máy chủ: máy chủ
 * không trả lời thì người dùng vẫn ra được, không bị văng ra bất ngờ lúc đang làm việc khác.
 */
export async function signOut(): Promise<void> {
  const session = await loadSession();
  await clearSession();
  if (session) void revoke(session).catch(() => undefined);
}

/** Ghi vai trò đã chọn (HTX làm việc) trên máy. */
export async function setRoleChosen(htxId: string): Promise<Session | null> {
  const session = await loadSession();
  if (!session) return null;
  if (!session.memberships.some((m) => m.htxId === htxId)) return session;
  current = { ...session, htxId, roleChosen: true };
  await SecureStore.setItemAsync(KEY, JSON.stringify(current));
  return current;
}

export const getAccessToken = () => current?.accessToken;
export const getHtxId = () => current?.htxId;
export const getUserId = () => current?.user.id;
export const getUserName = () => current?.user.fullName;
