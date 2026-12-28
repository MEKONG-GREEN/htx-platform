import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiClientError } from '@htx/api-client';
import { vi as text } from '@htx/shared';
import {
  isUnreachable,
  loadErrorText,
  NoOfflineCopyError,
  READ_TIMEOUT_MS,
  readErrorText,
  readFromNetwork,
  readWithFallback,
  SessionChangedError,
  shouldRetryRead,
  SLOW_READ_MS,
} from './offlineRead';

const offline = () => Promise.reject(new TypeError('Network request failed'));
const later = <T>(value: T, ms: number) =>
  new Promise<T>((resolve) => setTimeout(() => resolve(value), ms));

function deps<T>(over: {
  load: () => Promise<T>;
  copy?: T;
  current?: () => boolean;
  shown?: boolean;
}) {
  return {
    load: over.load,
    save: vi.fn(() => Promise.resolve()),
    stored: vi.fn(() => Promise.resolve(over.copy)),
    isCurrent: over.current ?? (() => true),
    shown: over.shown ?? false,
    onLate: vi.fn(),
  };
}

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

describe('readWithFallback', () => {
  it('có mạng: trả bản mới và lưu lại, không đọc bản lưu', async () => {
    const d = deps({ load: () => Promise.resolve('mới'), copy: 'cũ' });
    await expect(readWithFallback(d)).resolves.toBe('mới');
    expect(d.save).toHaveBeenCalledWith('mới');
    expect(d.stored).not.toHaveBeenCalled();
  });

  it('mất mạng: trả bản lưu', async () => {
    const d = deps({ load: offline, copy: 'cũ' });
    await expect(readWithFallback(d)).resolves.toBe('cũ');
    expect(d.save).not.toHaveBeenCalled();
  });

  it('mất mạng, chưa có bản lưu: báo cần mở app khi có mạng', async () => {
    await expect(readWithFallback(deps({ load: offline }))).rejects.toBeInstanceOf(
      NoOfflineCopyError,
    );
  });

  it('sóng yếu: quá SLOW_READ_MS thì mở bản lưu, bản mới về sau đưa lên màn và lưu', async () => {
    const d = deps({ load: () => later('mới', SLOW_READ_MS + 2000), copy: 'cũ' });
    const p = readWithFallback(d);
    await vi.advanceTimersByTimeAsync(SLOW_READ_MS);
    await expect(p).resolves.toBe('cũ');
    expect(d.onLate).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(2001);
    expect(d.onLate).toHaveBeenCalledWith('mới');
    expect(d.save).toHaveBeenCalledWith('mới');
  });

  it('màn đang có dữ liệu (tải lại sau khi ghi): chờ bản mới, không lấy bản lưu trước khi ghi', async () => {
    const d = deps({ load: () => later('mới', SLOW_READ_MS + 2000), copy: 'cũ', shown: true });
    const p = readWithFallback(d);
    await vi.advanceTimersByTimeAsync(SLOW_READ_MS + 2000);
    await expect(p).resolves.toBe('mới');
  });

  it('máy chủ trả lời đúng lúc đang đọc bản lưu: dùng bản của máy chủ', async () => {
    const d = deps({ load: () => later('mới', SLOW_READ_MS + 10), copy: 'cũ' });
    d.stored.mockImplementation(() => later('cũ', 50));
    const p = readWithFallback(d);
    await vi.advanceTimersByTimeAsync(SLOW_READ_MS + 50);
    await expect(p).resolves.toBe('mới');
  });

  it('sóng yếu, chưa có bản lưu: chờ máy chủ tới hạn rồi báo', async () => {
    const d = deps({ load: () => new Promise<string>(() => undefined) });
    const check = expect(readWithFallback(d)).rejects.toBeInstanceOf(NoOfflineCopyError);
    await vi.advanceTimersByTimeAsync(READ_TIMEOUT_MS);
    await check;
  });

  it('sóng yếu, chưa có bản lưu nhưng máy chủ trả lời trước hạn: trả bản mới', async () => {
    const p = readWithFallback(deps({ load: () => later('mới', SLOW_READ_MS + 1000) }));
    await vi.advanceTimersByTimeAsync(SLOW_READ_MS + 1000);
    await expect(p).resolves.toBe('mới');
  });

  it('trang đăng nhập Wi-Fi (HTML, trường không có): không lưu đè, dùng bản lưu', async () => {
    const html = deps<unknown>({ load: () => Promise.resolve(new Blob(['<html>'])), copy: 'cũ' });
    await expect(readWithFallback(html)).resolves.toBe('cũ');
    expect(html.save).not.toHaveBeenCalled();
    const field = deps<unknown>({ load: () => Promise.resolve(undefined), copy: 'cũ' });
    await expect(readWithFallback(field)).resolves.toBe('cũ');
    expect(field.save).not.toHaveBeenCalled();
  });

  it('máy chủ lỗi mà chưa có bản lưu: giữ lỗi máy chủ, không bảo người dùng mở app khi có mạng', async () => {
    const err = new ApiClientError(503, 'INTERNAL_ERROR', 'x');
    await expect(readWithFallback(deps({ load: () => Promise.reject(err) }))).rejects.toBe(err);
  });

  it('không có quyền: báo lỗi, không dùng bản lưu', async () => {
    const err = new ApiClientError(403, 'FORBIDDEN', 'x');
    const d = deps({ load: () => Promise.reject(err), copy: 'cũ' });
    await expect(readWithFallback(d)).rejects.toBe(err);
  });

  it('đổi người dùng hoặc HTX trong lúc chờ: không lưu, không trả dữ liệu cũ', async () => {
    const ok = deps({ load: () => Promise.resolve('của A'), current: () => false });
    await expect(readWithFallback(ok)).rejects.toBeInstanceOf(SessionChangedError);
    expect(ok.save).not.toHaveBeenCalled();
    const lost = deps({ load: offline, copy: 'của A', current: () => false });
    await expect(readWithFallback(lost)).rejects.toBeInstanceOf(SessionChangedError);
  });

  it('bản mới về trễ sau khi đã đổi HTX: không đưa lên màn', async () => {
    let current = true;
    const d = deps({
      load: () => later('của A', SLOW_READ_MS + 1000),
      copy: 'cũ',
      current: () => current,
    });
    const p = readWithFallback(d);
    await vi.advanceTimersByTimeAsync(SLOW_READ_MS);
    await p;
    current = false;
    await vi.advanceTimersByTimeAsync(1001);
    expect(d.onLate).not.toHaveBeenCalled();
    expect(d.save).not.toHaveBeenCalled();
  });
});

