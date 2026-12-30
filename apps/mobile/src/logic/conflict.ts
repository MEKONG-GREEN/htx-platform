import { ApiClientError, type EditedByOther } from '@htx/api-client';
import { formatDateTime, vi } from '@htx/shared';
import { isNetworkError } from './network';

/**
 * Loại bản ghi app biết báo xung đột. Khai dạng Record để thêm loại mới trong openapi.yaml mà quên ở đây thì
 * typecheck báo lỗi.
 */
const KNOWN: Record<EditedByOther['entity'], true> = {
  diary_step: true,
  harvest_batch: true,
  collection_step: true,
  weigh_sample: true,
};

const isKnown = (v: unknown): v is EditedByOther['entity'] =>
  typeof v === 'string' && Object.hasOwn(KNOWN, v);

/**
 * Chi tiết lỗi EDITED_BY_OTHER (BRD "Làm việc khi mất mạng"): bản ghi đã được người khác ghi, sửa hoặc xóa trên máy chủ
 * sau lần app tải về, máy chủ giữ bản của mình. Không phải lỗi này thì null.
 */
export function editedByOther(err: unknown): EditedByOther | null {
  if (!(err instanceof ApiClientError) || err.code !== 'EDITED_BY_OTHER') return null;
  return conflictFrom(err.details);
}

/** Đọc chi tiết xung đột đã lưu cùng thao tác (cột conflict của outbox); hỏng hay không có thì null. */
export function savedConflict(json: string | null): EditedByOther | null {
  if (!json) return null;
  try {
    return conflictFrom(JSON.parse(json));
  } catch {
    return null;
  }
}

function conflictFrom(details: unknown): EditedByOther | null {
  const d = details as Partial<Record<keyof EditedByOther, unknown>> | null | undefined;
  if (typeof d?.updatedAt !== 'string' || typeof d.entityId !== 'string') return null;
  // Loại bản ghi app chưa biết (máy chủ bản mới hơn): không đoán nhãn, coi như lỗi thường.
  if (!isKnown(d.entity)) return null;
  return {
    entity: d.entity,
    entityId: d.entityId,
    updatedAt: d.updatedAt,
    deleted: d.deleted === true,
    ...(typeof d.updatedByName === 'string' ? { updatedByName: d.updatedByName } : {}),
    ...(typeof d.stepNo === 'number' ? { stepNo: d.stepNo } : {}),
    ...(typeof d.rollNo === 'number' ? { rollNo: d.rollNo } : {}),
  };
}

/** Câu báo người dùng xem lại: ai ghi, sửa (hoặc xóa) bản ghi lúc nào, đã giữ bản trên máy chủ. */
export function editedByOtherText(info: EditedByOther): string {
  const who = info.updatedByName ?? vi.conflict.someone;
  const at = formatDateTime(info.updatedAt);
  if (info.deleted) return vi.conflict.deleted(who, at);
  if (info.stepNo !== undefined) return vi.conflict.confirmedStep(who, info.stepNo, at);
  if (info.rollNo !== undefined) return vi.conflict.weighedRoll(who, info.rollNo, at);
  return vi.conflict.edited(who, at);
}

/** Câu lỗi của ô đầu tiên trong details (lỗi VALIDATION_FAILED), không có thì null. */
function firstFieldMessage(err: ApiClientError): string | null {
  if (!Array.isArray(err.details)) return null;
  for (const d of err.details as { message?: unknown }[]) {
    if (typeof d?.message === 'string' && d.message.trim() !== '') return d.message;
  }
  return null;
}

/**
 * Câu lỗi gửi lên máy chủ: xung đột chỉnh sửa thì nói rõ ai sửa lúc nào; dữ liệu sai thì kèm câu của ô sai đầu tiên
 * (băng "thao tác chưa lưu được" không có form để tô đỏ ô); còn lại là câu máy chủ trả.
 */
export function writeErrorText(err: unknown): string {
  const info = editedByOther(err);
  if (info) return editedByOtherText(info);
  if (err instanceof ApiClientError) {
    const field = firstFieldMessage(err);
    return field ? `${err.message}: ${field}` : err.message;
  }
  // Mất mạng: câu tiếng Anh của hệ thống ("Network request failed") không hiện cho người dùng.
  if (isNetworkError(err)) return vi.form.offline;
  return err instanceof Error ? err.message : String(err);
}
