import { afterEach, describe, expect, it, vi } from 'vitest';
import { ApiClientError, configureApiClient, htxFetch } from '@htx/api-client';

// Hàm fetch dùng chung (packages/api-client/src/fetcher.ts): proxy trả trang HTML khi máy chủ sập.
function stubFetch(body: string, init: ResponseInit) {
  vi.stubGlobal(
    'fetch',
    vi.fn(() => Promise.resolve(new Response(body, init))),
  );
}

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
