import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Platform } from 'react-native';
import {
  authChangePassword,
  authForgotPassword,
  authLogin,
  authResetPassword,
  authSettings,
  authVerifyOtp,
} from '@htx/api-client';
import { LoginRequestSchema, vi } from '@htx/shared';
import { saveSession } from '@/lib/session';

const deviceId = `${Platform.OS}-app`;

/**
 * Đăng nhập (FN-09). Đăng nhập, quên mật khẩu chỉ chạy khi có mạng nên không đi qua outbox.
 * Đăng nhập xong xóa toàn bộ dữ liệu đã nạp: phiên, HTX, danh sách của tài khoản trước không được dùng lại
 * (màn Chọn vai trò đọc phiên cũ thì ghi nhầm HTX của tài khoản trước, mọi API trả 403).
 */
export function useLogin() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (input: { phone: string; password: string }) => {
      const parsed = LoginRequestSchema.safeParse({ ...input, deviceId });
      if (!parsed.success)
        throw new Error(parsed.error.issues[0]?.message ?? vi.error.VALIDATION_FAILED);
      const { data } = await authLogin(parsed.data);
      return saveSession(data);
    },
    onSuccess: (session) => {
      qc.clear();
      qc.setQueryData(['session'], session);
    },
  });
}

/** Công tắc OTP: Bật thì hiện "Quên mật khẩu?" (FN-09 luồng phụ). */
export function useAuthSettings() {
  return useQuery({
    queryKey: ['auth', 'settings'],
    queryFn: async () => (await authSettings()).data,
  });
}

/** Gửi OTP qua email (FN-10 B1). */
export function useForgotPassword() {
  return useMutation({
    mutationFn: async (login: string) => (await authForgotPassword({ login })).data,
  });
}

/** Xác nhận OTP (FN-10 B2), nhận mã đặt lại. */
export function useVerifyOtp() {
  return useMutation({
    mutationFn: async (input: { login: string; otp: string }) => (await authVerifyOtp(input)).data,
  });
}

/** Đặt mật khẩu mới: bằng mã đặt lại (sau quên mật khẩu) hoặc khi đang đăng nhập bằng mật khẩu tạm (FN-10 B3). */
export function useSetPassword() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (input: {
      resetToken?: string | undefined;
      currentPassword?: string;
      newPassword: string;
    }) => {
      if (input.resetToken) {
        await authResetPassword({ resetToken: input.resetToken, newPassword: input.newPassword });
        return null;
      }
      // Lần đầu dùng mật khẩu tạm thì không gửi mật khẩu hiện tại (API cho bỏ trống).
      const { data } = await authChangePassword({
        ...(input.currentPassword ? { currentPassword: input.currentPassword } : {}),
        newPassword: input.newPassword,
        deviceId,
      });
      return saveSession(data);
    },
    onSuccess: (session) => {
      if (session) qc.setQueryData(['session'], session);
    },
  });
}
