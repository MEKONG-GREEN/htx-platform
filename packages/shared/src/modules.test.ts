import { describe, expect, it } from 'vitest';
import {
  DEFAULT_PERMISSIONS,
  effectiveLevel,
  MODULES,
  POSITIONS,
  ROLES,
  satisfiesLevel,
} from './modules.js';
import { vi as strings } from './i18n/vi.js';

describe('permissions', () => {
  it('edit implies view, view does not imply edit', () => {
    expect(satisfiesLevel('edit', 'view')).toBe(true);
    expect(satisfiesLevel('view', 'edit')).toBe(false);
    expect(satisfiesLevel('none', 'view')).toBe(false);
  });

  it('a disabled module removes the granted permission', () => {
    expect(effectiveLevel(false, 'edit')).toBe('none');
    expect(effectiveLevel(true, 'edit')).toBe('edit');
    expect(effectiveLevel(true, undefined)).toBe('none');
  });

  it('has 10 modules and positions only suggest permissions on known modules', () => {
    expect(MODULES).toHaveLength(10);
    for (const perms of Object.values(DEFAULT_PERMISSIONS)) {
      for (const m of Object.keys(perms)) expect(MODULES).toContain(m);
    }
    expect(DEFAULT_PERMISSIONS.other).toEqual({});
  });

  it('every role and position has a Vietnamese label', () => {
    for (const r of ROLES) expect(strings.role[r]).toBeTruthy();
    for (const p of POSITIONS) expect(strings.position[p]).toBeTruthy();
  });

  it('every module has a Vietnamese label', () => {
    for (const m of MODULES) expect(strings.module[m]).toBeTruthy();
  });
});
