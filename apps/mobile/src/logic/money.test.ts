import { describe, expect, it } from 'vitest';
import { compactMoney, groupMoneyInput, money, moneyValue, parseMoney, unitPrice } from './money';

describe('money', () => {
  it('tiền đủ: chấm ngăn nghìn, cách, đ; âm có dấu trừ', () => {
    expect(money('12400000')).toBe('12.400.000 đ');
    expect(money(-12_400_000n)).toBe('-12.400.000 đ');
    expect(money('0')).toBe('0 đ');
  });

  it('đơn giá: "7.500 đ/kg", nhận cả đơn vị giá "đ/kg" của hợp đồng', () => {
    expect(unitPrice('7500', 'kg')).toBe('7.500 đ/kg');
    expect(unitPrice('7500', 'đ/kg')).toBe('7.500 đ/kg');
    expect(unitPrice(850_000n, 'ngày công')).toBe('850.000 đ/ngày công');
    expect(unitPrice('7500', '')).toBe('7.500 đ');
    expect(unitPrice('7500', 'đ')).toBe('7.500 đ');
  });
});

describe('compactMoney', () => {
  it('dưới 1 triệu ghi đủ', () => {
    expect(compactMoney('500000')).toBe('500.000 đ');
    expect(compactMoney('-999999')).toBe('-999.999 đ');
  });

  it('triệu, tỷ: một chữ số lẻ, làm tròn nửa lên', () => {
    expect(compactMoney('1800000')).toBe('1,8 tr');
    expect(compactMoney('96500000')).toBe('96,5 tr');
    expect(compactMoney(96_450_000n)).toBe('96,5 tr');
    expect(compactMoney(96_449_999n)).toBe('96,4 tr');
    expect(compactMoney('-2000000')).toBe('-2 tr');
    expect(compactMoney('-2050000')).toBe('-2,1 tr');
    expect(compactMoney('1200000000')).toBe('1,2 tỷ');
    expect(compactMoney('999960000')).toBe('1.000 tr');
    expect(compactMoney(12_345_000_000_000n)).toBe('12.345 tỷ');
  });

  it('bản dài cho ô tổng', () => {
    expect(compactMoney(96_480_000n, true)).toBe('96,5 triệu đ');
    expect(compactMoney('1200000000', true)).toBe('1,2 tỷ đ');
    expect(compactMoney('500000', true)).toBe('500.000 đ');
  });
});

describe('ô nhập tiền', () => {
  it('chấm ngăn nghìn khi gõ', () => {
    expect(groupMoneyInput('850000')).toBe('850.000');
    expect(groupMoneyInput('850.0001')).toBe('8.500.001');
    expect(groupMoneyInput('1 200 000')).toBe('1.200.000');
    expect(groupMoneyInput('')).toBe('');
    expect(groupMoneyInput('0')).toBe('0');
    expect(groupMoneyInput('0075')).toBe('75');
  });

  it('bỏ phần thập phân, chữ, dấu âm; tối đa 15 chữ số', () => {
    expect(groupMoneyInput('12,5')).toBe('125');
    expect(groupMoneyInput('-3a4')).toBe('34');
    expect(groupMoneyInput('1234567890123456789')).toBe('123.456.789.012.345');
  });

  it('giá trị gửi API là chuỗi số nguyên trơn', () => {
    expect(moneyValue('850.000')).toBe('850000');
    expect(moneyValue(groupMoneyInput('1200000'))).toBe('1200000');
    expect(moneyValue('')).toBe('');
    expect(moneyValue('12,5')).toBe('');
    expect(parseMoney('850.000')).toBe(850000n);
  });
});
