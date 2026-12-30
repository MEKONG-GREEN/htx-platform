import { describe, expect, it } from 'vitest';
import { RequestTimeoutError } from './timeout';
import { ApiClientError } from '@htx/api-client';
import { vi as text } from '@htx/shared';
import {
  OUTBOX_MAX_SERVER_TRIES,
  OUTBOX_MAX_UNKNOWN_TRIES,
  OUTBOX_STUCK_AFTER_MS,
  afterFailure,
  countsAsAttempt,
  canSendNext,
  classifyFailure,
  isPermanentError,
  isPermanentStatus,
  ownedBy,
  queuedReason,
  queuedText,
  stuckSinceAfter,
} from './outbox';

const now = new Date('2026-12-10T08:00:00.000Z');
const ago = (ms: number) => new Date(now.getTime() - ms).toISOString();
const offline = { kind: 'offline' } as const;
const http = (status: number) => ({ kind: 'http', status }) as const;
const unknown = { kind: 'unknown' } as const;
const tries = (attempts: number) => ({ attempts, stuckSince: null });

describe('hàng đợi ghi: phân loại lỗi khi gửi', () => {
  it('TypeError của fetch là mất mạng; ApiClientError là lỗi HTTP; lỗi khác là không rõ', () => {
    expect(classifyFailure(new TypeError('Network request failed'))).toEqual(offline);
    expect(classifyFailure(new RequestTimeoutError())).toEqual({ kind: 'timeout' });
    // Lỗi đã sửa: 408 tính như lỗi máy chủ, ở chỗ sóng yếu quá 24 giờ thì mục chuyển 'failed', còn hết thời gian chờ
    // trên máy thì không bao giờ. Nay 408 cùng loại với hết thời gian chờ.
    expect(classifyFailure(new ApiClientError(408, 'INTERNAL_ERROR', 'Request Timeout'))).toEqual({
      kind: 'timeout',
    });
    expect(classifyFailure(new ApiClientError(502, 'INTERNAL_ERROR', 'Bad Gateway'))).toEqual(
      http(502),
    );
    expect(classifyFailure(new SyntaxError('Unexpected token <'))).toEqual(unknown);
    expect(classifyFailure('boom')).toEqual(unknown);
  });
});

describe('hàng đợi ghi: máy chủ đang xử lý lần gửi trước (409 REQUEST_IN_PROGRESS)', () => {
  const busyErr = new ApiClientError(
    409,
    'REQUEST_IN_PROGRESS',
    'Yêu cầu đang được xử lý, thử lại sau',
  );

  it('không phải lỗi bỏ hẳn, còn 409 khác (CONFLICT) và 422 thì bỏ hẳn', () => {
    expect(classifyFailure(busyErr)).toEqual({ kind: 'busy' });
    expect(isPermanentError(busyErr)).toBe(false);
    expect(isPermanentError(new ApiClientError(409, 'CONFLICT', 'Trùng'))).toBe(true);
    expect(isPermanentError(new ApiClientError(422, 'VALIDATION_FAILED', 'Sai'))).toBe(true);
    expect(isPermanentError(new ApiClientError(401, 'UNAUTHORIZED', 'Hết phiên'))).toBe(false);
    expect(isPermanentError(new TypeError('Network request failed'))).toBe(false);
  });

  it('giữ trong hàng đợi để gửi lại, chỉ chuyển failed khi kẹt quá lâu', () => {
    expect(afterFailure({ kind: 'busy' }, tries(50), now)).toBe('pending');
    const old = { attempts: 3, stuckSince: ago(OUTBOX_STUCK_AFTER_MS) };
    expect(afterFailure({ kind: 'busy' }, old, now)).toBe('failed');
  });
});

