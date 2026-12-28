import { describe, expect, it } from 'vitest';
import {
  degText,
  hasNightRain,
  maxRainChance,
  mmText,
  pctText,
  WEATHER_ICON,
  windText,
} from './weather';

describe('FN-29 hiển thị số liệu thời tiết', () => {
  it('số liệu thiếu hiện "–", số 0 thật vẫn hiện 0', () => {
    expect([degText(null), pctText(null), mmText(null), windText(null, null)]).toEqual([
      '–°',
      '–',
      '–',
      '–',
    ]);
    expect([degText(0), pctText(0), mmText('0'), windText(0, null)]).toEqual([
      '0°',
      '0%',
      '0',
      '0',
    ]);
    expect(windText(12, 'ĐB')).toBe('12 ĐB');
    expect(mmText('12.5')).toBe('12,5');
  });

  it('khả năng mưa cao nhất bỏ qua buổi thiếu số liệu', () => {
    expect(maxRainChance([{ rainChancePct: null }, { rainChancePct: 40 }])).toBe(40);
    expect(maxRainChance([{ rainChancePct: null }])).toBeNull();
  });

  it('chỉ hiện mưa 00–06h khi có mưa', () => {
    expect([hasNightRain(null), hasNightRain('0'), hasNightRain('12')]).toEqual([
      false,
      false,
      true,
    ]);
  });

  it('ngày nắng không dùng biểu tượng mưa', () => {
    expect(WEATHER_ICON.clear).toBe('sun');
    expect(WEATHER_ICON.rain).toBe('rain');
  });
});
