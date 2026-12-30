import type {
  CollectionTicket,
  DiaryStep,
  EditedByOther,
  HarvestBatch,
  HarvestOverview,
  PlanSummary,
  WeighBatch,
} from '@htx/api-client';
import { vi } from '@htx/shared';
import { describe, expect, it } from 'vitest';
import { savedConflict } from './conflict';
import { NO_NAMES } from './pending';
import type { Change } from './pendingOps';
import {
  batchRecord,
  compareFields,
  editTarget,
  isEditable,
  mineAction,
  mineFields,
  mineReason,
  openTarget,
  reviewChange,
  reviewTitle,
  sampleRecord,
  serverByText,
  serverFields,
  type ReviewItem,
  type ServerRecord,
} from './review';

const conflict = (over: Partial<EditedByOther> = {}): EditedByOther => ({
  entity: 'diary_step',
  entityId: 's1',
  updatedAt: '2026-12-20T04:00:00Z',
  updatedByName: 'Lê Thị Hoa',
  deleted: false,
  ...over,
});

const item = (
  method: ReviewItem['method'],
  path: string,
  body: unknown,
  c: Partial<EditedByOther> = {},
): ReviewItem => ({
  id: 'op1',
  method,
  path,
  body: JSON.stringify(body),
  createdAt: '2026-12-20T01:00:00Z',
  conflict: conflict(c),
});

function changeOf(i: ReviewItem): Change {
  const c = reviewChange(i);
  if (!c) throw new Error('không đọc được thao tác');
  return c;
}

const work = { areaHa: '1.50', materials: [], machines: [], deviation: false };
const plan = (over: Partial<PlanSummary> = {}) =>
  ({ id: 'p1', status: 'active', yieldUnit: 'ton', ...over }) as PlanSummary;
const step = (over: Partial<DiaryStep> = {}): DiaryStep =>
  ({
    id: 's1',
    status: 'confirmed',
    doneOn: '2026-12-20',
    areaHa: '1.5',
    materials: [],
    machines: [],
    deviation: false,
    isHarvest: false,
    ...over,
  }) as DiaryStep;
const stepRecord = (s: DiaryStep, p = plan()): ServerRecord => ({
  kind: 'step',
  detail: { plan: p, step: s, photos: [] },
});
const batch = (over: Partial<HarvestBatch> = {}): HarvestBatch =>
  ({
    id: 'h1',
    harvestedOn: '2026-12-20',
    quantity: '12',
    unit: 'ton',
    machines: [],
    ...over,
  }) as HarvestBatch;

const NAMES = {
  materials: [
    { id: 'm1', name: 'Urê', unit: 'kg' },
    { id: 'm2', name: 'DAP', unit: 'kg' },
  ],
  machines: [],
};
const confirmS1 = item(
  'POST',
  '/v1/diary/confirmations',
  { doneOn: '2026-12-19', items: [{ stepId: 's1', ...work }] },
  { stepNo: 6 },
);
const EDITOR = { write: true, manager: false };

