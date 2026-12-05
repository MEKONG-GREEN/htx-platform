import {
  type CallHandler,
  type ExecutionContext,
  Injectable,
  type NestInterceptor,
} from '@nestjs/common';
import type { Response } from 'express';
import { from, type Observable, of, switchMap } from 'rxjs';
import { AppError } from '../errors/app-error.js';
import type { AppRequest } from '../auth/request-context.js';
import { IdempotencyRepository } from './idempotency.repository.js';

const KEY_PATTERN = /^[A-Za-z0-9-]{8,100}$/;

@Injectable()
export class IdempotencyInterceptor implements NestInterceptor {
  constructor(private readonly repo: IdempotencyRepository) {}

  intercept(ctx: ExecutionContext, next: CallHandler): Observable<unknown> {
    const http = ctx.switchToHttp();
    const req = http.getRequest<AppRequest>();
    const res = http.getResponse<Response>();
    const key = req.headers['idempotency-key'];
    if (typeof key !== 'string' || !KEY_PATTERN.test(key)) {
      throw new AppError('IDEMPOTENCY_KEY_REQUIRED');
    }
    const userId = req.user?.userId;
    if (!userId) throw new AppError('UNAUTHENTICATED');

    return from(this.repo.find(key, userId)).pipe(
      switchMap((stored) => {
        if (stored) {
          res.status(stored.statusCode);
          return of(stored.body);
        }
        return next
          .handle()
          .pipe(
            switchMap((body: unknown) =>
              from(
                this.repo
                  .save(key, userId, req.method, req.path, { statusCode: res.statusCode, body })
                  .then(() => body),
              ),
            ),
          );
      }),
    );
  }
}
