/**
 * Thao tác trong hàng đợi ghi nói về bản ghi nào, suy từ đường dẫn và nội dung (không cần cột riêng, nên đúng cả với
 * mục đã nằm trên máy từ bản app trước). Dùng để giữ mục phụ thuộc khi mục nó cần chưa gửi được.
 */
export type OpStatus = 'pending' | 'failed' | 'sent';

export interface QueuedOp {
  id: string;
  method: string;
  path: string;
  /** JSON của request. */
  body: string;
  status: OpStatus;
  /** Có khi máy chủ từ chối vì người khác đã ghi bản ghi đó trước (cột conflict của outbox). */
  conflict?: string | null;
}

type Json = Record<string, unknown>;

export function parseBody(body: string): Json {
  try {
    const v: unknown = JSON.parse(body);
    return typeof v === 'object' && v !== null ? (v as Json) : {};
  } catch {
    return {};
  }
}

export const textOf = (v: unknown): string | null => (typeof v === 'string' && v ? v : null);

const STEP_PHOTO = /^\/v1\/diary\/steps\/([^/]+)\/photos$/;
const FINISH_HARVEST = /^\/v1\/harvests\/plans\/([^/]+)\/finish$/;
const TICKET_STEP = /^\/v1\/sales\/collections\/([^/]+)\/steps\/\d+$/;
export const CONFIRM_PATH = '/v1/diary/confirmations';
export const HARVEST_PATH = '/v1/harvests';

/** Id ở giữa đường dẫn theo mẫu, null khi không khớp. */
export const pathId = (path: string, pattern: RegExp): string | null =>
  pattern.exec(path)?.[1] ?? null;

/** Các bước nhật ký được xác nhận trong một thao tác. */
export function confirmedSteps(body: Json): Json[] {
  return Array.isArray(body.items)
    ? body.items.filter((x): x is Json => typeof x === 'object' && x !== null)
    : [];
}

interface Links {
  op: QueuedOp;
  /** Id bản ghi thao tác này tạo ra; thao tác sau nhắc tới id này thì phải chờ nó. */
  creates: string | null;
  photoOfStep: string | null;
  confirms: readonly string[];
  harvestOfPlan: string | null;
  finishesPlan: string | null;
  stepOfTicket: string | null;
}

function linksOf(op: QueuedOp): Links {
  const body = parseBody(op.body);
  const post = op.method === 'POST';
  return {
    op,
    creates: post ? textOf(body.id) : null,
    photoOfStep: pathId(op.path, STEP_PHOTO),
    confirms: stepsConfirmedBy(op),
    harvestOfPlan: post && op.path === HARVEST_PATH ? textOf(body.planId) : null,
    finishesPlan: pathId(op.path, FINISH_HARVEST),
    stepOfTicket: pathId(op.path, TICKET_STEP),
  };
}

const mentions = (op: QueuedOp, id: string) => op.path.includes(id) || op.body.includes(id);

/** `earlier` chưa gửi được thì `later` có phải chờ không. */
function blocks(earlier: Links, later: Links): boolean {
  const made = earlier.creates;
  if (made && later.creates !== made && mentions(later.op, made)) return true;
  // Ảnh còn chờ gửi (đang bị giữ) thì xác nhận bước chờ ảnh. Ảnh đã bị từ chối thì không giữ: máy không biết bước có
  // bắt buộc ảnh không, máy chủ đã có ảnh khác của bước chưa (mục đã gửi bị xóa khỏi hàng đợi), nên để máy chủ quyết.
  // Thiếu ảnh bắt buộc thì máy chủ trả lỗi tại bước, người dùng thấy ngay.
  const step = earlier.photoOfStep;
  if (step && earlier.op.status === 'pending' && later.confirms.includes(step)) return true;
  if (earlier.harvestOfPlan && earlier.harvestOfPlan === later.finishesPlan) return true;
  return earlier.stepOfTicket !== null && earlier.stepOfTicket === later.stepOfTicket;
}

/**
 * Mục đang chờ nhưng phải giữ lại, vì một mục trước của cùng bản ghi chưa gửi được: bản ghi cha chưa tạo được, ảnh của
 * bước còn bị giữ, đợt thu của kế hoạch sắp kết thúc, bước trước của cùng phiếu thu gom. Mục của bản ghi khác
 * vẫn gửi. Sửa hỏng một bản ghi đã có thì không giữ lần sửa sau, vì lần sau mang đủ nội dung. Mục lỗi vì người khác đã
 * ghi trước cũng không giữ mục sau: máy chủ đã có bản ghi đó rồi. `ops` theo thứ tự tạo.
 */
export function heldIds(ops: readonly QueuedOp[]): Set<string> {
  const links = ops.map(linksOf);
  const held = new Set<string>();
  const stuck: Links[] = [];
  for (const l of links) {
    if (l.op.status === 'sent') continue;
    const waits = l.op.status === 'pending' && stuck.some((b) => blocks(b, l));
    if (waits) held.add(l.op.id);
    if (waits || (l.op.status === 'failed' && !l.op.conflict)) stuck.push(l);
  }
  return held;
}

/** Id ảnh mà thao tác khai báo (ảnh riêng, hoặc ảnh kèm cuộn cân mẫu). */
export function photoIdOf(op: Pick<QueuedOp, 'path' | 'body'>): string | null {
  const body = parseBody(op.body);
  if (isPhotoOp(op)) return textOf(body.id);
  const photo = body.photo;
  return typeof photo === 'object' && photo !== null ? textOf((photo as Json).id) : null;
}

/** Bước nhật ký mà thao tác khai báo ảnh cho, null khi không phải thao tác ảnh nhật ký. */
export const photoStepOf = (op: Pick<QueuedOp, 'path'>): string | null =>
  pathId(op.path, STEP_PHOTO);

/** Các bước nhật ký thao tác này xác nhận. */
export const stepsConfirmedBy = (op: Pick<QueuedOp, 'path' | 'body'>): string[] =>
  op.path === CONFIRM_PATH
    ? confirmedSteps(parseBody(op.body)).flatMap((x) => textOf(x.stepId) ?? [])
    : [];

/** Nội dung thao tác xác nhận nhiều bước (app bản cũ) sau khi bỏ một bước; null khi không còn bước nào khác. */
export function withoutStep(op: Pick<QueuedOp, 'path' | 'body'>, stepId: string): string | null {
  if (op.path !== CONFIRM_PATH) return null;
  const body = parseBody(op.body);
  const items = confirmedSteps(body).filter((x) => textOf(x.stepId) !== stepId);
  return items.length > 0 ? JSON.stringify({ ...body, items }) : null;
}

/** Thao tác chỉ khai báo ảnh: trang chủ đếm ở phần ảnh, không đếm thêm một thao tác. */
export const isPhotoOp = (op: Pick<QueuedOp, 'path'>): boolean => op.path.endsWith('/photos');