describe('hàng đợi ghi: lỗi khi gửi', () => {
  it('chỉ 4xx trừ 401 là lỗi bỏ hẳn; 401, 5xx giữ để gửi lại', () => {
    expect(isPermanentStatus(409)).toBe(true);
    expect(isPermanentStatus(422)).toBe(true);
    expect(isPermanentStatus(401)).toBe(false);
    expect(isPermanentStatus(500)).toBe(false);
    // Máy chủ hết hạn chờ, quá nhiều yêu cầu: gửi lại sau là được.
    expect(isPermanentStatus(408)).toBe(false);
    expect(isPermanentStatus(429)).toBe(false);
  });

  it('mất mạng thật thì luôn giữ lại, dù đã thử nhiều lần và đã lâu', () => {
    expect(afterFailure(offline, tries(100), now)).toBe('pending');
    const old = { attempts: 100, stuckSince: ago(OUTBOX_STUCK_AFTER_MS * 3) };
    expect(afterFailure(offline, old, now)).toBe('pending');
  });

  it('4xx chuyển sang lỗi ngay; 401 giữ lại chờ làm mới phiên', () => {
    expect(afterFailure(http(422), tries(0), now)).toBe('failed');
    expect(afterFailure(http(401), { attempts: 10, stuckSince: ago(60_000) }, now)).toBe('pending');
  });

  it('5xx (kể cả trang HTML 502 của proxy) giữ đến lần thử thứ tối đa thì chuyển sang lỗi', () => {
    expect(afterFailure(http(500), tries(OUTBOX_MAX_SERVER_TRIES - 2), now)).toBe('pending');
    expect(afterFailure(http(502), tries(OUTBOX_MAX_SERVER_TRIES - 1), now)).toBe('failed');
  });

  it('lỗi không rõ (không phải mất mạng) quá số lần thử thì chuyển sang lỗi, không chặn hàng đợi mãi', () => {
    expect(afterFailure(unknown, tries(OUTBOX_MAX_UNKNOWN_TRIES - 2), now)).toBe('pending');
    expect(afterFailure(unknown, tries(OUTBOX_MAX_UNKNOWN_TRIES - 1), now)).toBe('failed');
  });

  it('mục đứng đầu hỏng (401, lỗi không rõ) quá thời hạn thì chuyển sang lỗi để các mục sau được gửi', () => {
    const stuck = { attempts: 1, stuckSince: ago(OUTBOX_STUCK_AFTER_MS) };
    expect(afterFailure(http(401), stuck, now)).toBe('failed');
    expect(afterFailure(unknown, stuck, now)).toBe('failed');
    const recent = { attempts: 1, stuckSince: ago(OUTBOX_STUCK_AFTER_MS - 60_000) };
    expect(afterFailure(http(401), recent, now)).toBe('pending');
  });

  it('mốc "hỏng từ lúc" tính từ lỗi không phải mất mạng đầu tiên; mất mạng không đặt mốc', () => {
    expect(stuckSinceAfter(offline, null, now)).toBeNull();
    expect(stuckSinceAfter(http(401), null, now)).toBe(now.toISOString());
    expect(stuckSinceAfter(unknown, ago(5000), now)).toBe(ago(5000));
    expect(stuckSinceAfter(offline, ago(5000), now)).toBe(ago(5000));
  });
});

describe('hàng đợi ghi: mục của ai', () => {
  const owner = { userId: 'u-a', htxIds: ['h-1'] };

  it('mục có người tạo chỉ gửi bằng tài khoản người đó', () => {
    expect(ownedBy({ userId: 'u-a', htxId: 'h-9' }, owner)).toBe(true);
    expect(ownedBy({ userId: 'u-b', htxId: 'h-1' }, owner)).toBe(false);
  });

  it('mục cũ chưa lưu người tạo chỉ nhận khi cùng HTX với người đang đăng nhập', () => {
    expect(ownedBy({ userId: null, htxId: 'h-1' }, owner)).toBe(true);
    expect(ownedBy({ userId: null, htxId: 'h-2' }, owner)).toBe(false);
  });
});

describe('hàng đợi ghi: đổi tài khoản giữa lúc đang gửi', () => {
  const itemA = { userId: 'u-a', htxId: 'h-1' };
  const ownerA = { userId: 'u-a', htxIds: ['h-1'] };
  const ownerB = { userId: 'u-b', htxIds: ['h-1'] };

  it('vẫn là phiên lúc bắt đầu gửi thì gửi tiếp', () => {
    expect(canSendNext(itemA, ownerA, 3, 3)).toBe(true);
  });

  it('A đăng xuất, B đăng nhập giữa vòng gửi: dừng, không gửi mục của A bằng token của B', () => {
    expect(canSendNext(itemA, ownerB, 3, 4)).toBe(false);
    expect(canSendNext(itemA, ownerB, 3, 3)).toBe(false);
  });

  it('đã đăng xuất (không còn phiên) hoặc phiên đổi dù cùng người: dừng', () => {
    expect(canSendNext(itemA, null, 3, 3)).toBe(false);
    expect(canSendNext(itemA, ownerA, 3, 4)).toBe(false);
  });
});

