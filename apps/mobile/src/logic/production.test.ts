import type { DiaryStep, HarvestBatch, PlanSummary } from '@htx/api-client';
import { vi as text } from '@htx/shared';
import { describe, expect, it } from 'vitest';
import {
  batchRow,
  canAdjust,
  canWrite,
  dmy,
  filterByGroup,
  groupByStage,
  harvestLeft,
  isDue,
  isManager,
  isOverdue,
  itemErrors,
  missingPhoto,
  overFree,
  plansByCrop,
  quantityLabel,
  memberErrors,
  setMemberArea,
  showMoisture,
  suggestedQty,
  sumMembers,
  timelineBar,
  todayVn,
  toggleMember,
} from './production';

const plan = (over: Partial<PlanSummary> = {}): PlanSummary => ({
  id: 'p1',
  seasonId: 's1',
  seasonKind: 'winter_spring',
  seasonYear: 2026,
  kind: 'crop',
  cropId: 'c1',
  cropName: 'Lúa',
  cropGroup: 'rice',
  varietyId: 'v1',
  varietyName: 'OM18',
  areaHa: '50',
  startsOn: '2026-11-15',
  endsOn: '2027-03-01',
  processId: 'q1',
  processCode: 'QT-LUA',
  processVersion: 1,
  expectedYield: '300',
  yieldUnit: 'ton',
  harvestMode: 'single',
  status: 'draft',
  stepCount: 10,
  doneCount: 0,
  dueCount: 0,
  adjustedAfterClose: false,
  ...over,
});

const step = (over: Partial<DiaryStep> = {}): DiaryStep => ({
  id: 'st1',
  updatedAt: '2026-12-01T03:00:00Z',
  planId: 'p1',
  position: 1,
  stageName: 'Làm đất',
  name: 'Cày ải',
  guide: '',
  dueOn: '2026-11-15',
  photoRequired: false,
  suggestedMaterials: [],
  isHarvest: false,
  status: 'pending',
  deviation: false,
  materials: [],
  machines: [],
  photoCount: 0,
  adjustedAfterClose: false,
  ...over,
});

describe('ngày (giờ Việt Nam)', () => {
  it('todayVn đổi sang ngày VN', () => {
    expect(todayVn(new Date('2026-12-07T18:00:00Z'))).toBe('2026-12-08');
    expect(todayVn(new Date('2026-12-07T16:59:00Z'))).toBe('2026-12-07');
  });
  it('dmy hiển thị dd/MM/yyyy', () => {
    expect(dmy('2026-12-08')).toBe('08/12/2026');
  });
});

describe('FN-14 kế hoạch: diện tích, đất còn trống, thành viên tham gia', () => {
  it('diện tích kế hoạch = tổng diện tích của thành viên, không dùng số thực', () => {
    expect(sumMembers([{ areaHa: '10.1' }, { areaHa: '0.2' }])).toBe('10.3');
    expect(sumMembers([{ areaHa: 'x' }, { areaHa: '2' }])).toBe('2');
  });
  it('AC-02: vượt đất còn trống trả số ha vượt', () => {
    expect(overFree('12.5', '10')).toBe('2.5');
    expect(overFree('10', '10')).toBeNull();
    expect(overFree('1', '-3')).toBe('1');
  });
  it('chọn thành viên thì diện tích để trống, bấm lại thì bỏ; sửa diện tích không đổi người khác', () => {
    const one = toggleMember([], 'a');
    expect(one).toEqual([{ staffId: 'a', areaHa: '' }]);
    expect(toggleMember(one, 'a')).toEqual([]);
    const two = setMemberArea(toggleMember(one, 'b'), 'b', '1,5');
    expect(two).toEqual([
      { staffId: 'a', areaHa: '' },
      { staffId: 'b', areaHa: '1,5' },
    ]);
  });
  it('lỗi thành viên: chưa chọn ai, diện tích không lớn hơn 0', () => {
    expect(memberErrors([])).toEqual({ '': text.plan.err.members });
    expect(
      memberErrors([
        { staffId: 'a', areaHa: '0' },
        { staffId: 'b', areaHa: '1,5' },
      ]),
    ).toEqual({
      a: text.plan.err.memberArea,
    });
  });
  it('dòng thời gian T11–T10: vị trí theo tỷ lệ năm sản xuất', () => {
    const b = timelineBar(2026, '2026-11-01', '2027-05-01');
    expect(b.left).toBe(0);
    expect(b.width).toBeGreaterThan(0.49);
    expect(b.width).toBeLessThan(0.5);
    expect(timelineBar(2026, '2025-01-01', '2025-02-01').width).toBe(0);
  });
  it('gom kế hoạch theo cây', () => {
    const g = plansByCrop([plan(), plan({ id: 'p2' }), plan({ id: 'p3', cropName: 'Xoài' })]);
    expect(g.map((x) => [x.crop, x.plans.length])).toEqual([
      ['Lúa', 2],
      ['Xoài', 1],
    ]);
  });
});

