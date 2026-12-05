import { effectiveLevel, satisfiesLevel, type ErrorCode, type PermissionLevel } from '@htx/shared';

export interface AccessFacts {
  /** null: người dùng không thuộc HTX này (hoặc membership đã ngừng). */
  membership: { granted: PermissionLevel | undefined } | null;
  moduleEnabled: boolean;
}

export type AccessDecision = { ok: true; level: PermissionLevel } | { ok: false; code: ErrorCode };

/**
 * 3 lớp kiểm tra: người dùng thuộc HTX → HTX bật module → quyền Xem/Nhập đủ mức.
 * Hàm thuần, không đụng DB, để test đủ mọi trường hợp.
 */
export function decideAccess(facts: AccessFacts, required: PermissionLevel): AccessDecision {
  if (!facts.membership) return { ok: false, code: 'FORBIDDEN' };
  if (!facts.moduleEnabled) return { ok: false, code: 'MODULE_DISABLED' };
  const level = effectiveLevel(true, facts.membership.granted);
  if (!satisfiesLevel(level, required)) return { ok: false, code: 'FORBIDDEN' };
  return { ok: true, level };
}
