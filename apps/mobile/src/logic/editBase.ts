/** Mốc sửa của form: `rebase` là đang chờ bản mới sau khi máy chủ báo xung đột. */
export interface EditBase {
  base: string;
  rebase: boolean;
}

/** Sau xung đột, nhận đúng một lần mốc của bản vừa tải về rồi giữ lại, để người thứ ba sửa vẫn bị phát hiện. */
export function followOnce(state: EditBase, updatedAt: string): EditBase {
  return state.rebase && updatedAt !== state.base ? { base: updatedAt, rebase: false } : state;
}
