import { useState } from 'react';
import { fitKeys, withoutKey } from '@/logic/rows';

let seq = 0;
const newKey = () => `row-${++seq}`;

/**
 * Khóa ổn định cho `count` dòng (src/logic/rows.ts). Số dòng đổi từ ngoài (thêm dòng, nạp lại) thì khớp lại ngay trong
 * lần render; xóa dòng thì gọi `remove(i)` cùng lúc với onChange để các dòng dưới giữ khóa của mình.
 */
export function useRowKeys(count: number) {
  const [keys, setKeys] = useState<string[]>(() => fitKeys([], count, newKey));
  if (keys.length !== count) setKeys(fitKeys(keys, count, newKey));
  return {
    key: (i: number) => keys[i] ?? `row-pending-${i}`,
    remove: (i: number) => setKeys((k) => withoutKey(k, i)),
  };
}
