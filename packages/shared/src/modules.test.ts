import { describe, expect, it } from 'vitest';
import { DEFAULT_PERMISSIONS, effectiveLevel, MODULES, satisfiesLevel } from './modules.js';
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

  it('director gets edit on all 10 modules', () => {
    expect(MODULES).toHaveLength(10);
    for (const m of MODULES) expect(DEFAULT_PERMISSIONS.director[m]).toBe('edit');
  });

  it('every module has a Vietnamese label', () => {
    for (const m of MODULES) expect(strings.module[m]).toBeTruthy();
  });
});
