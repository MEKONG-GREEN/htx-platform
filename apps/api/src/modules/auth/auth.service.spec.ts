import { AppError } from '../../common/errors/app-error.js';
import type { TokenService } from '../../common/auth/token.service.js';
import type { AuthRepository, UserRecord } from './auth.repository.js';
import { AuthService, LOCK_MINUTES } from './auth.service.js';
import type { PasswordHasher } from './password-hasher.js';

const NOW = new Date('2026-12-01T02:00:00Z');

function setup(user: Partial<UserRecord> = {}, passwordOk = false) {
  const record: UserRecord = {
    id: 'u1',
    fullName: 'Phan Văn Lộc',
    phone: '0939117871',
    passwordHash: 'hash',
    isPlatformAdmin: false,
    active: true,
    failedLoginCount: 0,
    lockedUntil: null,
    ...user,
  };
  const repo = {
    findUserByPhone: vi.fn().mockResolvedValue(record),
    recordFailedLogin: vi.fn().mockResolvedValue(undefined),
    resetFailedLogins: vi.fn().mockResolvedValue(undefined),
    createSession: vi.fn().mockResolvedValue(undefined),
    listMemberships: vi.fn().mockResolvedValue([]),
  };
  const tokens = {
    accessTtlSeconds: 900,
    signAccessToken: vi.fn().mockResolvedValue('access'),
    newRefreshToken: () => ({ token: 'refresh', hash: 'h', expiresAt: NOW }),
  };
  const hasher = { verify: vi.fn().mockResolvedValue(passwordOk) };
  const service = new AuthService(
    repo as unknown as AuthRepository,
    tokens as unknown as TokenService,
    hasher as unknown as PasswordHasher,
  );
  return { service, repo };
}

async function codeOf(p: Promise<unknown>): Promise<string> {
  try {
    await p;
    return 'OK';
  } catch (e) {
    return e instanceof AppError ? e.code : 'UNKNOWN';
  }
}

describe('AuthService.login', () => {
  const input = { phone: '0939117871', password: 'sai' };

  it('counts a wrong password without locking before the 5th attempt', async () => {
    const { service, repo } = setup({ failedLoginCount: 3 });
    expect(await codeOf(service.login(input, NOW))).toBe('INVALID_CREDENTIALS');
    expect(repo.recordFailedLogin).toHaveBeenCalledWith('u1', 4, null);
  });

  it('locks the account for 15 minutes on the 5th wrong password', async () => {
    const { service, repo } = setup({ failedLoginCount: 4 });
    expect(await codeOf(service.login(input, NOW))).toBe('ACCOUNT_LOCKED');
    expect(repo.recordFailedLogin).toHaveBeenCalledWith(
      'u1',
      0,
      new Date(NOW.getTime() + LOCK_MINUTES * 60_000),
    );
  });

  it('refuses a locked account even with the right password', async () => {
    const { service } = setup({ lockedUntil: new Date(NOW.getTime() + 60_000) }, true);
    expect(await codeOf(service.login(input, NOW))).toBe('ACCOUNT_LOCKED');
  });

  it('gives the same error for unknown phone and wrong password', async () => {
    const { service, repo } = setup();
    repo.findUserByPhone.mockResolvedValue(null);
    expect(await codeOf(service.login(input, NOW))).toBe('INVALID_CREDENTIALS');
  });

  it('resets the failure counter after a successful login', async () => {
    const { service, repo } = setup({ failedLoginCount: 2 }, true);
    const res = await service.login(input, NOW);
    expect(res.accessToken).toBe('access');
    expect(repo.resetFailedLogins).toHaveBeenCalledWith('u1');
  });
});
