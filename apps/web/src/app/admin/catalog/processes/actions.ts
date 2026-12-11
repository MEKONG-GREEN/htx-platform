'use server';

import { redirect } from 'next/navigation';
import {
  type ProcessDetail,
  type SaveProcessContent,
  adminCatalogCloseProcess,
  adminCatalogCreateProcess,
  adminCatalogDiscardProcessDraft,
  adminCatalogPublishProcess,
  adminCatalogSaveProcessContent,
  adminDataFeedbackSeen,
} from '@htx/api-client';
import { type FormState, adminAuth, field, formError, href, mutate } from '@/lib/admin';

const LIST = '/admin/catalog/processes';

/**
 * Tạo quy trình: cây trồng và giống cây (tùy chọn), hoặc vật nuôi và giống vật nuôi (tùy chọn); tên quy trình, tên
 * mốc gốc; xong mở trình sửa.
 */
export async function createProcess(_prev: FormState, form: FormData): Promise<FormState> {
  const opts = await adminAuth();
  const livestock = field(form, 'domain') === 'livestock';
  let id: string;
  try {
    const res = await adminCatalogCreateProcess(
      {
        name: field(form, 'name') ?? '',
        anchorName: field(form, 'anchorName'),
        ...(livestock
          ? {
              livestockId: field(form, 'livestockId') ?? '',
              livestockBreedId: field(form, 'livestockBreedId'),
            }
          : { cropId: field(form, 'cropId') ?? '', varietyId: field(form, 'varietyId') }),
      },
      opts,
    );
    id = res.data.id;
  } catch (err) {
    return formError(err);
  }
  redirect(href(`${LIST}/${id}`, { done: 'created' }));
}

export interface SaveResult extends FormState {
  process?: ProcessDetail;
}

/**
 * Lưu nội dung SOP vào bản nháp (trình sửa gọi sau mỗi thao tác). Bản mới nhất đã phát hành thì API tạo bản nháp
 * N+1; HTX chỉ thấy khi Phát hành bản mới.
 */
export async function saveContent(id: string, input: SaveProcessContent): Promise<SaveResult> {
  const opts = await adminAuth();
  try {
    return { process: (await adminCatalogSaveProcessContent(id, input, opts)).data };
  } catch (err) {
    return formError(err);
  }
}

/** Phát hành bản nháp; xong quay về danh sách tab Đang dùng kèm thông báo. */
export async function publishProcess(form: FormData): Promise<void> {
  const id = field(form, 'id') ?? '';
  await mutate(
    (o) => adminCatalogPublishProcess(id, o),
    href(LIST, {
      status: 'active',
      done: 'published',
      name: field(form, 'name'),
      v: field(form, 'version'),
    }),
  );
}

/** Hủy bản nháp; quy trình chưa phát hành bản nào thì bị xóa, quay về danh sách. */
export async function discardDraft(form: FormData): Promise<void> {
  const id = field(form, 'id') ?? '';
  const fresh = field(form, 'fresh') === '1';
  await mutate(
    (o) => adminCatalogDiscardProcessDraft(id, o),
    fresh
      ? href(LIST, { status: 'draft', done: 'deleted', name: field(form, 'name') })
      : href(`${LIST}/${id}`, { done: 'discarded' }),
  );
}

export async function closeProcess(form: FormData): Promise<void> {
  const id = field(form, 'id') ?? '';
  await mutate((o) => adminCatalogCloseProcess(id, o), href(`${LIST}/${id}`, { done: 'closed' }));
}

/** Tab Góp ý (G8-13): Admin đánh dấu góp ý Mới → Đã xem. */
export async function markFeedbackSeen(form: FormData): Promise<void> {
  const opts = await adminAuth();
  try {
    await adminDataFeedbackSeen(field(form, 'id') ?? '', opts);
  } catch (err) {
    formError(err);
    throw err;
  }
  redirect(href(LIST, { status: 'feedback', page: field(form, 'page') }));
}
