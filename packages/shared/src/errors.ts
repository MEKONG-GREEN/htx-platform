import { z } from 'zod';
import { ERROR_CODES, ERROR_STATUS } from './generated/shared.js';

/**
 * Mã lỗi API dùng chung. Server trả `{ code, message, details }`;
 * client dựa vào `code` để xử lý, `message` (tiếng Việt) để hiển thị.
 * Khai báo trong data/shared.json, dùng chung với backend Go.
 */
export { ERROR_CODES, ERROR_STATUS };

export type ErrorCode = (typeof ERROR_CODES)[number];

export interface ApiError {
  code: ErrorCode;
  message: string;
  details?: unknown;
}

export const ApiErrorSchema = z.object({
  code: z.enum(ERROR_CODES),
  message: z.string(),
  details: z.unknown().optional(),
});

/**
 * Lỗi theo ô trong `details` của lỗi API (`[{ path, message }]`) thành bảng ô → câu lỗi. Mục sai dạng thì bỏ qua;
 * `details` không phải mảng thì trả bảng rỗng.
 */
export function fieldErrors(details: unknown): Record<string, string> {
  if (!Array.isArray(details)) return {};
  const out: Record<string, string> = {};
  for (const d of details as unknown[]) {
    if (typeof d !== 'object' || d === null) continue;
    const { path, message } = d as { path?: unknown; message?: unknown };
    if (typeof path === 'string' && typeof message === 'string') out[path] = message;
  }
  return out;
}

/**
 * Đặt mật khẩu mới bằng mật khẩu tạm mà API đòi mật khẩu hiện tại (lỗi ở ô `currentPassword`): đã quá thời gian được bỏ
 * qua mật khẩu hiện tại (TempPasswordWindow, 30 phút sau lần đăng nhập). Màn đặt mật khẩu mới không có ô này, người dùng
 * phải đăng nhập lại bằng mật khẩu tạm.
 */
export function tempLoginExpired(details: unknown): boolean {
  return fieldErrors(details).currentPassword !== undefined;
}
