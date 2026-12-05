import { randomUUID } from 'node:crypto';
import { Injectable } from '@nestjs/common';
import {
  effectiveLevel,
  type LoginRequestSchema,
  type LoginResponse,
  type Membership,
} from '@htx/shared';
import type { z } from 'zod';
import { TokenService } from '../../common/auth/token.service.js';
import { AppError } from '../../common/errors/app-error.js';
import { AuthRepository, type MembershipRecord, type UserRecord } from './auth.repository.js';
import { PasswordHasher } from './password-hasher.js';

export const MAX_FAILED_LOGINS = 5;
export const LOCK_MINUTES = 15;
const DEFAULT_DEVICE = 'unknown';

@Injectable()
export class AuthService {
  constructor(
    private readonly repo: AuthRepository,
    private readonly tokens: TokenService,
    private readonly hasher: PasswordHasher,
  ) {}

  async login(
    input: z.output<typeof LoginRequestSchema>,
    now = new Date(),
  ): Promise<LoginResponse> {
    const user = await this.repo.findUserByPhone(input.phone);
    // Không tiết lộ số điện thoại có tồn tại hay không.
    if (!user || !user.active) throw new AppError('INVALID_CREDENTIALS');
    if (user.lockedUntil && user.lockedUntil > now) throw new AppError('ACCOUNT_LOCKED');

    const ok = await this.hasher.verify(user.passwordHash, input.password);
    if (!ok) {
      const count = user.failedLoginCount + 1;
      const locked = count >= MAX_FAILED_LOGINS;
      await this.repo.recordFailedLogin(
        user.id,
        locked ? 0 : count,
        locked ? new Date(now.getTime() + LOCK_MINUTES * 60_000) : null,
      );
      throw new AppError(locked ? 'ACCOUNT_LOCKED' : 'INVALID_CREDENTIALS');
    }

    if (user.failedLoginCount > 0 || user.lockedUntil) await this.repo.resetFailedLogins(user.id);
    return this.issueTokens(user, input.deviceId ?? DEFAULT_DEVICE);
  }

  /** Xoay vòng refresh token. Dùng lại token đã thu hồi = nghi bị lộ → thu hồi mọi phiên của máy đó. */
  async refresh(refreshToken: string, now = new Date()): Promise<LoginResponse> {
    const session = await this.repo.findSessionByHash(TokenService.hash(refreshToken));
    if (!session) throw new AppError('UNAUTHENTICATED');
    if (session.revokedAt) {
      await this.repo.revokeDeviceSessions(session.userId, session.deviceId);
      throw new AppError('UNAUTHENTICATED');
    }
    if (session.expiresAt <= now) throw new AppError('UNAUTHENTICATED');

    const user = await this.repo.findUserById(session.userId);
    if (!user || !user.active) throw new AppError('UNAUTHENTICATED');
    await this.repo.revokeSession(session.id);
    return this.issueTokens(user, session.deviceId);
  }

  async logout(refreshToken: string): Promise<void> {
    const session = await this.repo.findSessionByHash(TokenService.hash(refreshToken));
    if (session && !session.revokedAt) await this.repo.revokeSession(session.id);
  }

  async memberships(userId: string): Promise<Membership[]> {
    return (await this.repo.listMemberships(userId)).map(toMembership);
  }

  private async issueTokens(user: UserRecord, deviceId: string): Promise<LoginResponse> {
    const refresh = this.tokens.newRefreshToken();
    await this.repo.createSession({
      id: randomUUID(),
      userId: user.id,
      deviceId,
      tokenHash: refresh.hash,
      expiresAt: refresh.expiresAt,
    });
    return {
      accessToken: await this.tokens.signAccessToken({
        userId: user.id,
        isPlatformAdmin: user.isPlatformAdmin,
      }),
      refreshToken: refresh.token,
      expiresIn: this.tokens.accessTtlSeconds,
      user: {
        id: user.id,
        fullName: user.fullName,
        phone: user.phone,
        isPlatformAdmin: user.isPlatformAdmin,
      },
      memberships: await this.memberships(user.id),
    };
  }
}

/** Quyền trả về cho client đã tính cả việc HTX tắt module. */
function toMembership(m: MembershipRecord): Membership {
  const permissions: Membership['permissions'] = {};
  for (const p of m.permissions) {
    const level = effectiveLevel(m.enabledModules.includes(p.module), p.level);
    if (level !== 'none') permissions[p.module] = level;
  }
  return { htxId: m.htxId, htxName: m.htxName, position: m.position, permissions };
}
