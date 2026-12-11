import type { LivestockOutput, PlanStepOption, YieldRow } from '@htx/api-client';
import { describe, expect, it } from 'vitest';
import { hasNorm, stepLines } from './inventory';
import { breedFilterOptions, livestockText, livestockValue, planAmount, yieldLine } from './report';

// Vật nuôi ở báo cáo, kho (Diệu chốt 10/12, .claude/plans/vat-nuoi.md phần E).
describe('vật nuôi ở báo cáo', () => {
  it('lượng kế hoạch: diện tích với cây trồng, số con với vật nuôi', () => {
    expect(planAmount({ kind: 'crop', areaHa: '12.5' })).toBe('12,5 ha');
    expect(planAmount({ areaHa: '3' })).toBe('3 ha');
    expect(planAmount({ kind: 'livestock', areaHa: '0', headCount: 1200 })).toBe('1.200 con');
  });

  it('bộ lọc giống gồm giống cây rồi giống vật nuôi kèm tên vật nuôi', () => {
    expect(
      breedFilterOptions(
        [{ id: 'v1', name: 'OM18' }],
        [{ id: 'b1', name: 'Lai Sind', livestockName: 'Bò' }],
      ),
    ).toEqual([
      { value: 'v1', label: 'OM18' },
      { value: 'b1', label: 'Bò Lai Sind' },
    ]);
  });

  it('dòng năng suất cây trồng theo ha, vật nuôi theo con', () => {
    const crop: YieldRow = { kind: 'crop', unit: 'ton', quantity: '36', areaHa: '6', perHa: '6' };
    expect(yieldLine(crop, 'Thử')).toEqual({
      label: 'Thử',
      per: '6',
      text: '6 tấn/ha',
      sub: '36 tấn · 6 ha',
    });
    const cow: YieldRow = {
      kind: 'livestock',
      name: 'Bò',
      unit: 'ton',
      quantity: '6',
      headOut: '15',
      perHead: '0.4',
    };
    expect(yieldLine(cow, 'Thử')).toEqual({
      label: 'Thử · Bò',
      per: '0.4',
      text: '0,4 tấn/con',
      sub: '6 tấn · 15 con xuất chuồng',
    });
  });

  it('xuất chuồng theo vật nuôi', () => {
    const l: LivestockOutput[] = [
      { name: 'Bò', unit: 'ton', quantity: '8', headCount: '40', headOut: '20' },
      { name: 'Heo', unit: 'kg', quantity: '1500', headCount: '30', headOut: '15' },
    ];
    expect(livestockValue(l[0]!)).toBe('8 tấn · 20 / 40 con');
    expect(livestockText(l)).toBe('Bò 8 tấn · 20 / 40 con · Heo 1.500 kg · 15 / 30 con');
    expect(livestockText([])).toBe('');
  });
});

describe('vật nuôi ở phiếu xuất kho', () => {
  const step: PlanStepOption = {
    id: 's1',
    position: 1,
    name: 'Cho ăn',
    dueOn: '2026-12-01',
    materials: [{ materialId: 'm1', materialName: 'Cám', unit: 'kg', qtyPerHa: '50', norm: '0' }],
  };
  it('kế hoạch vật nuôi không gợi ý số lượng theo định mức/ha', () => {
    let n = 0;
    expect(stepLines(step, () => `k${++n}`, { kind: 'livestock' })[0]?.qty).toBe('');
    expect(stepLines(step, () => `k${++n}`, { kind: 'crop' })[0]?.qty).toBe('0');
    expect(hasNorm({ kind: 'livestock' })).toBe(false);
    expect(hasNorm({ kind: 'crop' })).toBe(true);
    expect(hasNorm(undefined)).toBe(false);
  });
});
