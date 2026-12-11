import { useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';
import { AppState } from 'react-native';
import { OUTBOX_FAILED_KEY } from '@/hooks/useOutbox';
import { flush } from '@/lib/outbox';
import { OUTBOX_RETRY_MS } from '@/logic/outbox';

/**
 * Tự gửi lại hàng đợi ghi (src/lib/outbox.ts): lúc mở app, khi quay lại app và mỗi 30 giây khi app đang mở. Gửi được
 * mục nào thì làm mới dữ liệu đang xem để danh sách hiện bản ghi vừa lưu; có mục không gửi được thì làm mới
 * dải báo lỗi ở trang chủ (OutboxFailed).
 */
export function useOutboxSync() {
  const queryClient = useQueryClient();
  useEffect(() => {
    let active = AppState.currentState === 'active';
    const run = () => {
      flush()
        .then(({ sent, failed }) => {
          if (sent > 0) void queryClient.invalidateQueries();
          else if (failed > 0) void queryClient.invalidateQueries({ queryKey: OUTBOX_FAILED_KEY });
        })
        // Lỗi đọc SQLite hay mạng: lần sau thử lại, mục vẫn nằm trong hàng đợi.
        .catch(() => undefined);
    };
    run();
    const sub = AppState.addEventListener('change', (state) => {
      active = state === 'active';
      if (active) run();
    });
    const timer = setInterval(() => {
      if (active) run();
    }, OUTBOX_RETRY_MS);
    return () => {
      sub.remove();
      clearInterval(timer);
    };
  }, [queryClient]);
}
