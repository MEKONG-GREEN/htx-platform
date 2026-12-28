import { describe, expect, it } from 'vitest';
import { ApiClientError } from '@htx/api-client';
import { vi as text } from '@htx/shared';
// Lớp lỗi thật của Expo: nâng cấp Expo mà đổi cách báo mất mạng thì test này hỏng.
import { FetchError } from 'expo/src/winter/fetch/FetchErrors';
import { loginErrorText } from './auth';
import { writeErrorText } from './conflict';
import { isNetworkError } from './network';
import { afterFailure, classifyFailure, OUTBOX_MAX_UNKNOWN_TRIES, queuedReason } from './outbox';

const expoOffline = FetchError.createFromError(
  new Error('java.net.ConnectException: Failed to connect to /10.0.2.2:4002'),
);

describe('nhận lỗi mất mạng', () => {
  it('fetch của Expo và fetch chuẩn (TypeError) đều là mất mạng', () => {
    expect(isNetworkError(expoOffline)).toBe(true);
    expect(isNetworkError(new TypeError('Network request failed'))).toBe(true);
  });

  it('máy chủ trả lỗi hay lỗi khác của app thì không', () => {
    expect(isNetworkError(new ApiClientError(502, 'INTERNAL_ERROR', 'fetch failed: x'))).toBe(
      false,
    );
    expect(isNetworkError(new SyntaxError('Unexpected token <'))).toBe(false);
    expect(isNetworkError('fetch failed: x')).toBe(false);
  });
});

describe('mất mạng trên máy thật (lỗi của Expo)', () => {
  it('báo đang mất mạng, không báo máy chủ lỗi', () => {
    expect(queuedReason(classifyFailure(expoOffline))).toBe('offline');
    expect(writeErrorText(expoOffline)).toBe(text.form.offline);
    expect(loginErrorText(expoOffline)).toBe(text.form.offline);
  });

  it('thử bao nhiêu lần cũng giữ trong hàng chờ', () => {
    const item = { attempts: OUTBOX_MAX_UNKNOWN_TRIES * 5, stuckSince: null };
    expect(afterFailure(classifyFailure(expoOffline), item, new Date())).toBe('pending');
  });
});
