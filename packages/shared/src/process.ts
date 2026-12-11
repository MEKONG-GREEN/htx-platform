import type { ProcessDayRef } from './catalog.js';
import { vi } from './i18n/vi.js';

/** Khoảng ngày của một bước SOP (dayOffset là "Từ", dayTo là "Đến"; không có dayTo là mở). */
export interface StepDays {
  dayRef: ProcessDayRef;
  dayOffset: number;
  dayTo?: number | null;
}

const signed = (n: number): string => (n > 0 ? `+${n}` : String(n));

/** Khoảng ngày so với mốc: "+5", "-3 → +2", "0 → mở". */
export function formatDayRange(from: number, to?: number | null): string {
  if (to === undefined || to === null) return `${signed(from)} → ${vi.catalog.process.open}`;
  if (to === from) return signed(from);
  return `${signed(from)} → ${signed(to)}`;
}

/** Câu ngắn mô tả ngày của bước: "Ngày xuống giống +5 → +10", "Theo giai đoạn", "Không ngày". */
export function formatStepDays(step: StepDays, anchor: string): string {
  const label = vi.catalog.processDayRef(anchor)[step.dayRef];
  if (step.dayRef === 'none' || step.dayRef === 'stage') return label;
  return `${label} ${formatDayRange(step.dayOffset, step.dayTo)}`;
}

/** Khoảng ngày của giai đoạn, rỗng khi giai đoạn chưa khai báo. */
export function formatStageDays(dayFrom?: number | null, dayTo?: number | null): string {
  if (dayFrom === undefined || dayFrom === null) return '';
  return formatDayRange(dayFrom, dayTo);
}
