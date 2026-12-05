import { describe, expect, it } from 'vitest';
import { formatArea, formatDate, formatVnd, normalizePhone } from './format.js';

describe('format', () => {
  it('formats VND from integer đồng', () => {
    expect(formatVnd(12_400_000n)).toBe('12.400.000 đ');
    expect(formatVnd(-5000n)).toBe('-5.000 đ');
    expect(formatVnd(0n)).toBe('0 đ');
  });

  it('formats area with Vietnamese decimal comma', () => {
    expect(formatArea('86.5')).toBe('86,5 ha');
  });

  it('shows dates in Vietnam time, not UTC', () => {
    // 20:00 UTC ngày 31/12 là 03:00 ngày 01/01 ở Việt Nam.
    expect(formatDate('2026-12-31T20:00:00Z')).toBe('01/01/2027');
  });

  it('normalizes phone numbers', () => {
    expect(normalizePhone('+84 939 117 871')).toBe('0939117871');
    expect(normalizePhone('0939.117.871')).toBe('0939117871');
  });
});
