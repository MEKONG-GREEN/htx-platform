import type { Request } from 'express';
import type { PermissionLevel } from '@htx/shared';

export interface AuthUser {
  userId: string;
  isPlatformAdmin: boolean;
}

/** HTX đang làm việc (header X-Htx-Id) và quyền của người dùng trên module của endpoint. */
export interface HtxContext {
  htxId: string;
  level: PermissionLevel;
}

export interface AppRequest extends Request {
  user?: AuthUser;
  htx?: HtxContext;
}

export const HTX_HEADER = 'x-htx-id';