describe('hàng đợi ghi: máy chủ không trả lời quá OUTBOX_SEND_TIMEOUT_MS', () => {
  const timeout = { kind: 'timeout' } as const;
  const now = new Date('2026-12-22T07:00:00Z');
  it('không tính lần thử, vẫn chờ gửi lại', () => {
    expect(countsAsAttempt(timeout)).toBe(false);
    expect(afterFailure(timeout, { attempts: 0, stuckSince: null }, now)).toBe('pending');
  });
  it('không đặt mốc bắt đầu hỏng, sóng yếu lâu mấy cũng không chuyển failed', () => {
    expect(stuckSinceAfter(timeout, null, now)).toBeNull();
    const since = new Date(now.getTime() - OUTBOX_STUCK_AFTER_MS).toISOString();
    expect(afterFailure(timeout, { attempts: 0, stuckSince: since }, now)).toBe('pending');
  });
  // Lỗi đã sửa: một lần quá hạn đặt mốc, mất mạng hơn 24 giờ giữ mốc đó, lần quá hạn kế tiếp chuyển mục sang 'failed',
  // các thao tác xếp sau được gửi trước nó.
  it('quá hạn, mất mạng hơn 24 giờ, rồi quá hạn lần nữa: vẫn chờ gửi, giữ thứ tự', () => {
    const monday = new Date(now.getTime() - OUTBOX_STUCK_AFTER_MS - 60 * 60_000);
    let item = { attempts: 0, stuckSince: null as string | null };
    for (const [failure, at] of [
      [timeout, monday],
      [offline, new Date(monday.getTime() + 60_000)],
      [timeout, now],
    ] as const) {
      expect(afterFailure(failure, item, at)).toBe('pending');
      item = {
        attempts: item.attempts + (countsAsAttempt(failure) ? 1 : 0),
        stuckSince: stuckSinceAfter(failure, item.stuckSince, at),
      };
    }
    expect(item).toEqual({ attempts: 0, stuckSince: null });
  });
  it('mốc hỏng có từ lỗi khác (401) thì lỗi do mạng không làm mục chuyển failed', () => {
    const since = new Date(now.getTime() - OUTBOX_STUCK_AFTER_MS).toISOString();
    expect(afterFailure(timeout, { attempts: 3, stuckSince: since }, now)).toBe('pending');
    expect(stuckSinceAfter(timeout, since, now)).toBe(since);
  });
});

describe('hàng đợi ghi: máy chủ lỗi dù mạng bình thường', () => {
  const noStorage = new ApiClientError(503, 'PHOTO_STORAGE_UNAVAILABLE', 'Chưa lưu được ảnh');

  // Lỗi đã sửa: máy chủ không có kho ảnh, ký hợp đồng báo "sẽ gửi khi có mạng" và chữ ký nằm đầu hàng đợi chặn các
  // thao tác sau.
  it('kho ảnh hỏng: báo ngay cho người dùng, không giữ trong hàng đợi', () => {
    expect(isPermanentError(noStorage)).toBe(true);
    expect(afterFailure(classifyFailure(noStorage), { attempts: 0, stuckSince: null }, now)).toBe(
      'failed',
    );
  });

  it('5xx khác vẫn giữ để gửi lại', () => {
    const err = new ApiClientError(503, 'INTERNAL_ERROR', 'x');
    expect(isPermanentError(err)).toBe(false);
    expect(afterFailure(classifyFailure(err), { attempts: 0, stuckSince: null }, now)).toBe(
      'pending',
    );
  });

  it('câu báo nói đúng nguyên nhân: mạng hay máy chủ', () => {
    const reason = (err: unknown) => queuedReason(classifyFailure(err));
    expect(reason(new TypeError('Network request failed'))).toBe('offline');
    expect(reason(new RequestTimeoutError())).toBe('offline');
    expect(reason(new ApiClientError(502, 'INTERNAL_ERROR', 'x'))).toBe('server');
    expect(queuedText('offline')).toBe(text.form.queued);
    expect(queuedText('server')).toBe(text.form.queuedServer);
  });
});
