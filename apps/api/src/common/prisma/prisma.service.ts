import { Injectable, type OnModuleDestroy } from '@nestjs/common';
import { createPrismaClient, type PrismaClient } from '@htx/db';
import { loadEnv } from '../../config/env.js';

/**
 * Giữ một Prisma client cho cả app. Chỉ repository được dùng service này;
 * ESLint chặn controller import nó.
 */
@Injectable()
export class PrismaService implements OnModuleDestroy {
  readonly client: PrismaClient = createPrismaClient(loadEnv().API_DATABASE_URL);

  async onModuleDestroy(): Promise<void> {
    await this.client.$disconnect();
  }
}
