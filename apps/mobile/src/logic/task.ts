import type {
  Task,
  TaskPriority,
  TaskProgress,
  TaskResultKind,
  TaskStatus,
  TaskSummary,
} from '@htx/api-client';
import { vi } from '@htx/shared';
import { dm, todayVn } from './production';

/**
 * Logic thuần của giao việc (FN-25). Kiểm form giống máy chủ để báo lỗi ngay trên máy (GiaoViecLoi, AC-02).
 */

type Errors = Record<string, string>;

export interface TaskForm {
  title: string;
  /** Tài khoản Cán bộ HTX nhận việc (G7-01 đổi 09/12). */
  assigneeId: string | null;
  dueOn: string | null;
  priority: TaskPriority;
  resultKind: TaskResultKind;
  requirement: string;
  planId: string | null;
  stepId: string | null;
  progress: TaskProgress | null;
}

/** Câu lỗi trùng với máy chủ (internal/modules/task). */
export const taskErr = {
  title: 'Nhập tên việc',
  titleLong: 'Tên việc tối đa 200 ký tự',
  requirementLong: 'Yêu cầu tối đa 500 ký tự',
  recipient: 'Chưa chọn người nhận việc',
  dueOn: 'Chọn hạn xong',
  duePast: (today: string) => `Hạn đã qua. Chọn từ hôm nay (${dm(today)}).`,
  step: 'Chọn bước quy trình của kế hoạch',
} as const;

/**
 * Kiểm form giao việc (AC-02: hạn trước hôm nay bị chặn). Khi sửa, hạn cũ đã qua vẫn giữ được nếu không đổi
 * (máy chủ chỉ chặn khi đổi hạn), nên truyền `keepDue` là hạn đang lưu.
 */
export function checkTask(f: TaskForm, today = todayVn(), keepDue: string | null = null): Errors {
  const e: Errors = {};
  const title = f.title.trim();
  if (!title) e.title = taskErr.title;
  else if ([...title].length > 200) e.title = taskErr.titleLong;
  if ([...f.requirement.trim()].length > 500) e.requirement = taskErr.requirementLong;
  if (!f.assigneeId) e.assigneeId = taskErr.recipient;
  if (!f.dueOn) e.dueOn = taskErr.dueOn;
  else if (f.dueOn < today && f.dueOn !== keepDue) e.dueOn = taskErr.duePast(today);
  if (f.planId && !f.stepId) e.stepId = taskErr.step;
  return e;
}

/** Nhãn trạng thái trên dòng danh sách: quá hạn ưu tiên (BR-01, artboard DSGiaoViec). */
export function taskBadge(t: Pick<TaskSummary, 'status' | 'overdue'>): {
  text: string;
  tone: 'ok' | 'info' | 'danger' | 'neutral' | 'warn';
} {
  if (t.overdue) return { text: vi.task.overdue, tone: 'danger' };
  const tone: Record<TaskStatus, 'ok' | 'info' | 'danger' | 'neutral' | 'warn'> = {
    new: 'neutral',
    received: 'info',
    in_progress: 'info',
    submitted: 'warn',
    approved: 'ok',
    cancelled: 'neutral',
  };
  return { text: vi.task.status[t.status], tone: tone[t.status] };
}

/** Phần hạn trên dòng danh sách: "hạn 02/12", "hạn hôm qua", "xong 29/11". */
export function dueText(
  t: Pick<TaskSummary, 'dueOn' | 'status'> & { doneOn?: string | null },
  today = todayVn(),
): string {
  if (t.status === 'approved' && t.doneOn) return vi.task.rowDone(dm(t.doneOn));
  if (t.dueOn === today) return vi.task.rowDueToday;
  if (t.dueOn === addDays(today, -1)) return vi.task.rowDueYesterday;
  return vi.task.rowDue(dm(t.dueOn));
}

/** Dòng phụ trên danh sách: "Anh Tâm · hạn 02/12". */
export const taskRow = (t: TaskSummary, today = todayVn()) =>
  `${t.recipientName} · ${dueText(t, today)}`;

/** Chip Tiến độ trên SuaGiaoViec (G7-04 theo thiết kế) suy từ trạng thái. */
export function progressOf(status: TaskStatus): TaskProgress {
  if (status === 'new') return 'new';
  if (status === 'approved') return 'done';
  return 'in_progress';
}

/** Ngày duyệt xong (mốc approved cuối) để hiện "xong dd/mm". */
export function doneOn(t: Pick<Task, 'events'>): string | null {
  const ev = [...t.events].reverse().find((e) => e.kind === 'approved' || e.kind === 'progress');
  return ev ? isoVn(ev.at) : null;
}

/** Thời điểm UTC → ngày yyyy-MM-dd theo giờ Việt Nam. */
export const isoVn = (at: string) => todayVn(new Date(at));

/** Có cho gửi kết quả không (BR-02: Chụp ảnh cần ít nhất một ảnh; G7-07: Ghi số liệu cần số liệu). */
export function checkResult(kind: TaskResultKind, photos: number, value: string): Errors {
  const e: Errors = {};
  if (kind === 'photo' && photos === 0)
    e.photos = 'Việc này cần ảnh kết quả. Chụp ít nhất một ảnh rồi gửi.';
  if (kind === 'number' && !value.trim()) e.value = 'Nhập số liệu kết quả';
  if ([...value.trim()].length > 200) e.value = 'Số liệu tối đa 200 ký tự';
  return e;
}

/** Lý do làm lại bắt buộc (G7-08). */
export const reworkError = (reason: string) =>
  reason.trim() ? null : 'Ghi lý do để người nhận biết cần làm lại gì';

/** Bước "Tiếp theo" trên GiaoViecXong theo loại kết quả. */
export function nextSteps(t: Pick<Task, 'recipientName' | 'resultKind'>): string[] {
  const last =
    t.resultKind === 'photo'
      ? vi.task.nextPhoto
      : t.resultKind === 'number'
        ? vi.task.nextNumber
        : vi.task.nextResult;
  return [vi.task.nextNotify(t.recipientName), vi.task.nextRemind, last];
}

function addDays(iso: string, n: number): string {
  const d = new Date(`${iso}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
}
