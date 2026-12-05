import { createHash, randomBytes } from 'node:crypto';
import { Injectable } from '@nestjs/common';
import { SignJWT, jwtVerify } from 'jose';
import { loadEnv } from '../../config/env.js';
import { AppError } from '../errors/app-error.js';
import type { AuthUser } from './request-context.js';

@Injectable()
export class TokenService {
  private readonly env = loadEnv();
  private readonly key = new TextEncoder().encode(this.env.API_JWT_SECRET);

  get accessTtlSeconds(): number {
    return this.env.API_ACCESS_TOKEN_TTL_SECONDS;
  }

  async signAccessToken(user: AuthUser): Promise<string> {
    return new SignJWT({ adm: user.isPlatformAdmin })
      .setProtectedHeader({ alg: 'HS256' })
      .setSubject(user.userId)
      .setIssuedAt()
      .setExpirationTime(`${this.env.API_ACCESS_TOKEN_TTL_SECONDS}s`)
      .sign(this.key);
  }

  async verifyAccessToken(token: string): Promise<AuthUser> {
    try {
      const { payload } = await jwtVerify(token, this.key, { algorithms: ['HS256'] });
      if (!payload.sub) throw new Error('missing sub');
      return { userId: payload.sub, isPlatformAdmin: payload['adm'] === true };
    } catch {
      throw new AppError('UNAUTHENTICATED');
    }
  }

  /** Refresh token ngẫu nhiên; DB chỉ lưu hash. */
  newRefreshToken(): { token: string; hash: string; expiresAt: Date } {
    const token = randomBytes(32).toString('base64url');
    const expiresAt = new Date(Date.now() + this.env.API_REFRESH_TOKEN_TTL_DAYS * 86_400_000);
    return { token, hash: TokenService.hash(token), expiresAt };
  }

  static hash(token: string): string {
    return createHash('sha256').update(token).digest('hex');
  }
}
