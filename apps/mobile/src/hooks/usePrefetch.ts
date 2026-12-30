import { useEffect, useSyncExternalStore } from 'react';
import { AppState } from 'react-native';
import { prefetchIfDue, prefetchState, subscribePrefetch } from '@/lib/prefetch';
import { PREFETCH_CHECK_MS } from '@/logic/prefetch';

/** Lỗi ngoài dự kiến (SecureStore, SQLite): lần sau thử lại, không ảnh hưởng màn đang xem. */
const check = () => void prefetchIfDue().catch(() => undefined);

/** Giữ dữ liệu offline mới khi app đang mở: kiểm tra lúc mở, khi quay lại app và theo nhịp. Gắn một lần ở _layout. */
export function usePrefetchLoop(): void {
  useEffect(() => {
    check();
    const sub = AppState.addEventListener('change', (s) => {
      if (s === 'active') check();
    });
    const timer = setInterval(check, PREFETCH_CHECK_MS);
    return () => {
      sub.remove();
      clearInterval(timer);
    };
  }, []);
}

/** Trạng thái tải trước cho trang chủ; vào trang chủ (vừa đăng nhập, đổi HTX) thì tải ngay, không đợi nhịp. */
export function usePrefetchStatus() {
  useEffect(check, []);
  return useSyncExternalStore(subscribePrefetch, prefetchState);
}
