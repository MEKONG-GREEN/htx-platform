'use server';

import { type ReviewEntity, adminDataRequestReview } from '@htx/api-client';
import { vi } from '@htx/shared';
import { type FormState, field, mutate, safeAdminPath } from '@/lib/admin';

const ENTITIES: readonly ReviewEntity[] = ['diary_step'];

/** "Yêu cầu HTX xem lại" kèm ghi chú (FN-31 B5): HTX nhận thông báo và email; Admin không sửa dữ liệu. */
export async function requestReview(_prev: FormState, form: FormData): Promise<FormState> {
  const note = field(form, 'note');
  if (!note) return { errors: { note: vi.adminData.reviewEmpty } };
  const entity = ENTITIES.find((e) => e === field(form, 'entity')) ?? 'diary_step';
  const entityId = field(form, 'entityId') ?? '';
  const back = new URLSearchParams(field(form, 'back') ?? '');
  back.delete('review');
  back.set('done', 'review');
  return mutate(
    (o) => adminDataRequestReview({ entity, entityId, note }, o),
    `${safeAdminPath(field(form, 'path'), '/admin/data/diary')}?${back}`,
  );
}
