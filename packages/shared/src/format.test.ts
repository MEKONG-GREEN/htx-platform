import { describe, expect, it } from 'vitest';
import {
  avatarInitial,
  formatArea,
  isMobilePhone,
  formatDate,
  formatVnd,
  formatVndPer,
  groupMoneyInput,
  normalizePhone,
  todayVn,
} from './format.js';

describe('format', () => {
  it('formats VND from integer đồng', () => {
    expect(formatVnd(12_400_000n)).toBe('12.400.000 đ');
    expect(formatVnd(-5000n)).toBe('-5.000 đ');
    expect(formatVnd(0n)).toBe('0 đ');
  });

  it('formats unit prices with lowercased unit', () => {
    expect(formatVndPer(7500n, 'kg')).toBe('7.500 đ/kg');
    expect(formatVndPer(7500n, 'đ/kg')).toBe('7.500 đ/kg');
    expect(formatVndPer(850_000n, 'Bao')).toBe('850.000 đ/bao');
    expect(formatVndPer(1000n, '')).toBe('1.000 đ');
  });

  it('groups money input digits with dots', () => {
    expect(groupMoneyInput('850000')).toBe('850.000');
    expect(groupMoneyInput('1.2a34 567')).toBe('1.234.567');
    expect(groupMoneyInput('007')).toBe('7');
    expect(groupMoneyInput('')).toBe('');
    expect(groupMoneyInput(undefined)).toBe('');
    expect(groupMoneyInput(12_400_000n)).toBe('12.400.000');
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

describe('isMobilePhone', () => {
  it('nhận số di động Việt Nam có đầu số đang cấp', () => {
    for (const p of ['0939117871', '0321234567', '0561234567', '0771234567', '0881234567']) {
      expect(isMobilePhone(p)).toBe(true);
    }
  });
  it('từ chối số toàn 0, đầu số lạ, sai độ dài', () => {
    for (const p of [
      '0000000000',
      '0123456789',
      '0211234567',
      '0311234567',
      '093911787',
      '09391178710',
    ]) {
      expect(isMobilePhone(p)).toBe(false);
    }
  });
});

describe('todayVn', () => {
  it('trả ngày theo giờ Việt Nam khi UTC còn là hôm trước', () => {
    // 2026-12-31 17:30 UTC là 00:30 ngày 01/01/2027 ở Việt Nam (UTC+7).
    expect(todayVn(new Date('2026-12-31T17:30:00Z'))).toBe('2027-01-01');
  });

  it('giữ ngày khi giờ Việt Nam chưa qua nửa đêm', () => {
    expect(todayVn(new Date('2026-03-05T16:59:59Z'))).toBe('2026-03-05');
  });

  it('dạng yyyy-MM-dd có số 0 đứng đầu', () => {
    expect(todayVn(new Date('2026-01-02T03:00:00Z'))).toMatch(/^\d{4}-\d{2}-\d{2}$/);
    expect(todayVn(new Date('2026-01-02T03:00:00Z'))).toBe('2026-01-02');
  });
});

describe('avatarInitial', () => {
  it('lấy chữ đầu của tên gọi (từ cuối họ tên)', () => {
    expect(avatarInitial('Trần Thị Mai')).toBe('M');
  });

  it('viết hoa chữ có dấu và bỏ khoảng trắng thừa', () => {
    expect(avatarInitial('  phan văn  đức ')).toBe('Đ');
  });

  it('trả chuỗi rỗng khi họ tên trống', () => {
    expect(avatarInitial('   ')).toBe('');
  });
});
