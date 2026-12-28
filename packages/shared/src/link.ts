import type { ENUMS } from './generated/shared.js';

/** Duyệt liên kết dữ liệu theo từng loại (FN-26 B4, FN-27 B3), dùng chung cho app và web Admin. */

export type LinkType = (typeof ENUMS.linkDataType)[number];

export interface LinkTypeState {
  status: string;
  requestedTypes: readonly LinkType[];
  dataTypes: readonly LinkType[];
  /** Admin từ chối, tức HTX kia đã đồng ý trước đó; false là HTX kia từ chối. */
  rejectedByAdmin: boolean;
}

/** Chưa ai duyệt, hoặc HTX kia từ chối cả yêu cầu: chỉ có danh sách đã xin. */
const undecided = (l: LinkTypeState): boolean =>
  l.status === 'pending_owner' || (l.status === 'rejected' && !l.rejectedByAdmin);

/** Loại dữ liệu của liên kết để hiển thị: sau khi HTX kia đồng ý thì là các loại được đồng ý, không phải các loại đã xin. */
export function linkShownTypes(l: LinkTypeState): readonly LinkType[] {
  return undecided(l) ? l.requestedTypes : l.dataTypes;
}

/** Loại đã xin nhưng không được cho xem; rỗng khi chưa duyệt hoặc HTX kia từ chối cả yêu cầu. */
export function linkRefusedTypes(l: LinkTypeState): LinkType[] {
  if (undecided(l)) return [];
  return l.requestedTypes.filter((t) => !l.dataTypes.includes(t));
}

export interface LinkDecisionPlan {
  decision: 'approve' | 'reject';
  allowed: LinkType[];
  refused: LinkType[];
}

/** Quyết định gửi đi: còn ít nhất một loại cho xem là đồng ý phần đó, chỉ khi không cho loại nào mới từ chối yêu cầu. */
export function planLinkDecision(
  options: readonly LinkType[],
  allowed: readonly LinkType[],
): LinkDecisionPlan {
  const yes = options.filter((t) => allowed.includes(t));
  return {
    decision: yes.length > 0 ? 'approve' : 'reject',
    allowed: yes,
    refused: options.filter((t) => !allowed.includes(t)),
  };
}
