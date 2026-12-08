import { describe, expect, it } from 'vitest';

import {
  formatLunarShort,
  lunarCellLabel,
  lunarOf,
  lunarOfIsoDate,
  solarToLunar,
} from './lunar.js';

// FN-29 AC-01: âm lịch đúng lịch Việt Nam. Mốc đối chiếu: ngày Tết, tháng nhuận đã công bố; ngày trên artboard.
describe('solarToLunar', () => {
  it.each([
    ['2023-01-22', { day: 1, month: 1, year: 2023, leap: false }],
    ['2024-02-10', { day: 1, month: 1, year: 2024, leap: false }],
    ['2025-01-29', { day: 1, month: 1, year: 2025, leap: false }],
    ['2026-02-17', { day: 1, month: 1, year: 2026, leap: false }],
    ['2027-02-06', { day: 1, month: 1, year: 2027, leap: false }],
  ])('Tết %s', (iso, want) => {
    expect(lunarOfIsoDate(iso)).toEqual(want);
  });

  it('Tết 1985 theo lịch Việt Nam (UTC+7) sớm hơn lịch Trung Quốc một ngày', () => {
    expect(solarToLunar(21, 1, 1985)).toEqual({ day: 1, month: 1, year: 1985, leap: false });
  });

  it('tháng nhuận: 2 nhuận năm 2023, 6 nhuận năm 2025', () => {
    expect(solarToLunar(22, 3, 2023)).toEqual({ day: 1, month: 2, year: 2023, leap: true });
    expect(solarToLunar(25, 7, 2025)).toEqual({ day: 1, month: 6, year: 2025, leap: true });
    expect(solarToLunar(23, 8, 2025)).toEqual({ day: 1, month: 7, year: 2025, leap: false });
  });

  it('ngày cuối năm dương vẫn thuộc năm âm trước', () => {
    expect(solarToLunar(31, 12, 2025)).toMatchObject({ month: 11, year: 2025 });
  });
});

describe('hiển thị theo artboard', () => {
  it('TrangChuDaiDien "01/12 (23/10 ÂL)", ChiTietNgay "30/11 (22/10 ÂL)"', () => {
    expect(formatLunarShort(lunarOfIsoDate('2026-12-01'))).toBe('23/10 ÂL');
    expect(formatLunarShort(lunarOfIsoDate('2026-11-30'))).toBe('22/10 ÂL');
  });

  it('ô lịch: Mùng 1 ghi tháng, ngày 15 ghi Rằm', () => {
    expect(lunarCellLabel({ day: 1, month: 10, year: 2026, leap: false })).toBe('T10');
    expect(lunarCellLabel({ day: 15, month: 10, year: 2026, leap: false })).toBe('Rằm');
    expect(lunarCellLabel({ day: 7, month: 10, year: 2026, leap: false })).toBe('7');
  });

  it('lunarOf dùng ngày theo giờ Việt Nam', () => {
    // 17:30 UTC 16/02/2026 là 00:30 ngày 17/02 ở Việt Nam: mùng 1 Tết.
    expect(lunarOf('2026-02-16T17:30:00Z')).toMatchObject({ day: 1, month: 1, year: 2026 });
  });
});
