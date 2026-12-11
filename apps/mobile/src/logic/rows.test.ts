import { describe, expect, it } from 'vitest';
import { fitKeys, withoutKey } from './rows';

describe('khóa dòng thêm, xóa được', () => {
  let n = 0;
  const make = () => `k${++n}`;

  it('thêm dòng thì giữ khóa cũ, thêm khóa mới ở cuối', () => {
    expect(fitKeys(['a', 'b'], 3, () => 'c')).toEqual(['a', 'b', 'c']);
  });

  it('bớt dòng ở cuối thì bỏ khóa cuối; đủ thì giữ nguyên', () => {
    expect(fitKeys(['a', 'b', 'c'], 2, make)).toEqual(['a', 'b']);
    expect(fitKeys(['a', 'b'], 2, make)).toEqual(['a', 'b']);
  });

  it('xóa dòng giữa thì các dòng dưới giữ khóa của mình', () => {
    expect(withoutKey(['a', 'b', 'c'], 1)).toEqual(['a', 'c']);
  });
});
