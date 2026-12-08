import type { Account } from '@htx/api-client';
import { MODULES, formatDateTime, vi } from '@htx/shared';
import { Badge, type Tone } from '@/components/admin/ui';

const t = vi.account;

export function statusBadge(a: Account) {
  return (
    <Badge tone={a.status === 'active' ? 'ok' : 'neu'}>
      {a.status === 'active' ? t.active : t.locked}
    </Badge>
  );
}

export function roleText(a: Account): string {
  const pos = a.role === 'staff' && a.position ? ` · ${vi.position[a.position]}` : '';
  return t.role[a.role] + pos;
}

/** Module được dùng: Quản lý HTX là mọi module đã bật; Cán bộ HTX theo quyền thực tế. */
export function modulesText(a: Account): string {
  if (a.role === 'manager') return t.allModules;
  return MODULES.filter((m) => a.effectivePermissions[m])
    .map((m) => `${vi.module[m]} (${vi.permission[a.effectivePermissions[m] ?? 'none']})`)
    .join(', ');
}

export function activationBadge(a: Account) {
  if (!a.activation) return undefined;
  const tone: Tone = a.activationEmailFailed ? 'err' : 'info';
  return (
    <Badge tone={tone}>
      {a.activationEmailFailed ? t.emailFailed : t.activation[a.activation]}
    </Badge>
  );
}

export function lastLogin(a: Account): string {
  return a.lastLoginAt ? formatDateTime(a.lastLoginAt) : t.never;
}
