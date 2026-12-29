import { describe, expect, it } from 'vitest';
import { readDecimalInput } from './decimalInput.js';

describe('readDecimalInput', () => {
  it.each([
    ['50', '50'],
    ['12,5', '12.5'],
    ['1.000,5', '1000.5'],
    ['1.000.000', '1000000'],
    ['1.5', '1.5'],
    ['0.25', '0.25'],
    [' 1 250 ', '1250'],
  ])('%s → %s', (raw, value) => {
    expect(readDecimalInput(raw)).toEqual({ value, ambiguous: false });
  });

  // Lỗi đã sửa: ô số kg đọc "12.500" là 12500, ô tồn tối thiểu đọc "1.000" là 1; gõ dấu chấm kiểu số lẻ thì lưu sai
  // mà không báo. Nay cả hai cách hiểu đều có thể nên bắt viết lại.
  it.each(['12.500', '1.000', '999.999'])('%s không rõ hàng nghìn hay số lẻ', (raw) => {
    expect(readDecimalInput(raw)).toEqual({ value: undefined, ambiguous: true });
  });

  it('ô trống', () => {
    expect(readDecimalInput(undefined)).toEqual({ value: undefined, ambiguous: false });
    expect(readDecimalInput('  ')).toEqual({ value: undefined, ambiguous: false });
  });
});
