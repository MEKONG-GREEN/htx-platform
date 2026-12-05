import { Injectable } from '@nestjs/common';
import { PrismaService } from '../prisma/prisma.service.js';

export interface StoredResponse {
  statusCode: number;
  body: unknown;
}

@Injectable()
export class IdempotencyRepository {
  constructor(private readonly prisma: PrismaService) {}

  async find(key: string, userId: string): Promise<StoredResponse | null> {
    const row = await this.prisma.client.idempotencyRecord.findUnique({ where: { key } });
    if (!row || row.userId !== userId) return null;
    return { statusCode: row.statusCode, body: row.responseBody };
  }

  async save(
    key: string,
    userId: string,
    method: string,
    path: string,
    res: StoredResponse,
  ): Promise<void> {
    await this.prisma.client.idempotencyRecord.upsert({
      where: { key },
      update: {},
      create: {
        key,
        userId,
        method,
        path,
        statusCode: res.statusCode,
        responseBody: JSON.parse(JSON.stringify(res.body ?? null)),
      },
    });
  }
}
