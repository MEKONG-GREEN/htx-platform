import { useState } from 'react';
import { editedByOther } from '@/logic/conflict';
import { followOnce } from '@/logic/editBase';

/**
 * Mốc sửa (baseUpdatedAt) của bản mà người dùng đang nhìn: giữ từ lúc mở form. Dữ liệu có thể tự làm mới khi form đang
 * mở; lấy mốc mới lúc lưu thì máy chủ không nhận ra người khác vừa sửa và bản của họ bị đè. Khi máy chủ đã báo xung đột
 * (EDITED_BY_OTHER) và người dùng xem lại, lần lưu sau dùng mốc của bản vừa tải về, và giữ mốc đó. `opened`: mốc của lần
 * nhập trước, khi mở lại một lần sửa bị từ chối; ai ghi sau mốc đó thì vẫn được báo.
 */
export function useEditBase(
  updatedAt: string,
  opened?: string,
): { base: string; onError: (err: unknown) => void } {
  const [state, setState] = useState({ base: opened ?? updatedAt, rebase: false });
  const followed = followOnce(state, updatedAt);
  if (followed !== state) setState(followed);
  return {
    base: followed.base,
    onError: (err) => {
      if (editedByOther(err)) setState((s) => ({ ...s, rebase: true }));
    },
  };
}
