import { decideAccess } from './access-policy.js';

describe('decideAccess', () => {
  it('rejects users who are not members of the HTX', () => {
    expect(decideAccess({ membership: null, moduleEnabled: true }, 'view')).toEqual({
      ok: false,
      code: 'FORBIDDEN',
    });
  });

  it('rejects when the HTX has the module turned off, even for edit permission', () => {
    expect(decideAccess({ membership: { granted: 'edit' }, moduleEnabled: false }, 'view')).toEqual(
      { ok: false, code: 'MODULE_DISABLED' },
    );
  });

  it('view permission cannot write', () => {
    expect(decideAccess({ membership: { granted: 'view' }, moduleEnabled: true }, 'edit')).toEqual({
      ok: false,
      code: 'FORBIDDEN',
    });
  });

  it('edit permission can read and write', () => {
    const facts = { membership: { granted: 'edit' as const }, moduleEnabled: true };
    expect(decideAccess(facts, 'view')).toEqual({ ok: true, level: 'edit' });
    expect(decideAccess(facts, 'edit')).toEqual({ ok: true, level: 'edit' });
  });

  it('no permission row means no access', () => {
    expect(
      decideAccess({ membership: { granted: undefined }, moduleEnabled: true }, 'view'),
    ).toEqual({ ok: false, code: 'FORBIDDEN' });
  });
});
