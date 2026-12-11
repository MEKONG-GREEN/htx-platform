import { describe, expect, it } from 'vitest';
import { filterByText } from './search';

const items = [
  { value: '1', label: 'Lúa' },
  { value: '2', label: 'Đậu xanh' },
  { value: '3', label: 'Lúa nếp OM5451' },
];

describe('gợi ý khi gõ trong ô chọn', () => {
  it('không phân biệt dấu, hoa thường', () => {
    expect(filterByText(items, 'lua').map((x) => x.value)).toEqual(['1', '3']);
    expect(filterByText(items, 'DAU').map((x) => x.value)).toEqual(['2']);
  });
  it('khớp mọi từ đã gõ ở bất kỳ vị trí nào', () => {
    expect(filterByText(items, 'om nep').map((x) => x.value)).toEqual(['3']);
    expect(filterByText(items, 'lua xanh')).toEqual([]);
  });
  it('chữ trống giữ nguyên danh sách', () => {
    expect(filterByText(items, '  ')).toEqual(items);
  });
});
