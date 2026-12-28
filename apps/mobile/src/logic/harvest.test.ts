import type { HarvestOverview } from '@htx/api-client';
import { vi } from '@htx/shared';
import { describe, expect, it } from 'vitest';
import { harvestErrors, type HarvestFormValue } from './harvest';

const TODAY = '2026-12-28';
const data = (over: Record<string, unknown> = {}, rest: Partial<HarvestOverview> = {}) =>
  ({
    plan: {
      kind: 'crop',
      areaHa: '5',
      harvestMode: 'single',
      status: 'in_progress',
      cropGroup: 'rice',
      headCount: null,
      ...over,
    },
    harvestedHa: '3',
    headOut: 0,
    items: [],
    ...rest,
  }) as unknown as HarvestOverview;
const ok: HarvestFormValue = {
  date: TODAY,
  area: '2',
  heads: '',
  quantity: '10,5',
  moisture: '',
  reason: '',
};
const err = vi.harvest.err;

describe('kiểm đợt thu trước khi lưu, kể cả lúc mất mạng', () => {
  it('đợt thu đúng thì không có lỗi', () => {
    expect(harvestErrors(ok, data(), TODAY)).toEqual({});
  });

  it('diện tích vượt phần còn lại; sửa đợt cũ thì không tính đợt đó hai lần', () => {
    expect(harvestErrors({ ...ok, area: '2.1' }, data(), TODAY)).toEqual({
      areaHa: err.areaOver('2'),
    });
    expect(harvestErrors({ ...ok, area: '4' }, data(), TODAY, { areaHa: '2' })).toEqual({});
  });

  it('thu nhiều lần: bỏ trống diện tích được, đã nhập thì phải lớn hơn 0', () => {
    const multi = data({ harvestMode: 'multiple' });
    expect(harvestErrors({ ...ok, area: '' }, multi, TODAY)).toEqual({});
    expect(harvestErrors({ ...ok, area: '9' }, multi, TODAY)).toEqual({});
    expect(harvestErrors({ ...ok, area: '0' }, multi, TODAY)).toEqual({ areaHa: vi.plan.err.area });
  });

  it('ngày sau hôm nay, sản lượng 0, thiếu lý do khi vụ đã chốt', () => {
    const v = { ...ok, date: '2026-12-29', quantity: '0' };
    expect(harvestErrors(v, data({ status: 'closed' }), TODAY)).toEqual({
      harvestedOn: err.future,
      quantity: err.quantity,
      reason: vi.diary.reasonHint,
    });
  });

  it('xuất chuồng: số con phải có và không vượt số còn lại', () => {
    const pigs = data({ kind: 'livestock', headCount: 100, cropGroup: '' }, { headOut: 60 });
    const v = { ...ok, area: '' };
    expect(harvestErrors({ ...v, heads: '40' }, pigs, TODAY)).toEqual({});
    expect(harvestErrors(v, pigs, TODAY)).toEqual({ headCount: vi.harvest.out.err.heads });
    expect(harvestErrors({ ...v, heads: '41' }, pigs, TODAY)).toEqual({
      headCount: vi.harvest.out.err.over('40'),
    });
  });
});
