import {
  type ArgumentsHost,
  Catch,
  type ExceptionFilter,
  HttpException,
  HttpStatus,
  Logger,
} from '@nestjs/common';
import type { Response } from 'express';
import { vi, type ApiError, type ErrorCode } from '@htx/shared';
import { AppError } from './app-error.js';

const FROM_HTTP: Partial<Record<number, ErrorCode>> = {
  400: 'VALIDATION_FAILED',
  401: 'UNAUTHENTICATED',
  403: 'FORBIDDEN',
  404: 'NOT_FOUND',
  409: 'CONFLICT',
};

/** Đưa mọi lỗi về dạng `{ code, message, details }`. Lỗi không lường trước trả 500, không lộ chi tiết. */
@Catch()
export class AllExceptionsFilter implements ExceptionFilter {
  private readonly logger = new Logger('Exception');

  catch(exception: unknown, host: ArgumentsHost): void {
    const res = host.switchToHttp().getResponse<Response>();
    let status: number = HttpStatus.INTERNAL_SERVER_ERROR;
    let body: ApiError = { code: 'INTERNAL_ERROR', message: vi.error.INTERNAL_ERROR };

    if (exception instanceof AppError) {
      status = exception.status;
      body = { code: exception.code, message: exception.message, details: exception.details };
    } else if (exception instanceof HttpException) {
      status = exception.getStatus();
      const code = FROM_HTTP[status] ?? 'INTERNAL_ERROR';
      body = { code, message: vi.error[code] };
    } else {
      this.logger.error(exception);
    }

    res.status(status).json(body);
  }
}
