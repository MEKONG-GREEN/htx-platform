import type { HarvestBatch, PlanSummary } from '@htx/api-client';
import { vi as text } from '@htx/shared';
import { describe, expect, it } from 'vitest';
import {
  LIVESTOCK,
  MAX_HEADS,
  barnArea,
  draftSubject,
  harvestTitle,
  headsLeft,
  parseHeads,
  planAmount,
  setMemberHeads,
  sumHeads,
  switchDraftKind,
  toMemberInputs,
  toPlanInput,
} from './livestock';
import { batchRow, filterByGroup, memberErrors, toggleMember } from './production';

const plan = (over: Partial<PlanSummary> = {}): PlanSummary => ({
  id: 'p1',
  seasonId: 's1',
  seasonKind: 'winter_spring',
  seasonYear: 2026,
  kind: 'livestock',
  livestockId: 'l1',
  livestockBreedId: 'b1',
  cropName: 'Bò',
  cropGroup: '',
  varietyName: 'Lai Sind',
  areaHa: '0',
  headCount: 50,
  startsOn: '2026-11-15',
  endsOn: '2027-05-01',
  processId: 'q1',
  processCode: 'QT-BO',
  processVersion: 1,
  expectedYield: '12',
  yieldUnit: 'ton',
  harvestMode: 'multiple',
  status: 'draft',
  stepCount: 3,
  doneCount: 0,
  dueCount: 0,
  adjustedAfterClose: false,
  ...over,
});

const breed = {
  id: 'b1',
  livestockId: 'l1',
  livestockName: 'Bò',
  name: 'Lai Sind',
  yieldUnit: 'ton' as const,
};
const variety = { id: 'v1', cropName: 'Lúa', name: 'OM18', yieldUnit: 'ton' as const };

describe('kế hoạch vật nuôi: số con', () => {
  it('số con là số nguyên dương, không quá giới hạn', () => {
    expect(parseHeads('12')).toBe(12);
    expect(parseHeads(' 1.200 ')).toBe(1200);
    expect(parseHeads('')).toBeNull();
    expect(parseHeads('0')).toBeNull();
    expect(parseHeads('1,5')).toBeNull();
    expect(parseHeads('-3')).toBeNull();
    expect(parseHeads(String(MAX_HEADS + 1))).toBeNull();
  });
  it('dấu chấm chỉ là phân cách hàng nghìn đúng nhóm 3 chữ số (M6)', () => {
    expect(parseHeads('1.500')).toBe(1500);
    expect(parseHeads('10.000.000')).toBe(MAX_HEADS);
    expect(parseHeads('1500')).toBe(1500);
    expect(parseHeads('1.5')).toBeNull();
    expect(parseHeads('1.50')).toBeNull();
    expect(parseHeads('1.5000')).toBeNull();
    expect(parseHeads('1500.5')).toBeNull();
    expect(parseHeads('1500.000')).toBeNull();
    expect(parseHeads('.500')).toBeNull();
    expect(parseHeads('1.')).toBeNull();
    expect(parseHeads('1..500')).toBeNull();
    expect(parseHeads('0.000')).toBeNull();
    expect(parseHeads('12,0')).toBeNull();
    expect(parseHeads('1 500')).toBeNull();
  });
  it('tổng số con bỏ qua ô sai; nhập số con chỉ giữ chữ số', () => {
    const one = setMemberHeads(toggleMember([], 'a'), 'a', '30 con');
    expect(one).toEqual([{ staffId: 'a', areaHa: '', headCount: '30' }]);
    const two = setMemberHeads(toggleMember(one, 'b'), 'b', '20');
    expect(sumHeads(two)).toBe(50);
    expect(sumHeads([...two, { staffId: 'c', areaHa: '', headCount: '' }])).toBe(50);
  });
  it('lỗi thành viên theo loại kế hoạch', () => {
    const ms = [
      { staffId: 'a', areaHa: '', headCount: '5' },
      { staffId: 'b', areaHa: '2', headCount: '' },
    ];
    expect(memberErrors(ms, 'livestock')).toEqual({ b: text.plan.err.memberHeads });
    expect(memberErrors(ms, 'crop')).toEqual({ a: text.plan.err.memberArea });
    expect(memberErrors([], 'livestock')).toEqual({ '': text.plan.err.members });
  });
  it('gửi số con với vật nuôi, diện tích với cây trồng', () => {
    const ms = [{ staffId: 'a', areaHa: '1.5', headCount: '7' }];
    expect(toMemberInputs('livestock', ms)).toEqual([{ staffId: 'a', headCount: 7 }]);
    expect(toMemberInputs('crop', ms)).toEqual([{ staffId: 'a', areaHa: '1.5' }]);
  });
  it('chuồng trại đã khai của thành viên đã chọn; chưa ai khai thì không gợi ý', () => {
    const opts = [
      { id: 'a', livestockAreaHa: '0.2' },
      { id: 'b', livestockAreaHa: '0.15' },
      { id: 'c' },
    ];
    expect(barnArea([{ staffId: 'a' }, { staffId: 'b' }], opts)).toBe('0.35');
    expect(barnArea([{ staffId: 'c' }], opts)).toBeNull();
    expect(barnArea([], opts)).toBeNull();
  });
});

