import { Injectable } from '@nestjs/common';
import type { ModuleKey, PermissionLevel, Position } from '@htx/shared';
import { PrismaService } from '../../common/prisma/prisma.service.js';

export interface UserRecord {
  id: string;
  fullName: string;
  phone: string;
  passwordHash: string;
  isPlatformAdmin: boolean;
  active: boolean;
  failedLoginCount: number;
  lockedUntil: Date | null;
}

export interface MembershipRecord {
  htxId: string;
  htxName: string;
  position: Position;
  enabledModules: ModuleKey[];
  permissions: { module: ModuleKey; level: PermissionLevel }[];
}

export interface SessionRecord {
  id: string;
  userId: string;
  deviceId: string;
  expiresAt: Date;
  revokedAt: Date | null;
}

/**
 * Bảng user, membership, refresh_session không thuộc riêng HTX nào nên không lọc htx_id;
 * mọi truy vấn vẫn đi qua repository như các module khác.
 */
@Injectable()
export class AuthRepository {
  constructor(private readonly prisma: PrismaService) {}

  async findUserByPhone(phone: string): Promise<UserRecord | null> {
    const u = await this.prisma.client.user.findUnique({ where: { phone } });
    return u && { ...u, active: u.status === 'active' };
  }

  async findUserById(id: string): Promise<UserRecord | null> {
    const u = await this.prisma.client.user.findUnique({ where: { id } });
    return u && { ...u, active: u.status === 'active' };
  }

  async recordFailedLogin(userId: string, failedLoginCount: number, lockedUntil: Date | null) {
    await this.prisma.client.user.update({
      where: { id: userId },
      data: { failedLoginCount, lockedUntil },
    });
  }

  async resetFailedLogins(userId: string) {
    await this.prisma.client.user.update({
      where: { id: userId },
      data: { failedLoginCount: 0, lockedUntil: null },
    });
  }

  async listMemberships(userId: string): Promise<MembershipRecord[]> {
    const rows = await this.prisma.client.membership.findMany({
      where: { userId, status: 'active', htx: { status: 'active' } },
      include: {
        htx: { select: { name: true, modules: { where: { enabled: true } } } },
        permissions: true,
      },
      orderBy: { createdAt: 'asc' },
    });
    return rows.map((m) => ({
      htxId: m.htxId,
      htxName: m.htx.name,
      position: m.position,
      enabledModules: m.htx.modules.map((x) => x.module),
      permissions: m.permissions.map((p) => ({ module: p.module, level: p.level })),
    }));
  }

  async createSession(s: {
    id: string;
    userId: string;
    deviceId: string;
    tokenHash: string;
    expiresAt: Date;
  }) {
    await this.prisma.client.refreshSession.create({ data: s });
  }

  async findSessionByHash(tokenHash: string): Promise<SessionRecord | null> {
    return this.prisma.client.refreshSession.findUnique({
      where: { tokenHash },
      select: { id: true, userId: true, deviceId: true, expiresAt: true, revokedAt: true },
    });
  }

  async revokeSession(id: string) {
    await this.prisma.client.refreshSession.update({
      where: { id },
      data: { revokedAt: new Date() },
    });
  }

  async revokeDeviceSessions(userId: string, deviceId: string) {
    await this.prisma.client.refreshSession.updateMany({
      where: { userId, deviceId, revokedAt: null },
      data: { revokedAt: new Date() },
    });
  }
}