describe('so sánh hai bản', () => {
  it('bước nhật ký: chỉ ô khác nhau mới báo, số cùng giá trị khác cách viết coi là giống', () => {
    const rows = compareFields(
      mineFields(changeOf(confirmS1), { names: NO_NAMES }),
      serverFields(stepRecord(step({ note: 'Đổi thuốc', deviation: true }))) ?? [],
    );
    expect(rows.filter((r) => r.differs)).toEqual([
      { label: vi.diary.doneOn, mine: '19/12/2026', server: '20/12/2026', differs: true },
      {
        label: vi.diary.compare,
        mine: vi.diary.sameProcess,
        server: vi.diary.changed,
        differs: true,
      },
      { label: vi.diary.note, mine: vi.review.none, server: 'Đổi thuốc', differs: true },
    ]);
    expect(rows.find((r) => r.label === vi.diary.kvArea)?.differs).toBe(false);
  });

  it('vật tư khác thứ tự không bị báo khác', () => {
    const edit = item('PUT', '/v1/diary/steps/s1', {
      ...work,
      doneOn: '2026-12-20',
      reason: 'Ghi nhầm',
      materials: [
        { materialId: 'm1', qty: '50' },
        { materialId: 'm2', qty: '20' },
      ],
    });
    const server = step({
      materials: [
        { materialId: 'm2', qty: '20', materialName: 'DAP', unit: 'kg' },
        { materialId: 'm1', qty: '50', materialName: 'Urê', unit: 'kg' },
      ],
    });
    const mine = mineFields(changeOf(edit), { names: NAMES });
    const rows = compareFields(mine, serverFields(stepRecord(server)) ?? []);
    expect(rows.some((r) => r.differs)).toBe(false);
    expect(mineReason(edit)).toBe('Ghi nhầm');
  });

  it('danh mục trên máy thiếu vật tư: lấy tên từ bản máy chủ, không báo khác nhầm', () => {
    const used = { materialId: 'm1', qty: '50' };
    const edit = item('PUT', '/v1/diary/steps/s1', {
      ...work,
      doneOn: '2026-12-20',
      materials: [used],
    });
    const materials = [{ ...used, qty: '50.0', materialName: 'Urê', unit: 'kg' }];
    const mine = mineFields(changeOf(edit), { names: NO_NAMES, materials });
    const rows = compareFields(mine, serverFields(stepRecord(step({ materials }))) ?? []);
    expect(rows.some((r) => r.differs)).toBe(false);
  });

  it('máy khác nguồn hoặc khối lượng thì báo khác, tên máy lấy từ bản máy chủ', () => {
    const used = {
      machineTypeId: 'x1',
      machineCount: 1,
      source: 'own' as const,
      workload: '2',
    };
    const known = { ...used, machineTypeName: 'Máy gặt', workUnit: 'ha' as const };
    const edit = item('PUT', '/v1/harvests/h1', {
      harvestedOn: '2026-12-20',
      quantity: '12',
      machines: [{ ...used, source: 'rented' }],
    });
    const record = batchRecord(
      { plan: plan(), items: [batch({ machines: [known] })] } as never,
      'h1',
    );
    const rows = compareFields(
      mineFields(changeOf(edit), { names: NO_NAMES, unit: 'ton', machines: [known] }),
      serverFields(record) ?? [],
    );
    const differs = rows.filter((r) => r.differs);
    expect(differs.map((r) => r.label)).toEqual([vi.harvest.machines]);
    expect(differs[0]?.mine).toContain('Máy gặt');
  });

  it('bước thu gom: ngày và số cuộn nhập kho', () => {
    const receive = item('POST', '/v1/sales/collections/t1/steps/6', {
      doneOn: '2026-12-20',
      receivedRolls: 590,
    });
    const ticket = {
      steps: [{ no: 6, done: true, doneOn: '2026-12-20' }],
      receivedRolls: 600,
    } as CollectionTicket;
    const rows = compareFields(
      mineFields(changeOf(receive), { names: NO_NAMES }),
      serverFields({ kind: 'ticket', ticket, no: 6 }) ?? [],
    );
    expect(rows.filter((r) => r.differs)).toMatchObject([{ mine: '590', server: '600' }]);
    // Bước khác không mang số cuộn, kể cả khi phiếu đã nhập kho.
    expect(serverFields({ kind: 'ticket', ticket, no: 1 })).toEqual([]);
  });

  it('cuộn cân: tìm theo số cuộn trong lô', () => {
    const b = {
      id: 'b1',
      samples: [{ id: 'x', rollNo: 5, weightKg: '20', tight: true }],
    } as unknown as WeighBatch;
    const mine = item('POST', '/v1/sales/weigh-batches/b1/samples', {
      id: 'a',
      rollNo: 5,
      weightKg: '14',
      tight: true,
    });
    const rows = compareFields(
      mineFields(changeOf(mine), { names: NO_NAMES }),
      serverFields(sampleRecord(b, 5)) ?? [],
    );
    expect(rows.map((r) => r.differs)).toEqual([true, false]);
    expect(sampleRecord(b, 9)).toEqual({ kind: 'gone' });
  });

  it('đợt đã xóa, bước đã bị bỏ xác nhận: không có bản để so', () => {
    const o = { plan: plan(), items: [batch()] } as unknown as HarvestOverview;
    expect(serverFields(batchRecord(o, 'khac'))).toBeNull();
    expect(serverFields(stepRecord(step({ status: 'pending' })))).toBeNull();
  });
});

