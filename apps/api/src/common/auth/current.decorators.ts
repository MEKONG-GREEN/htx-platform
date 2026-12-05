import { createParamDecorator, type ExecutionContext } from '@nestjs/common';
import { AppError } from '../errors/app-error.js';
import type { AppRequest, AuthUser, HtxContext } from './request-context.js';

export const CurrentUser = createParamDecorator((_: unknown, ctx: ExecutionContext): AuthUser => {
  const user = ctx.switchToHttp().getRequest<AppRequest>().user;
  if (!user) throw new AppError('UNAUTHENTICATED');
  return user;
});

/** HTX đang làm việc. Chỉ có trên endpoint gắn @RequireModule. */
export const CurrentHtx = createParamDecorator((_: unknown, ctx: ExecutionContext): HtxContext => {
  const htx = ctx.switchToHttp().getRequest<AppRequest>().htx;
  if (!htx) throw new Error('CurrentHtx dùng trên endpoint chưa gắn @RequireModule');
  return htx;
});
