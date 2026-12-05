import { Global, Module } from '@nestjs/common';
import { APP_FILTER, APP_GUARD } from '@nestjs/core';
import { AccessRepository } from './access/access.repository.js';
import { ModuleAccessGuard } from './access/module-access.guard.js';
import { AuthGuard } from './auth/auth.guard.js';
import { TokenService } from './auth/token.service.js';
import { AllExceptionsFilter } from './errors/all-exceptions.filter.js';
import { IdempotencyInterceptor } from './idempotency/idempotency.interceptor.js';
import { IdempotencyRepository } from './idempotency/idempotency.repository.js';
import { PrismaModule } from './prisma/prisma.module.js';

/** Hạ tầng dùng chung: Prisma, guard đăng nhập và quyền module, định dạng lỗi, idempotency. */
@Global()
@Module({
  imports: [PrismaModule],
  providers: [
    TokenService,
    AccessRepository,
    IdempotencyRepository,
    IdempotencyInterceptor,
    // Thứ tự quan trọng: đăng nhập trước, quyền module sau.
    { provide: APP_GUARD, useClass: AuthGuard },
    { provide: APP_GUARD, useClass: ModuleAccessGuard },
    { provide: APP_FILTER, useClass: AllExceptionsFilter },
  ],
  exports: [TokenService, IdempotencyRepository, IdempotencyInterceptor],
})
export class CommonModule {}
