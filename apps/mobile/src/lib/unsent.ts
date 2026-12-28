import { failedItems, reviewCount, waitingOpCount } from './outbox';
import { waitingPhotoCount } from './photos';

/** Mọi thứ của người đang đăng nhập chưa lên máy chủ: đang chờ, bị từ chối, cần xem lại và ảnh. */
export async function unsentCount(): Promise<number> {
  const [ops, photos, failed, review] = await Promise.all([
    waitingOpCount(),
    waitingPhotoCount(),
    failedItems(),
    reviewCount(),
  ]);
  return ops + photos + failed.length + review;
}