describe('FN-15 nhật ký', () => {
  it('gom bước theo giai đoạn, giữ thứ tự bước', () => {
    const g = groupByStage([
      step({ id: '3', position: 3, stageName: 'Gieo sạ' }),
      step({ id: '1', position: 1 }),
      step({ id: '2', position: 2 }),
    ]);
    expect(g.map((x) => [x.index, x.name, x.steps.map((s) => s.id)])).toEqual([
      [1, 'Làm đất', ['1', '2']],
      [2, 'Gieo sạ', ['3']],
    ]);
  });
  it('BR-01: đến hạn khi hôm nay ≥ ngày dự kiến; quá ngày chỉ là nhãn', () => {
    expect(isDue(step({ dueOn: '2026-12-08' }), '2026-12-08')).toBe(true);
    expect(isOverdue(step({ dueOn: '2026-12-08', dueUntil: '2026-12-08' }), '2026-12-08')).toBe(
      false,
    );
    expect(isOverdue(step({ dueOn: '2026-12-07', dueUntil: '2026-12-07' }), '2026-12-08')).toBe(
      true,
    );
  });
  it('SOP: quá ngày theo hạn cuối; không có hạn cuối thì không báo trễ', () => {
    expect(isOverdue(step({ dueOn: '2026-12-01', dueUntil: '2026-12-10' }), '2026-12-08')).toBe(
      false,
    );
    expect(isOverdue(step({ dueOn: '2026-12-01' }), '2027-06-01')).toBe(false);
    expect(isDue(step({ dueOn: '2026-12-01', status: 'confirmed' }), '2026-12-08')).toBe(false);
  });
  it('AC-02: bước bắt buộc ảnh chưa có ảnh thì chặn xác nhận', () => {
    expect(missingPhoto([step({ position: 4, photoRequired: true })])).toBe(
      text.diary.missingPhoto(4),
    );
    expect(missingPhoto([step({ photoRequired: true, photoCount: 1 })])).toBeNull();
  });
  it('B4b: vật tư gợi ý = định mức/ha × diện tích', () => {
    expect(suggestedQty({ qtyPerHa: '1.5' }, '12.5')).toBe('18.75');
    expect(suggestedQty({ qtyPerHa: '0.333' }, '0.5')).toBe('0.167');
    expect(suggestedQty({ qtyPerHa: '2' }, '')).toBe('');
  });
  it('lỗi từng bước khi xác nhận nhiều bước', () => {
    const e = { 'items[1].areaHa': 'Sai', 'items[0].note': 'Thiếu', doneOn: 'x' };
    expect(itemErrors(e, 1)).toEqual({ areaHa: 'Sai' });
    expect(itemErrors(e, 2)).toEqual({});
  });
  it('lọc kế hoạch theo nhóm cây (NKCay)', () => {
    const ps = [plan(), plan({ id: 'p2', cropGroup: 'fruit' })];
    expect(filterByGroup(ps, 'fruit').map((p) => p.id)).toEqual(['p2']);
    expect(filterByGroup(ps, null)).toHaveLength(2);
  });
});

describe('FN-16 sản lượng', () => {
  it('diện tích còn chưa thu; khi sửa đợt thì trừ lại diện tích của đợt đó', () => {
    expect(harvestLeft('50', '15')).toBe('35');
    expect(harvestLeft('50', '15', '5')).toBe('40');
    expect(harvestLeft('10', '12')).toBe('0');
  });
  it('BR-05: độ ẩm và nhãn "lúa tươi" chỉ với lúa', () => {
    expect(showMoisture(plan())).toBe(true);
    expect(showMoisture(plan({ cropGroup: 'fruit' }))).toBe(false);
    expect(quantityLabel(plan())).toBe(text.harvest.quantityRice);
    expect(quantityLabel(plan({ cropGroup: 'vegetable' }))).toBe(text.harvest.quantity);
  });
  it('dòng đợt thu: diện tích, máy, độ ẩm', () => {
    const b: HarvestBatch = {
      id: 'b1',
      updatedAt: '2027-04-20T03:00:00Z',
      planId: 'p1',
      harvestedOn: '2027-02-20',
      areaHa: '12.5',
      quantity: '80',
      unit: 'ton',
      moisturePct: '23',
      machines: [
        {
          machineTypeId: 'm',
          machineTypeName: 'Máy gặt',
          workUnit: 'ha',
          machineCount: 2,
          source: 'own',
          workload: '12.5',
        },
      ],
      createdByName: 'Cán bộ A',
      createdAt: '2027-02-20T03:00:00Z',
      adjustedAfterClose: false,
    };
    expect(batchRow(b)).toBe(text.harvest.row('12,5 ha', 'Máy gặt · 2 máy', '23'));
  });
});

describe('quyền ghi và chốt vụ (G4-08)', () => {
  const mods = [
    { module: 'plan', enabled: true, level: 'edit' },
    { module: 'diary', enabled: true, level: 'view' },
  ];
  it('nút ghi chỉ hiện khi có quyền Nhập', () => {
    expect(canWrite(mods, 'plan')).toBe(true);
    expect(canWrite(mods, 'diary')).toBe(false);
    expect(canWrite(undefined, 'plan')).toBe(false);
  });
  it('kế hoạch đã chốt: chỉ Quản lý HTX sửa', () => {
    expect(isManager({ role: 'manager' })).toBe(true);
    expect(isManager({ role: 'staff' })).toBe(false);
    expect(canAdjust(plan({ status: 'closed' }), true, false)).toBe(false);
    expect(canAdjust(plan({ status: 'closed' }), true, true)).toBe(true);
    expect(canAdjust(plan({ status: 'in_progress' }), true, false)).toBe(true);
    expect(canAdjust(plan(), false, true)).toBe(false);
  });
});
