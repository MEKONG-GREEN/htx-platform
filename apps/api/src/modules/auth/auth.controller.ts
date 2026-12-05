import { Body, Controller, Get, HttpCode, Post } from '@nestjs/common';
import { ApiBearerAuth, ApiBody, ApiOkResponse, ApiTags } from '@nestjs/swagger';
import {
  LoginRequestSchema,
  RefreshRequestSchema,
  type LoginResponse,
  type Membership,
  type RefreshRequest,
} from '@htx/shared';
import type { z } from 'zod';
import { CurrentUser } from '../../common/auth/current.decorators.js';
import { Public } from '../../common/auth/public.decorator.js';
import type { AuthUser } from '../../common/auth/request-context.js';
import { ref } from '../../common/openapi/schemas.js';
import { ZodPipe } from '../../common/validation/zod.pipe.js';
import { AuthService } from './auth.service.js';

@ApiTags('auth')
@Controller('auth')
export class AuthController {
  constructor(private readonly auth: AuthService) {}

  @Public()
  @Post('login')
  @HttpCode(200)
  @ApiBody({ schema: ref('LoginRequest') })
  @ApiOkResponse({ schema: ref('LoginResponse') })
  login(
    @Body(new ZodPipe(LoginRequestSchema)) body: z.output<typeof LoginRequestSchema>,
  ): Promise<LoginResponse> {
    return this.auth.login(body);
  }

  @Public()
  @Post('refresh')
  @HttpCode(200)
  @ApiBody({ schema: ref('RefreshRequest') })
  @ApiOkResponse({ schema: ref('LoginResponse') })
  refresh(@Body(new ZodPipe(RefreshRequestSchema)) body: RefreshRequest): Promise<LoginResponse> {
    return this.auth.refresh(body.refreshToken);
  }

  @Post('logout')
  @HttpCode(204)
  @ApiBearerAuth()
  @ApiBody({ schema: ref('RefreshRequest') })
  logout(@Body(new ZodPipe(RefreshRequestSchema)) body: RefreshRequest): Promise<void> {
    return this.auth.logout(body.refreshToken);
  }

  @Get('memberships')
  @ApiBearerAuth()
  @ApiOkResponse({ schema: { type: 'array', items: ref('Membership') } })
  memberships(@CurrentUser() user: AuthUser): Promise<Membership[]> {
    return this.auth.memberships(user.userId);
  }
}
