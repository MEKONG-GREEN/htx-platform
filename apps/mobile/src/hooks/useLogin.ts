import { useMutation } from '@tanstack/react-query';
import { ApiClientError, authLogin } from '@htx/api-client';
import { LoginRequestSchema, vi } from '@htx/shared';
import { saveSession } from '@/lib/session';

/** Logic đăng nhập nằm ở hook; màn hình chỉ hiển thị. */
export function useLogin() {
  return useMutation({
    mutationFn: async (input: { phone: string; password: string; deviceId: string }) => {
      const parsed = LoginRequestSchema.safeParse(input);
      if (!parsed.success) {
        throw new Error(parsed.error.issues[0]?.message ?? vi.error.VALIDATION_FAILED);
      }
      const { data } = await authLogin(parsed.data);
      return saveSession(data);
    },
  });
}

export function loginErrorMessage(err: unknown): string {
  if (err instanceof ApiClientError) return err.message;
  if (err instanceof TypeError) return 'Không kết nối được máy chủ, kiểm tra mạng';
  if (err instanceof Error) return err.message;
  return vi.error.INTERNAL_ERROR;
}
