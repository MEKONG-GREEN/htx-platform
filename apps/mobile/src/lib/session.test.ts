import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { LoginResponse } from '@htx/shared';

const store = vi.hoisted(() => new Map<string, string>());
vi.mock('expo-crypto', () => ({ randomUUID: () => 'm1' }));
vi.mock('react-native', () => ({ Platform: { OS: 'android' } }));
vi.mock('expo-secure-store', () => ({
  getItemAsync: (k: string) => Promise.resolve(store.get(k) ?? null),
  setItemAsync: (k: string, v: string) => Promise.resolve(void store.set(k, v)),
  deleteItemAsync: (k: string) => Promise.resolve(void store.delete(k)),
}));

const login = (user: string): LoginResponse =>
  ({
    accessToken: `at-${user}`,
    refreshToken: `rt-${user}`,
    user: { id: user },
    memberships: [{ htxId: 'h1' }],
  }) as unknown as LoginResponse;

/** Người A đang làm mới phiên thì đăng xuất, người B đăng nhập, rồi máy chủ mới trả lời. */
async function switchWhileRefreshing(answer: Response) {
  let respond = (_: Response) => undefined as void;
  const fetch = vi.fn(() => new Promise<Response>((r) => (respond = r)));
  vi.stubGlobal('fetch', fetch);
  const client = await import('@htx/api-client');
  client.configureApiClient({ baseUrl: 'http://api.test' });
  const session = await import('./session');
  await session.saveSession(login('A'));
  const refreshing = session.refreshSession();
  await vi.waitFor(() => expect(fetch).toHaveBeenCalled());
  await session.clearSession();
  await session.saveSession(login('B'));
  respond(answer);
  return { refreshed: await refreshing, user: session.getUserId() };
}

describe('đăng xuất', () => {
  beforeEach(() => {
    store.clear();
    vi.resetModules();
  });

  it('máy chủ không trả lời thì vẫn đăng xuất ngay, có gửi yêu cầu thu hồi đúng phiên', async () => {
    const fetch = vi.fn(
      (_url: string, _init?: RequestInit) => new Promise<Response>(() => undefined),
    );
    vi.stubGlobal('fetch', fetch);
    const client = await import('@htx/api-client');
    client.configureApiClient({ baseUrl: 'http://api.test' });
    const session = await import('./session');
    await session.saveSession(login('A'));

    await session.signOut();

    expect(await session.loadSession()).toBeNull();
    expect(store.has('htx.session')).toBe(false);
    await vi.waitFor(() => expect(fetch).toHaveBeenCalledTimes(1));
    const init = fetch.mock.calls[0]?.[1];
    expect(init?.body).toContain('rt-A');
    expect(new Headers(init?.headers).get('Authorization')).toBe('Bearer at-A');
  });
});

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });

describe('đổi tài khoản trong lúc làm mới phiên', () => {
  beforeEach(() => {
    store.clear();
    vi.resetModules();
  });

  it('phiên mới của người trước không ghi đè phiên người sau', async () => {
    const r = await switchWhileRefreshing(json(200, login('A')));
    expect(r).toEqual({ refreshed: false, user: 'B' });
  });

  it('người trước bị từ chối thì không đăng xuất người sau', async () => {
    const r = await switchWhileRefreshing(json(401, { code: 'UNAUTHORIZED', message: 'x' }));
    expect(r).toEqual({ refreshed: false, user: 'B' });
  });
});
