import { HttpStatus } from '@nestjs/common';
import { vi, type ErrorCode } from '@htx/shared';

const STATUS: Record<ErrorCode, HttpStatus> = {
  VALIDATION_FAILED: HttpStatus.BAD_REQUEST,
  UNAUTHENTICATED: HttpStatus.UNAUTHORIZED,
  INVALID_CREDENTIALS: HttpStatus.UNAUTHORIZED,
  ACCOUNT_LOCKED: HttpStatus.LOCKED,
  FORBIDDEN: HttpStatus.FORBIDDEN,
  MODULE_DISABLED: HttpStatus.FORBIDDEN,
  NOT_FOUND: HttpStatus.NOT_FOUND,
  CONFLICT: HttpStatus.CONFLICT,
  IDEMPOTENCY_KEY_REQUIRED: HttpStatus.BAD_REQUEST,
  AREA_EXCEEDS_LAND: HttpStatus.UNPROCESSABLE_ENTITY,
  INTERNAL_ERROR: HttpStatus.INTERNAL_SERVER_ERROR,
};

/** Lỗi nghiệp vụ. Ném AppError thay vì HttpException để mọi lỗi có cùng dạng. */
export class AppError extends Error {
  readonly status: HttpStatus;

  constructor(
    readonly code: ErrorCode,
    readonly details?: unknown,
    message: string = vi.error[code],
  ) {
    super(message);
    this.status = STATUS[code];
  }
}
