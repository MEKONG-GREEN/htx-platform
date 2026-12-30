import { afterEach, describe, expect, it, vi } from 'vitest';
import { ApiClientError, configureApiClient, htxFetch } from '@htx/api-client';

// Hàm fetch dùng chung (packages/api-client/src/fetcher.ts): proxy trả trang HTML khi máy chủ sập.
function stubFetch(body: string, init: ResponseInit) {
  vi.stubGlobal(
    'fetch',
    vi.fn(() => Promise.resolve(new Response(body, init))),
  );
}

describe('htxFetch: mất mạng giữa lúc nhận phản hồi', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it.each(['application/json', 'application/vnd.ms-excel'])(
    'thân %s đứt giữa chừng: TypeError như lỗi mạng khác, giữ lỗi gốc',
    async (type) => {
      configureApiClient({ baseUrl: 'http://api.test' });
      // Trên Android, thân đứt giữa chừng là Error thường của hệ thống.
      const cause = new Error('java.net.SocketException: Software caused connection abort');
      const body = new ReadableStream({ start: (c) => c.error(cause) });
      vi.stubGlobal('fetch', () =>
        Promise.resolve(new Response(body, { status: 200, headers: { 'Content-Type': type } })),
      );
      const err: unknown = await htxFetch('/v1/x').catch((e: unknown) => e);
      expect(err).toBeInstanceOf(TypeError);
      expect((err as TypeError).cause).toBe(cause);
    },
  );
});

describe('htxFetch: thân response không phải JSON', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('502 trang HTML từ proxy ném ApiClientError có mã HTTP, không ném SyntaxError', async () => {
    configureApiClient({ baseUrl: 'http://api.test' });
    stubFetch('<html><body>Bad Gateway</body></html>', {
      status: 502,
      statusText: 'Bad Gateway',
    });
    const err: unknown = await htxFetch('/v1/x', { method: 'POST' }).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiClientError);
    expect((err as ApiClientError).status).toBe(502);
    expect((err as ApiClientError).code).toBe('INTERNAL_ERROR');
    expect((err as ApiClientError).message).toBe('Bad Gateway');
  });

  it('lỗi có thân JSON vẫn giữ mã lỗi của máy chủ', async () => {
    configureApiClient({ baseUrl: 'http://api.test' });
    stubFetch(JSON.stringify({ code: 'VALIDATION_ERROR', message: 'sai' }), {
      status: 422,
      headers: { 'Content-Type': 'application/json' },
    });
    const err: unknown = await htxFetch('/v1/x').catch((e: unknown) => e);
    expect((err as ApiClientError).code).toBe('VALIDATION_ERROR');
    expect((err as ApiClientError).status).toBe(422);
  });

  it('200 với thân JSON hỏng ném ApiClientError rõ ràng, không phải SyntaxError', async () => {
    configureApiClient({ baseUrl: 'http://api.test' });
    stubFetch('{"data": ', { status: 200, headers: { 'Content-Type': 'application/json' } });
    const err: unknown = await htxFetch('/v1/x').catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiClientError);
    expect((err as ApiClientError).status).toBe(200);
  });
});

describe('htxFetch: làm mới phiên khi gặp 401', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    configureApiClient({ baseUrl: '' });
  });

  async function post(switched: boolean) {
    let session = 1;
    let token = 'A';
    const tokens: (string | null)[] = [];
    vi.stubGlobal('fetch', (_: string, init: RequestInit) => {
      tokens.push(new Headers(init.headers).get('Authorization'));
      return Promise.resolve(new Response('{}', { status: tokens.length === 1 ? 401 : 200 }));
    });
    configureApiClient({
      baseUrl: 'http://api.test',
      getAccessToken: () => token,
      sessionId: () => session,
      refreshSession: () => {
        token = switched ? 'B' : 'A2';
        if (switched) session++;
        return Promise.resolve(true);
      },
    });
    const result: unknown = await htxFetch('/v1/x', { method: 'POST' }).catch((e: unknown) => e);
    return { tokens, result };
  }

  it('cùng người dùng: gửi lại bằng token mới', async () => {
    expect((await post(false)).tokens).toEqual(['Bearer A', 'Bearer A2']);
  });

  it('đã đổi tài khoản: không gửi lại request của người trước bằng token của người sau', async () => {
    const { tokens, result } = await post(true);
    expect(tokens).toEqual(['Bearer A']);
    expect(result).toMatchObject({ status: 401 });
  });
});
