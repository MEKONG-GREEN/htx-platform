import type { DiaryReport, LedgerReport, SowingReport } from '@htx/api-client';
import { vi as text } from '@htx/shared';
import { describe, expect, it } from 'vitest';
import { compactMoney } from './money';
import {
  canRecordPayment,
  contractRemaining,
  diarySummary,
  fold,
  ledgerView,
  linePoints,
  maxOf,
  menuRows,
  milli,
  minus,
  pctCount,
  pctOf,
  share,
  sowingSummary,
  stack,
  staffLabel,
  startPrice,
  stepPrice,
  weekLabel,
} from './report';

const season = {
  seasonId: 's1',
  kind: 'winter_spring',
  year: 2026,
  startsOn: '2026-11-15',
  endsOn: '2027-03-31',
} as const;

describe('G8 số thập phân', () => {
  it('milli đọc chuỗi thập phân, có dấu âm', () => {
    expect(milli('86.5')).toBe(86500n);
    expect(milli('-1.25')).toBe(-1250n);
    expect(milli('abc')).toBe(0n);
    expect(milli(undefined)).toBe(0n);
  });
  it('pctOf làm tròn xuống, mẫu 0 là 0', () => {
    expect(pctOf('54', '86.5')).toBe(62);
    expect(pctOf('1', '0')).toBe(0);
    expect(pctCount(2, 3)).toBe(66);
    expect(minus('10', '7.5')).toBe('2.5');
    expect(minus('7', '10')).toBe('-3');
  });
  it('compactMoney: tỷ, triệu, dưới 1 triệu ghi đủ', () => {
    expect(compactMoney('1200000000')).toBe('1,2 tỷ');
    expect(compactMoney('96500000')).toBe('96,5 tr');
    expect(compactMoney('-2000000')).toBe('-2 tr');
    expect(compactMoney('500000')).toBe('500.000 đ');
  });
  it('linePoints vẽ x đều, y cao ở trên, bỏ giá trị null', () => {
    expect(linePoints(['0', '10', null], 10_000n, 100, 50)).toBe('0,50 50,0');
    expect(linePoints([], 1n, 10, 10)).toBe('');
    expect(maxOf(['1', '2.5', null])).toBe(2500n);
    expect(share('5', 10_000n)).toBe(0.5);
  });
});

describe('G8 DDXuongGiong, DDNhatKy', () => {
  it('sowingSummary: %, ▲ so với hôm qua, cán bộ chưa xuống giống, vạch hôm nay', () => {
    const r: SowingReport = {
      season,
      asOf: '2026-12-08',
      planHa: '15',
      sownHa: '10',
      sownYesterdayHa: '7',
      points: [
        { date: '2026-12-07', planHa: '10', actualHa: '7' },
        { date: '2026-12-08', planHa: '15', actualHa: '10' },
        { date: '2026-12-09', planHa: '15' },
      ],
      byStaff: [
        { staff: { staffId: 'a', name: 'A' }, planHa: '10', sownHa: '10' },
        { staff: { staffId: 'b', name: 'B' }, planHa: '5', sownHa: '0' },
        { staff: {}, planHa: '0', sownHa: '0' },
      ],
    };
    const s = sowingSummary(r);
    expect(s.pct).toBe(66);
    expect(s.delta).toBe('3');
    expect(s.todayIndex).toBe(1);
    expect(s.actual).toEqual(['7', '10', null]);
    expect(s.sownStaff).toBe(1);
    expect(s.notSown).toBe(1);
    expect(staffLabel({})).toBe(text.report.unassigned);
  });
  it('diarySummary: % đúng hạn, chênh điểm so với 8 tuần trước, tuần không có việc bỏ qua', () => {
    const r: DiaryReport = {
      season,
      asOf: '2026-12-08',
      due: 10,
      onTime: 8,
      late: 1,
      missing: 1,
      weeks: [
        { weekStart: '2026-10-19', due: 4, onTime: 2 },
        { weekStart: '2026-10-26', due: 0, onTime: 0 },
        { weekStart: '2026-11-02', due: 5, onTime: 4 },
      ],
      byPlan: [],
      byStaff: [],
      overdue: [],
    };
    const s = diarySummary(r);
    expect(s.pct).toBe(80);
    expect(s.weekly).toEqual([50, null, 80]);
    expect(s.deltaPoints).toBe(30);
    expect(stack(2, 1, 1)).toEqual([0.5, 0.25, 0.25]);
    expect(stack(0, 0, 0)).toEqual([0, 0, 0]);
    expect(weekLabel('2026-11-02')).toBe('02/11');
  });
});

describe('G8 SoSachVu (G8-10, G8-16)', () => {
  const r: LedgerReport = {
    season,
    salesRevenue: '72000000',
    materialCost: '10000000',
    serviceCost: '2000000',
    profit: '60000000',
    areaHa: '10',
    profitPerHa: '6000000',
    production: [{ unit: 'ton', quantity: '55' }],
    mainKg: '55000',
    avgPrice: '7200',
    history: [],
  };
  it('mặc định số thật: Thu = doanh thu hợp đồng, Chi = vật tư + dịch vụ', () => {
    const v = ledgerView(r, null);
    expect(v.simulated).toBe(false);
    expect(v.revenue).toBe(72000000n);
    expect(v.cost).toBe(12000000n);
    expect(v.profit).toBe(60000000n);
    expect(v.perHa).toBe(6000000n);
  });
  it('bấm ± 100 đ: Bán lúa = sản lượng × giá mô phỏng, giá không âm', () => {
    expect(startPrice(r)).toBe(7200n);
    const p = stepPrice(startPrice(r), 1);
    expect(p).toBe(7300n);
    const v = ledgerView(r, p);
    expect(v.simulated).toBe(true);
    expect(v.revenue).toBe(401500000n);
    expect(v.profit).toBe(389500000n);
    expect(stepPrice(50n, -1)).toBe(0n);
    expect(startPrice({ ...r, avgPrice: undefined })).toBe(0n);
  });
});

describe('G8 BaoCaoMenu (G8-03)', () => {
  it('tab Sản xuất có thêm Thu gom rơm, Thống kê vụ, Cơ giới hóa', () => {
    expect(menuRows('production', '').map((m) => m.key)).toEqual([
      'sowing',
      'diary',
      'yield',
      'straw',
      'stats',
      'mechanization',
    ]);
    expect(menuRows('business', '').map((m) => m.key)).toEqual(['sales', 'ledger']);
    expect(menuRows('stock', '').map((m) => m.key)).toEqual(['consumption']);
  });
  it('tìm không dấu ở mọi tab', () => {
    expect(fold('Sổ sách')).toBe('so sach');
    expect(menuRows('stock', 'so sach').map((m) => m.key)).toEqual(['ledger']);
    expect(menuRows('production', 'xyz')).toEqual([]);
  });
});

describe('G8-15 Ghi đã thu hợp đồng', () => {
  it('Khách còn nợ = giá trị − đã thu, không âm', () => {
    expect(contractRemaining({ amount: '72000000', paid: '30000000' })).toBe(42000000n);
    expect(contractRemaining({ amount: '100', paid: '200' })).toBe(0n);
  });
  it('chỉ hợp đồng đã ký, hoàn thành ghi được đã thu', () => {
    expect(canRecordPayment({ status: 'signed' })).toBe(true);
    expect(canRecordPayment({ status: 'completed' })).toBe(true);
    expect(canRecordPayment({ status: 'pending' })).toBe(false);
    expect(canRecordPayment({ status: 'cancelled' })).toBe(false);
  });
});
