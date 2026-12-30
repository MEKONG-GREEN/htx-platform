'use server';

import {
  type LinkDataType,
  type LinkDecision,
  type LinkMonths,
  adminLinkCreate,
  adminLinkDecide,
  adminLinkRevoke,
} from '@htx/api-client';
import { ENUMS } from '@htx/shared';
import { revalidatePath } from 'next/cache';
import { redirect } from 'next/navigation';
import { type FormState, adminAuth, field, formError, href, mutate } from '@/lib/admin';

const LIST = '/admin/links';

function types(form: FormData): LinkDataType[] {
  const picked = form.getAll('dataTypes').map(String);
  return ENUMS.linkDataType.filter((t) => picked.includes(t));
}

function months(form: FormData): LinkMonths {
  return Number(field(form, 'months') ?? 0) as LinkMonths;
}

/** WebTaoLienKet: Admin tạo liên kết, hiệu lực ngay (FN-27 luồng phụ). */
export async function createLink(_prev: FormState, form: FormData): Promise<FormState> {
  const reason = field(form, 'reason');
  const body = {
    viewerHtxId: field(form, 'viewerHtxId') ?? '',
    ownerHtxId: field(form, 'ownerHtxId') ?? '',
    dataTypes: types(form),
    months: months(form),
    ...(reason ? { reason } : {}),
  };
  const opts = await adminAuth();
  let id: string;
  try {
    id = (await adminLinkCreate(body, opts)).data.id;
  } catch (err) {
    return formError(err);
  }
  redirect(href(LIST, { tab: 'active', done: 'created', did: id }));
}

/** WebDuyetLienKet: duyệt các loại cho xem, đặt thời hạn; không cho loại nào thì từ chối có lý do (FN-27 B3, BR-04). */
export async function decideLink(_prev: FormState, form: FormData): Promise<FormState> {
  const id = field(form, 'id') ?? '';
  const decision: LinkDecision = field(form, 'decision') === 'reject' ? 'reject' : 'approve';
  const reason = field(form, 'reason');
  const body =
    decision === 'approve'
      ? { decision, dataTypes: types(form), months: months(form) }
      : { decision, ...(reason ? { reason } : {}) };
  return mutate(
    async (o) => {
      await adminLinkDecide(id, body, o);
      // Menu bên trái nằm trong layout, Next giữ lại khi chuyển trang: tải lại để số chờ duyệt giảm ngay.
      revalidatePath('/admin', 'layout');
    },
    href(LIST, {
      tab: decision === 'approve' ? 'active' : 'closed',
      done: decision === 'approve' ? 'approved' : 'rejected',
      did: id,
    }),
  );
}

/** "Thu hồi liên kết": mất quyền ngay (FN-27 AC-01). */
export async function revokeLink(form: FormData): Promise<void> {
  const id = field(form, 'id') ?? '';
  await mutate(
    (o) => adminLinkRevoke(id, {}, o),
    href(LIST, { tab: 'closed', done: 'revoked', did: id }),
  );
}
