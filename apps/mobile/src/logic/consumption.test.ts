import type { ConsumptionReport } from '@htx/api-client';
import { vi as text } from '@htx/shared';
import { describe, expect, it } from 'vitest';
import { consumptionView } from './report';

const base: ConsumptionReport = {
  season: {
    seasonId: 's',
    kind: 'winter_spring',
    year: 2026,
    startsOn: '2026-11-15',
    endsOn: '2027-03-15',
  },
  asOf: '2026-12-08',
  planCount: 2,
  value: '2350000',
  unpriced: [],
  items: [
    {
      materialId: 'a',
      materialName: 'NPK',
      unit: 'bao',
      issued: '22',
      normDue: '20',
      norm: '40',
      value: '2350000',
    },
    { materialId: 'b', materialName: 'Urê', unit: 'bao', issued: '5', normDue: '0', norm: '0' },
  ],
  byMonth: [
    { month: '2026-11', value: '1200000' },
    { month: '2026-12', value: '600000' },
  ],
  byPlan: [],
};

describe('consumptionView (BCTieuThu theo vụ)', () => {
  it('vượt định mức: tô đỏ, nêu vật tư vượt nhiều nhất', () => {
    const v = consumptionView({ ...base, deviationPct: 2, topOver: 'NPK' });
    expect(v.over).toBe(true);
    expect(v.devSub).toBe(text.report.consumption.over('NPK'));
  });

  it('thấp hơn, chưa có định mức đến hạn', () => {
    expect(consumptionView({ ...base, deviationPct: -3 }).devSub).toBe(
      text.report.consumption.under,
    );
    expect(consumptionView(base).devSub).toBe(text.report.consumption.noNorm);
    expect(consumptionView(base).over).toBe(false);
  });

  it('thanh theo vật tư: thang là số lớn hơn giữa đã xuất và định mức đến hạn; không định mức thì không có vạch', () => {
    const [npk, ure] = consumptionView(base).items;
    expect(npk?.value).toBe(1);
    expect(npk?.marker).toBeCloseTo(20 / 22, 2);
    expect(npk?.text).toBe('22 bao');
    expect(ure?.marker).toBeUndefined();
  });

  it('cột theo tháng theo giá trị lớn nhất', () => {
    expect(consumptionView(base).months).toEqual([
      { month: '2026-11', value: 1 },
      { month: '2026-12', value: 0.5 },
    ]);
  });

  it('nhãn tháng và % chênh', () => {
    expect(text.report.consumption.month('2026-04')).toBe('T4');
    expect(text.report.consumption.deviationValue(4)).toBe('+4%');
    expect(text.report.consumption.deviationValue(-2)).toBe('−2%');
  });
});
