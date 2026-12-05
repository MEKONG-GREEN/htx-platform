import { AppError } from '../../common/errors/app-error.js';
import type { HouseholdsRepository } from './households.repository.js';
import { HouseholdsService } from './households.service.js';

const HTX = '0b5e1f7a-3c2d-4e8f-9a10-000000000001';

function setup() {
  const repo = {
    existsCode: vi.fn().mockResolvedValue(false),
    create: vi.fn().mockImplementation((_h: string, _u: string, input: object) => ({ ...input })),
    findById: vi.fn().mockResolvedValue(null),
  };
  return { repo, service: new HouseholdsService(repo as unknown as HouseholdsRepository) };
}

describe('HouseholdsService', () => {
  const input = {
    id: '3c4d5e6f-0000-4000-8000-0000000000aa',
    code: 'CT-009',
    headName: 'Nguyễn Văn Chín',
    landAreaHa: '1.5',
  };

  it('rejects a duplicate household code inside the same HTX', async () => {
    const { service, repo } = setup();
    repo.existsCode.mockResolvedValue(true);
    await expect(service.create(HTX, 'u1', input)).rejects.toMatchObject({ code: 'CONFLICT' });
    expect(repo.create).not.toHaveBeenCalled();
  });

  it('always passes the current HTX to the repository', async () => {
    const { service, repo } = setup();
    await service.create(HTX, 'u1', input);
    expect(repo.existsCode).toHaveBeenCalledWith(HTX, 'CT-009');
    expect(repo.create).toHaveBeenCalledWith(HTX, 'u1', input);
  });

  it('returns NOT_FOUND for a household outside the HTX', async () => {
    const { service } = setup();
    await expect(service.get(HTX, input.id)).rejects.toBeInstanceOf(AppError);
  });
});
