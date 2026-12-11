import { describe, expect, it } from 'vitest';
import { formatDayRange, formatStageDays, formatStepDays } from './process.js';

describe('process SOP days', () => {
  it('formats a day range relative to the anchor', () => {
    expect(formatDayRange(5)).toBe('+5 → mở');
    expect(formatDayRange(-3, 2)).toBe('-3 → +2');
    expect(formatDayRange(0, 0)).toBe('0');
  });

  it('describes a step by its day reference', () => {
    expect(formatStepDays({ dayRef: 'start', dayOffset: 5, dayTo: 10 }, 'Ngày xuống giống')).toBe(
      'Ngày xuống giống +5 → +10',
    );
    expect(formatStepDays({ dayRef: 'expected_harvest', dayOffset: -10, dayTo: 0 }, 'x')).toBe(
      'Ngày thu hoạch dự kiến -10 → 0',
    );
    expect(formatStepDays({ dayRef: 'stage', dayOffset: 0 }, 'x')).toBe('Theo giai đoạn');
    expect(formatStepDays({ dayRef: 'none', dayOffset: 0 }, 'x')).toBe('Không ngày');
  });

  it('shows nothing for a stage without a day window', () => {
    expect(formatStageDays()).toBe('');
    expect(formatStageDays(-15, -1)).toBe('-15 → -1');
  });
});