describe('đọc thao tác', () => {
  it('tiêu đề, người ghi', () => {
    expect(reviewTitle(confirmS1)).toBe('Nhật ký: xác nhận bước 6');
    expect(reviewTitle(item('POST', '/v1/harvests/h1/delete', {}))).toBe('Sản lượng: xóa đợt thu');
    expect(serverByText(confirmS1.conflict)).toBe('Lê Thị Hoa ghi lúc 11:00 20/12/2026');
    expect(serverByText(conflict({ deleted: true }))).toContain('đã xóa');
  });

  it('bỏ xác nhận, xóa: báo việc đã chọn, không có ô nào', () => {
    const undo = changeOf(item('POST', '/v1/diary/steps/s1/unconfirm', {}));
    expect(mineAction(undo)).toBe(vi.review.undo);
    expect(mineFields(undo, { names: NO_NAMES })).toEqual([]);
    expect(mineAction(changeOf(confirmS1))).toBeNull();
  });

  it('app bản cũ xác nhận nhiều bước một lần: chọn đúng bước máy chủ báo', () => {
    const many = item(
      'POST',
      '/v1/diary/confirmations',
      { doneOn: '2026-12-19', items: ['s0', 's1', 's2'].map((stepId) => ({ stepId, ...work })) },
      { stepNo: 6 },
    );
    expect(changeOf(many)).toMatchObject({ stepId: 's1' });
  });

  it('chi tiết xung đột lưu trên máy hỏng thì coi như lỗi thường', () => {
    expect(savedConflict(JSON.stringify(conflict()))).toEqual(conflict());
    expect([null, '{', 'null', '{"entity":"la"}'].map(savedConflict)).toEqual(Array(4).fill(null));
  });
});

describe('màn sửa lại', () => {
  it('bước đã xác nhận mở màn sửa, bước đã bị bỏ xác nhận mở màn xác nhận', () => {
    expect(editTarget('op1', stepRecord(step()), EDITOR)).toEqual({
      pathname: '/SuaNhatKy',
      params: { id: 's1', review: 'op1' },
    });
    expect(editTarget('op1', stepRecord(step({ status: 'pending' })), EDITOR)).toEqual({
      pathname: '/NKVu',
      params: { planId: 'p1', step: 's1', review: 'op1' },
    });
  });

  it('kế hoạch đã chốt chỉ Quản lý sửa; không có quyền ghi thì không sửa', () => {
    const closed = stepRecord(step(), plan({ status: 'closed' }));
    expect(editTarget('op1', closed, EDITOR)).toBeNull();
    expect(editTarget('op1', closed, { write: true, manager: true })).not.toBeNull();
    const b: ServerRecord = { kind: 'batch', plan: plan(), batch: batch() };
    expect(editTarget('op1', b, EDITOR)?.pathname).toBe('/SuaSanLuong');
    expect(editTarget('op1', b, { write: false, manager: true })).toBeNull();
  });

  it('bước thu gom, cuộn cân, bản ghi đã xóa: không sửa, chỉ mở để xem', () => {
    const ticket: ServerRecord = { kind: 'ticket', ticket: {} as CollectionTicket, no: 1 };
    expect([isEditable(ticket), editTarget('op1', ticket, EDITOR)]).toEqual([false, null]);
    expect(editTarget('op1', { kind: 'gone' }, EDITOR)).toBeNull();
    const c = changeOf(item('POST', '/v1/sales/collections/t1/steps/1', { doneOn: '2026-12-20' }));
    expect(openTarget(c)).toEqual({ pathname: '/PhieuThuGom', params: { id: 't1' } });
    expect(openTarget(changeOf(confirmS1))).toBeNull();
  });
});
