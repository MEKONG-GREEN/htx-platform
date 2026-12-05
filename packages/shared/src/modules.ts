/**
 * 10 module nghiệp vụ một HTX có thể bật/tắt (màn "Hợp tác xã" của Admin).
 * Thứ tự ở đây là thứ tự hiển thị trên Admin và app.
 */
export const MODULES = [
  'plan',
  'diary',
  'household',
  'inventory',
  'service',
  'sales',
  'qr',
  'task',
  'linking',
  'report',
] as const;

export type ModuleKey = (typeof MODULES)[number];

/** Quyền của một người dùng trên một module. */
export const PERMISSION_LEVELS = ['none', 'view', 'edit'] as const;
export type PermissionLevel = (typeof PERMISSION_LEVELS)[number];

/** Chức vụ trong HTX; chọn chức vụ sẽ gợi ý sẵn quyền (DEFAULT_PERMISSIONS). */
export const POSITIONS = ['director', 'technician', 'accountant', 'storekeeper', 'member'] as const;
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

export const DEFAULT_PERMISSIONS: Record<Position, PermissionMap> = {
  director: Object.fromEntries(MODULES.map((m) => [m, 'edit'])) as PermissionMap,
  technician: { plan: 'edit', diary: 'edit', task: 'edit', household: 'view', inventory: 'view' },
  accountant: { inventory: 'edit', service: 'edit', sales: 'edit', report: 'view' },
  storekeeper: { inventory: 'edit', diary: 'view' },
  member: { diary: 'edit', plan: 'view', task: 'view' },
};
