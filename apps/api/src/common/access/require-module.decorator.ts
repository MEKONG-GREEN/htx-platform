import { applyDecorators, SetMetadata } from '@nestjs/common';
import { ApiHeader } from '@nestjs/swagger';
import type { ModuleKey, PermissionLevel } from '@htx/shared';

export const REQUIRE_MODULE = 'requireModule';

export interface ModuleRequirement {
  module: ModuleKey;
  level: PermissionLevel;
}

/**
 * Bắt buộc trên mọi endpoint nghiệp vụ. Request phải gửi header X-Htx-Id;
 * guard kiểm người dùng thuộc HTX, HTX bật module, quyền đủ mức.
 * Endpoint ghi dùng level 'edit'.
 */
export const RequireModule = (module: ModuleKey, level: PermissionLevel) =>
  applyDecorators(
    SetMetadata(REQUIRE_MODULE, { module, level } satisfies ModuleRequirement),
    ApiHeader({ name: 'X-Htx-Id', required: true, description: 'Id HTX đang làm việc' }),
  );
