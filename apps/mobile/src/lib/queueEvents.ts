/**
 * Báo khi hàng đợi ghi hoặc hàng đợi ảnh đổi (src/lib/outbox.ts, photos.ts), để màn đang xem đọc lại phần "Chờ gửi".
 * useOutboxSync nối với react-query.
 */
const listeners = new Set<() => void>();

export function onQueueChange(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function emitQueueChange(): void {
  listeners.forEach((l) => l());
}
