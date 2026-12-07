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
