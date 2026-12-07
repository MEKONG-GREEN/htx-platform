import {
  DEFAULT_PERMISSIONS_DATA,
  MODULES,
  PERMISSION_LEVELS,
  POSITIONS,
} from './generated/shared.js';

/**
 * Module, mức quyền, chức vụ và quyền mặc định khai báo trong data/shared.json, dùng chung với backend Go.
 * MODULES: 10 module nghiệp vụ một HTX có thể bật/tắt; thứ tự là thứ tự hiển thị trên Admin và app.
 * POSITIONS: chức vụ trong HTX; chọn chức vụ sẽ gợi ý sẵn quyền (DEFAULT_PERMISSIONS).
 */
export { MODULES, PERMISSION_LEVELS, POSITIONS };

export type ModuleKey = (typeof MODULES)[number];

/** Quyền của một người dùng trên một module. */
export type PermissionLevel = (typeof PERMISSION_LEVELS)[number];

export type Position = (typeof POSITIONS)[number];

const LEVEL_RANK: Record<PermissionLevel, number> = { none: 0, view: 1, edit: 2 };

/** `edit` bao gồm `view`. */
export function satisfiesLevel(granted: PermissionLevel, required: PermissionLevel): boolean {
  return LEVEL_RANK[granted] >= LEVEL_RANK[required];
}

/**
 * Quyền thực tế = quyền được cấp, nhưng về `none` nếu HTX đã tắt module.
 * Tắt module thì người dùng mất quyền ngay, không cần sửa từng người.
 */
export function effectiveLevel(
  moduleEnabled: boolean,
  granted: PermissionLevel | undefined,
): PermissionLevel {
  if (!moduleEnabled) return 'none';
  return granted ?? 'none';
}

export type PermissionMap = Partial<Record<ModuleKey, PermissionLevel>>;

export const DEFAULT_PERMISSIONS: Record<Position, PermissionMap> = DEFAULT_PERMISSIONS_DATA;
