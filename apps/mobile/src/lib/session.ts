import * as SecureStore from 'expo-secure-store';
import type { LoginResponse } from '@htx/shared';

const KEY = 'htx.session';

export interface Session {
  accessToken: string;
  refreshToken: string;
  user: LoginResponse['user'];
  memberships: LoginResponse['memberships'];
  /** HTX đang làm việc, gửi theo header X-Htx-Id. */
  htxId: string | null;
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
  current = {
    accessToken: login.accessToken,
    refreshToken: login.refreshToken,
    user: login.user,
    memberships: login.memberships,
    htxId: login.memberships[0]?.htxId ?? null,
  };
  await SecureStore.setItemAsync(KEY, JSON.stringify(current));
  return current;
}

export async function clearSession(): Promise<void> {
  current = null;
  await SecureStore.deleteItemAsync(KEY);
}

export const getAccessToken = () => current?.accessToken;
export const getHtxId = () => current?.htxId;
