import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { deletePhotoFiles } from '@/lib/photos';
import { discardFailed, failedItems, flush, retryFailed } from '@/lib/outbox';

/** Khóa react-query của các mục hàng đợi không gửi được; useOutboxSync làm mới sau mỗi lần gửi. */
export const OUTBOX_FAILED_KEY = ['outbox', 'failed'] as const;

/** Thao tác ghi không gửi được của người đang đăng nhập (src/lib/outbox.ts), để trang chủ báo cho người dùng. */
export const useOutboxFailed = () =>
  useQuery({ queryKey: OUTBOX_FAILED_KEY, queryFn: failedItems, staleTime: 0 });

/** Đưa các mục lỗi (hoặc riêng một mục) về hàng chờ rồi gửi ngay. */
export function useRetryFailed() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (only: string | undefined) => {
      await retryFailed(only);
      return flush();
    },
    onSettled: () => qc.invalidateQueries(),
  });
}

/** Bỏ các mục lỗi (hoặc riêng một mục) cùng ảnh của chúng (người dùng đã xác nhận). */
export function useDiscardFailed() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (only: string | undefined) => deletePhotoFiles(await discardFailed(only)),
    onSettled: () => qc.invalidateQueries({ queryKey: OUTBOX_FAILED_KEY }),
  });
}
