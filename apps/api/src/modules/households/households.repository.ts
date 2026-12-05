import { Injectable } from '@nestjs/common';
import type { CreateHousehold, Household, ListQuery } from '@htx/shared';
import { PrismaService } from '../../common/prisma/prisma.service.js';

type HouseholdRow = {
  id: string;
  htxId: string;
  code: string;
  headName: string;
  phone: string | null;
  address: string | null;
  landAreaHa: { toString(): string };
  createdAt: Date;
};

const toDto = (h: HouseholdRow): Household => ({
  id: h.id,
  htxId: h.htxId,
  code: h.code,
  headName: h.headName,
  phone: h.phone,
  address: h.address,
  landAreaHa: h.landAreaHa.toString(),
  createdAt: h.createdAt.toISOString(),
});

/**
 * Mẫu repository cho mọi module: tham số đầu tiên luôn là htxId và mọi truy vấn đều lọc theo nó.
 * Không có hàm nào đọc/ghi nông hộ mà không cần htxId.
 */
@Injectable()
export class HouseholdsRepository {
  constructor(private readonly prisma: PrismaService) {}

  async list(htxId: string, q: ListQuery): Promise<{ items: Household[]; total: number }> {
    const where = {
      htxId,
      status: 'active' as const,
      ...(q.q ? { headName: { contains: q.q, mode: 'insensitive' as const } } : {}),
    };
    const [rows, total] = await Promise.all([
      this.prisma.client.household.findMany({
        where,
        orderBy: { code: 'asc' },
        skip: (q.page - 1) * q.pageSize,
        take: q.pageSize,
      }),
      this.prisma.client.household.count({ where }),
    ]);
    return { items: rows.map(toDto), total };
  }

  async findById(htxId: string, id: string): Promise<Household | null> {
    const row = await this.prisma.client.household.findFirst({ where: { htxId, id } });
    return row ? toDto(row) : null;
  }

  async existsCode(htxId: string, code: string): Promise<boolean> {
    return (await this.prisma.client.household.count({ where: { htxId, code } })) > 0;
  }

  /** Tạo nông hộ và ghi audit_log trong cùng một transaction. */
  async create(
    htxId: string,
    userId: string,
    input: Omit<CreateHousehold, 'phone'> & { phone?: string | undefined },
  ): Promise<Household> {
    return this.prisma.client.$transaction(async (tx) => {
      const row = await tx.household.create({
        data: {
          id: input.id,
          htxId,
          code: input.code,
          headName: input.headName,
          phone: input.phone ?? null,
          address: input.address ?? null,
          landAreaHa: input.landAreaHa,
        },
      });
      const dto = toDto(row);
      await tx.auditLog.create({
        data: {
          htxId,
          userId,
          action: 'create',
          entity: 'household',
          entityId: row.id,
          after: dto,
        },
      });
      return dto;
    });
  }
}
