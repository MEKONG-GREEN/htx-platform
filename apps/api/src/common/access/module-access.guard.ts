import { type CanActivate, type ExecutionContext, Injectable } from '@nestjs/common';
import { Reflector } from '@nestjs/core';
import { z } from 'zod';
import { AppError } from '../errors/app-error.js';
import { HTX_HEADER, type AppRequest } from '../auth/request-context.js';
import { decideAccess } from './access-policy.js';
import { AccessRepository } from './access.repository.js';
import { REQUIRE_MODULE, type ModuleRequirement } from './require-module.decorator.js';

const HtxIdSchema = z.uuid();

/** Chạy sau AuthGuard. Endpoint không gắn @RequireModule thì bỏ qua. */
@Injectable()
export class ModuleAccessGuard implements CanActivate {
  constructor(
    private readonly reflector: Reflector,
    private readonly access: AccessRepository,
  ) {}

  async canActivate(ctx: ExecutionContext): Promise<boolean> {
    const req = ctx.switchToHttp().getRequest<AppRequest>();
    const requirement = this.reflector.getAllAndOverride<ModuleRequirement | undefined>(
      REQUIRE_MODULE,
      [ctx.getHandler(), ctx.getClass()],
    );
    if (!requirement) return true;
    if (!req.user) throw new AppError('UNAUTHENTICATED');

    const parsed = HtxIdSchema.safeParse(req.headers[HTX_HEADER]);
    if (!parsed.success) throw new AppError('VALIDATION_FAILED', { header: 'X-Htx-Id' });
    const htxId = parsed.data;

    const facts = await this.access.loadFacts(req.user.userId, htxId, requirement.module);
    const decision = decideAccess(facts, requirement.level);
    if (!decision.ok) throw new AppError(decision.code);

    req.htx = { htxId, level: decision.level };
    return true;
  }
}