describe('readFromNetwork', () => {
  it('mất mạng thì ném lỗi, không dùng bản lưu (tải trước cần biết để dừng)', async () => {
    await expect(readFromNetwork(deps({ load: offline, copy: 'cũ' }))).rejects.toBeInstanceOf(
      TypeError,
    );
  });
});

describe('phân loại lỗi đọc', () => {
  it.each([
    [200, true],
    [401, true],
    [429, true],
    [502, true],
    [403, false],
    [404, false],
    [422, false],
  ])('mã %i: dùng bản lưu = %s', (status, expected) => {
    expect(isUnreachable(new ApiClientError(status, 'X', 'x'))).toBe(expected);
  });

  it('thiếu bản lưu: báo cách khắc phục và không thử lại; lỗi khác báo chung, thử lại một lần', () => {
    const none = new NoOfflineCopyError();
    expect(loadErrorText(none)).toBe(none.message);
    expect(loadErrorText(new Error('x'))).not.toBe(none.message);
    // Thời tiết: câu của máy chủ thì hiện, lỗi kỹ thuật khi mất mạng thì không.
    expect(readErrorText(new TypeError('Network request failed'))).toBe(text.form.loadFailed);
    const busy = new ApiClientError(503, 'WEATHER_UNAVAILABLE', 'Đang bận');
    expect(readErrorText(busy)).toBe('Đang bận');
    expect(shouldRetryRead(0, none)).toBe(false);
    expect(shouldRetryRead(0, new Error('x'))).toBe(true);
    expect(shouldRetryRead(1, new Error('x'))).toBe(false);
  });
});
