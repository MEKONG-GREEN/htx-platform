import type { WeatherObservedDay } from '@htx/api-client';
import { lunarCellLabel, solarToLunar } from '@htx/shared';

export interface DayCell {
  iso: string;
  day: number;
  lunar: string;
  /** Mùng 1 hoặc Rằm (FN-29 B1). */
  lunarMark: boolean;
  rainMm: string | null;
  today: boolean;
}

const pad = (n: number) => String(n).padStart(2, '0');

/**
 * Lưới lịch tháng LichThoiTiet: tuần bắt đầu Thứ Hai, ô ngoài tháng là null; mỗi ô có ngày âm và mưa ngày đã qua
 * (FN-29 B1, AC-01).
 */
export function monthGrid(
  year: number,
  month: number,
  observed: readonly WeatherObservedDay[],
  todayIso: string,
): (DayCell | null)[][] {
  const rain = new Map(observed.map((o) => [o.date, o.rainMm]));
  const first = new Date(Date.UTC(year, month - 1, 1));
  const days = new Date(Date.UTC(year, month, 0)).getUTCDate();
  const lead = (first.getUTCDay() + 6) % 7;
  const cells: (DayCell | null)[] = Array.from({ length: lead }, () => null);
  for (let d = 1; d <= days; d++) {
    const iso = `${year}-${pad(month)}-${pad(d)}`;
    const l = solarToLunar(d, month, year);
    cells.push({
      iso,
      day: d,
      lunar: lunarCellLabel(l),
      lunarMark: l.day === 1 || l.day === 15,
      rainMm: rain.get(iso) ?? null,
      today: iso === todayIso,
    });
  }
  while (cells.length % 7 !== 0) cells.push(null);
  const weeks: (DayCell | null)[][] = [];
  for (let i = 0; i < cells.length; i += 7) weeks.push(cells.slice(i, i + 7));
  return weeks;
}

/** Tháng âm đầu và cuối của tháng dương ("Tháng 9 – 10 âm lịch"). */
export function lunarMonthsOf(year: number, month: number): [number, number] {
  const days = new Date(Date.UTC(year, month, 0)).getUTCDate();
  return [solarToLunar(1, month, year).month, solarToLunar(days, month, year).month];
}

/** Tháng trước/sau. */
export function shiftMonth(
  year: number,
  month: number,
  delta: number,
): { year: number; month: number } {
  const i = year * 12 + (month - 1) + delta;
  return { year: Math.floor(i / 12), month: (i % 12) + 1 };
}
