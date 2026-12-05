import { Injectable } from '@nestjs/common';
import type { CreateHouseholdSchema, Household, HouseholdList, ListQuery } from '@htx/shared';
import type { z } from 'zod';
import { AppError } from '../../common/errors/app-error.js';
import { HouseholdsRepository } from './households.repository.js';

@Injectable()
export class HouseholdsService {
  constructor(private readonly repo: HouseholdsRepository) {}

  async list(htxId: string, query: ListQuery): Promise<HouseholdList> {
    const { items, total } = await this.repo.list(htxId, query);
    return { items, total, page: query.page, pageSize: query.pageSize };
  }

  async get(htxId: string, id: string): Promise<Household> {
    const found = await this.repo.findById(htxId, id);
    // Nông hộ của HTX khác trả NOT_FOUND, không tiết lộ là có tồn tại.
    if (!found) throw new AppError('NOT_FOUND');
    return found;
  }

  async create(
    htxId: string,
    userId: string,
    input: z.output<typeof CreateHouseholdSchema>,
  ): Promise<Household> {
    if (await this.repo.existsCode(htxId, input.code)) {
      throw new AppError('CONFLICT', { field: 'code' }, `Mã hộ ${input.code} đã có trong HTX`);
    }
    return this.repo.create(htxId, userId, input);
  }
}
