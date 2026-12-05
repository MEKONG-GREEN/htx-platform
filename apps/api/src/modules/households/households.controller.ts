import { Body, Controller, Get, Param, ParseUUIDPipe, Post, Query } from '@nestjs/common';
import {
  ApiBearerAuth,
  ApiBody,
  ApiCreatedResponse,
  ApiOkResponse,
  ApiQuery,
  ApiTags,
} from '@nestjs/swagger';
import {
  CreateHouseholdSchema,
  ListQuerySchema,
  type Household,
  type HouseholdList,
  type ListQuery,
} from '@htx/shared';
import type { z } from 'zod';
import { RequireModule } from '../../common/access/require-module.decorator.js';
import { CurrentHtx, CurrentUser } from '../../common/auth/current.decorators.js';
import type { AuthUser, HtxContext } from '../../common/auth/request-context.js';
import { Idempotent } from '../../common/idempotency/idempotent.decorator.js';
import { ref } from '../../common/openapi/schemas.js';
import { ZodPipe } from '../../common/validation/zod.pipe.js';
import { HouseholdsService } from './households.service.js';

/** Controller mỏng: nhận request, kiểm schema, gọi service. Không gọi Prisma ở đây. */
@ApiTags('households')
@ApiBearerAuth()
@Controller('households')
export class HouseholdsController {
  constructor(private readonly households: HouseholdsService) {}

  @Get()
  @RequireModule('household', 'view')
  @ApiQuery({ name: 'page', required: false, schema: { type: 'integer', minimum: 1, default: 1 } })
  @ApiQuery({
    name: 'pageSize',
    required: false,
    schema: { type: 'integer', maximum: 100, default: 20 },
  })
  @ApiQuery({ name: 'q', required: false, description: 'Tìm theo tên chủ hộ' })
  @ApiOkResponse({ schema: ref('HouseholdList') })
  list(
    @CurrentHtx() htx: HtxContext,
    @Query(new ZodPipe(ListQuerySchema)) query: ListQuery,
  ): Promise<HouseholdList> {
    return this.households.list(htx.htxId, query);
  }

  @Get(':id')
  @RequireModule('household', 'view')
  @ApiOkResponse({ schema: ref('Household') })
  get(
    @CurrentHtx() htx: HtxContext,
    @Param('id', new ParseUUIDPipe()) id: string,
  ): Promise<Household> {
    return this.households.get(htx.htxId, id);
  }

  @Post()
  @RequireModule('household', 'edit')
  @Idempotent()
  @ApiBody({ schema: ref('CreateHousehold') })
  @ApiCreatedResponse({ schema: ref('Household') })
  create(
    @CurrentHtx() htx: HtxContext,
    @CurrentUser() user: AuthUser,
    @Body(new ZodPipe(CreateHouseholdSchema)) body: z.output<typeof CreateHouseholdSchema>,
  ): Promise<Household> {
    return this.households.create(htx.htxId, user.userId, body);
  }
}