describe('bản nháp và lưu kế hoạch', () => {
  it('loài, giống theo loại kế hoạch', () => {
    expect(draftSubject({ kind: 'livestock', variety, breed })).toEqual({
      kind: 'livestock',
      breedId: 'b1',
      name: 'Bò',
      breedName: 'Lai Sind',
      yieldUnit: 'ton',
    });
    expect(draftSubject({ kind: 'crop', variety, breed })?.breedId).toBe('v1');
    expect(draftSubject({ kind: 'livestock', variety, breed: null })).toBeNull();
  });
  it('PlanInput vật nuôi có kind, livestockBreedId và số con', () => {
    const d = {
      id: 'x',
      seasonId: 's1',
      kind: 'livestock' as const,
      members: [{ staffId: 'a', areaHa: '', headCount: '20' }],
      startsOn: '2026-11-15',
      endsOn: '2027-05-01',
      expectedYield: '5',
      copiedFromId: null,
    };
    const subject = draftSubject({ kind: 'livestock', variety: null, breed });
    expect(subject).not.toBeNull();
    if (!subject) return;
    expect(toPlanInput(d, subject, 'q1')).toEqual({
      id: 'x',
      seasonId: 's1',
      kind: 'livestock',
      livestockBreedId: 'b1',
      processId: 'q1',
      members: [{ staffId: 'a', headCount: 20 }],
      startsOn: '2026-11-15',
      endsOn: '2027-05-01',
      expectedYield: '5',
    });
  });
});

describe('danh sách và xuất chuồng', () => {
  it('quy mô kế hoạch: N con với vật nuôi, ha với cây trồng', () => {
    expect(planAmount(plan())).toBe(text.plan.heads('50'));
    expect(planAmount(plan({ kind: 'crop', areaHa: '12.5' }))).toBe('12,5 ha');
  });
  it('chip Vật nuôi lọc kế hoạch vật nuôi; chip nhóm cây không lấy vật nuôi', () => {
    const ps = [plan(), plan({ id: 'p2', kind: 'crop', cropGroup: 'rice' })];
    expect(filterByGroup(ps, LIVESTOCK).map((p) => p.id)).toEqual(['p1']);
    expect(filterByGroup(ps, 'rice').map((p) => p.id)).toEqual(['p2']);
    expect(filterByGroup(ps, '')).toEqual([]);
  });
  it('số con còn chưa xuất; khi sửa đợt thì trừ lại số con của đợt đó', () => {
    expect(headsLeft(50, 20)).toBe(30);
    expect(headsLeft(50, 20, 5)).toBe(35);
    expect(headsLeft(10, 12)).toBe(0);
  });
  it('tên màn Xuất chuồng với vật nuôi', () => {
    expect(harvestTitle(plan())).toBe(text.harvest.out.title);
    expect(harvestTitle(plan({ kind: 'crop' }))).toBe(text.harvest.title);
  });
  it('dòng đợt xuất chuồng: số con, khối lượng', () => {
    const b: HarvestBatch = {
      id: 'b1',
      updatedAt: '2027-04-20T03:00:00Z',
      planId: 'p1',
      harvestedOn: '2027-04-20',
      areaHa: '0',
      headCount: 12,
      quantity: '3.5',
      unit: 'ton',
      machines: [],
      createdByName: 'Cán bộ A',
      createdAt: '2027-04-20T03:00:00Z',
      adjustedAfterClose: false,
    };
    expect(batchRow(b)).toBe(text.harvest.outRow(text.plan.heads('12'), '3,5 tấn', ''));
  });
});

describe('KHBuoc2 đổi Cây trồng ↔ Vật nuôi (M7)', () => {
  const draft = {
    id: 'k1',
    seasonId: 's1',
    frameFrom: '2026-11-01',
    frameTo: '2027-03-31',
    kind: 'crop' as const,
    variety: { id: 'v1' },
    breed: null,
    processId: 'pr1',
    members: [
      { staffId: 'a', areaHa: '1,5' },
      { staffId: 'b', areaHa: '2', headCount: '7' },
    ],
    startsOn: '2026-11-10',
    endsOn: '2027-02-28',
    expectedYield: '12',
    copiedFromId: 'old-plan',
  };

  it('bỏ giống, quy trình, diện tích/số con, sản lượng, kế hoạch gốc; giữ khung vụ, lịch, thành viên', () => {
    expect(switchDraftKind(draft, 'livestock')).toEqual({
      ...draft,
      kind: 'livestock',
      variety: null,
      breed: null,
      processId: null,
      members: [
        { staffId: 'a', areaHa: '' },
        { staffId: 'b', areaHa: '' },
      ],
      expectedYield: '',
      copiedFromId: null,
    });
  });

  it('vật nuôi sang cây trồng cũng bỏ giống vật nuôi và kế hoạch gốc', () => {
    const live = { ...draft, kind: 'livestock' as const, variety: null, breed: { id: 'b1' } };
    const out = switchDraftKind(live, 'crop');
    expect(out.kind).toBe('crop');
    expect(out.breed).toBeNull();
    expect(out.copiedFromId).toBeNull();
    expect(out.startsOn).toBe(draft.startsOn);
  });

  it('cùng loại thì giữ nguyên bản nháp, không sửa bản cũ', () => {
    expect(switchDraftKind(draft, 'crop')).toBe(draft);
    switchDraftKind(draft, 'livestock');
    expect(draft.copiedFromId).toBe('old-plan');
    expect(draft.members[1]?.headCount).toBe('7');
  });
});
