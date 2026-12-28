import type { WeatherCondition, WeatherPart } from '@htx/api-client';
import { formatNumber } from '@htx/shared';

/** Số liệu nguồn không có (null) hiện "–", không hiện 0. */
export const NO_VALUE = '–';

export const degText = (v: number | null): string => `${v ?? NO_VALUE}°`;
export const pctText = (v: number | null): string => (v === null ? NO_VALUE : `${v}%`);
export const mmText = (v: string | null): string => (v === null ? NO_VALUE : formatNumber(v));

/** Tốc độ và hướng gió; lặng gió thì không có hướng. */
export const windText = (kmh: number | null, dir: string | null): string =>
  kmh === null ? NO_VALUE : dir === null ? String(kmh) : `${kmh} ${dir}`;

/** Khả năng mưa cao nhất trong ngày; null khi không buổi nào có số liệu. */
export function maxRainChance(parts: readonly Pick<WeatherPart, 'rainChancePct'>[]): number | null {
  const known = parts.map((p) => p.rainChancePct).filter((v) => v !== null);
  return known.length > 0 ? Math.max(...known) : null;
}

/** Có mưa 00–06h đáng hiện (lượng này nằm trong tổng ngày nhưng không thuộc buổi nào). */
export const hasNightRain = (mm: string | null): mm is string => mm !== null && Number(mm) > 0;

export const WEATHER_ICON = {
  clear: 'sun',
  cloudy: 'cloud',
  fog: 'fog',
  rain: 'rain',
  storm: 'storm',
  unknown: 'cloud',
} as const satisfies Record<WeatherCondition, string>;
