import { afterEach, describe, expect, it, vi } from 'vitest';

const load = async (dev: boolean, url: string | undefined) => {
  vi.resetModules();
  vi.stubGlobal('__DEV__', dev);
  if (url === undefined) delete process.env.EXPO_PUBLIC_API_URL;
  else vi.stubEnv('EXPO_PUBLIC_API_URL', url);
  return import('./config');
};

describe('API_URL', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.unstubAllEnvs();
  });

  it('bản dev không cấu hình thì dùng backend trên máy', async () => {
    expect((await load(true, undefined)).API_URL).toBe('http://localhost:4000');
  });

  it('bản release dùng địa chỉ https đã cấu hình', async () => {
    const { API_URL } = await load(false, 'https://demo-htx.mekonggreen.vn');
    expect(API_URL).toBe('https://demo-htx.mekonggreen.vn');
  });

  it('bản release thiếu địa chỉ hoặc dùng http thì dừng, không rơi về localhost', async () => {
    await expect(load(false, undefined)).rejects.toThrow('EXPO_PUBLIC_API_URL');
    await expect(load(false, 'http://192.168.1.5:4000')).rejects.toThrow('EXPO_PUBLIC_API_URL');
  });
});
