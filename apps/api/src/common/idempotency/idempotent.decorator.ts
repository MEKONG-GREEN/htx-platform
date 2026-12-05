import { applyDecorators, SetMetadata, UseInterceptors } from '@nestjs/common';
import { ApiHeader } from '@nestjs/swagger';
import { IdempotencyInterceptor } from './idempotency.interceptor.js';

export const IDEMPOTENT = 'idempotent';

/**
 * Endpoint ghi nhận dữ liệu từ mobile: bắt buộc header Idempotency-Key.
 * Gửi lại cùng key thì nhận lại đúng response cũ, không tạo bản ghi mới.
 */
export const Idempotent = () =>
  applyDecorators(
    SetMetadata(IDEMPOTENT, true),
    UseInterceptors(IdempotencyInterceptor),
    ApiHeader({ name: 'Idempotency-Key', required: true, description: 'UUID tạo trên máy' }),
  );
