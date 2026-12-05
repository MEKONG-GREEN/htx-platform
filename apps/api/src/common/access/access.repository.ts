import { Injectable } from '@nestjs/common';
import type { ModuleKey } from '@htx/shared';
import { PrismaService } from '../prisma/prisma.service.js';
import type { AccessFacts } from './access-policy.js';

@Injectable()
export class AccessRepository {
  constructor(private readonly prisma: PrismaService) {}

  async loadFacts(userId: string, htxId: string, module: ModuleKey): Promise<AccessFacts> {
    const [membership, htxModule] = await Promise.all([
      this.prisma.client.membership.findFirst({
        where: { userId, htxId, status: 'active', htx: { status: 'active' } },
        select: { permissions: { where: { module }, select: { level: true } } },
      }),
      this.prisma.client.htxModule.findUnique({
        where: { htxId_module: { htxId, module } },
        select: { enabled: true },
      }),
    ]);
    return {
      membership: membership ? { granted: membership.permissions[0]?.level } : null,
      moduleEnabled: htxModule?.enabled ?? false,
    };
  }
}
