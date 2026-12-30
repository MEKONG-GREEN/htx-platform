import { useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';
import { AppState } from 'react-native';
import { flush } from '@/lib/outbox';
import { onQueueChange } from '@/lib/queueEvents';
import { uploadPending } from '@/lib/photos';
import { OUTBOX_RETRY_MS } from '@/logic/outbox';
import { QUEUE_KEY } from './usePending';

/**
 * Tự gửi lại hàng đợi ghi (src/lib/outbox.ts), rồi tải các ảnh đang chờ (src/lib/photos.ts): lúc mở app, khi quay lại
 * app và mỗi 30 giây khi app đang mở. Gửi được
 * mục nào, hay có mục vừa chuyển lỗi, thì làm mới dữ liệu đang xem (kể cả dải báo lỗi ở trang chủ, OutboxFailed).
 */
export function useOutboxSync() {
  const queryClient = useQueryClient();
  useEffect(() => {
    // Lưu thêm, gửi xong, hay bị từ chối: đọc lại phần "Chờ gửi" trên các màn đang mở và ảnh đang chờ.
    const unsubscribe = onQueueChange(() => {
      void queryClient.invalidateQueries({ queryKey: QUEUE_KEY });
      void queryClient.invalidateQueries({ queryKey: ['photo-queue'] });
    });
    let active = AppState.currentState === 'active';
    const run = () => {
      flush()
        .then(({ sent, failed }) => {
          // Có mục vừa chuyển lỗi (ví dụ người khác đã sửa bản ghi trên máy chủ) cũng làm mới hết: màn đang xem phải
          // hiện bản trên máy chủ, không giữ bản sửa trên máy đã bị từ chối; dải báo lỗi trang chủ cũng được làm mới.
          if (sent > 0 || failed > 0) void queryClient.invalidateQueries();
        })
        // Lỗi đọc SQLite hay mạng: lần sau thử lại, mục vẫn nằm trong hàng đợi.
        .catch(() => undefined)
        // Sau khi gửi khai báo ảnh (outbox) mới tải tệp ảnh đang chờ lên kho; tải được ảnh nào thì làm mới dữ liệu
        // để "Chờ tải lên" chuyển thành ảnh xem được.
        .then(() => uploadPending())
        .then((done) => {
          if (done > 0) void queryClient.invalidateQueries();
          // Không tải được thì vẫn đọc lại hàng đợi ảnh, để màn hiện lý do mới nhất.
          else void queryClient.invalidateQueries({ queryKey: ['photo-queue'] });
        })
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
      unsubscribe();
      sub.remove();
      clearInterval(timer);
    };
  }, [queryClient]);
}
