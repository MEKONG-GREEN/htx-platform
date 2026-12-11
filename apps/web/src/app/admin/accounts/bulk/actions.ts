'use server';

import {
  type BulkCheck,
  type BulkResult,
  adminAccountsBulkCheck,
  adminAccountsBulkCreate,
} from '@htx/api-client';
import { vi } from '@htx/shared';
import { type FormState, adminAuth, formError } from '@/lib/admin';

/** Trạng thái màn Tạo hàng loạt: kết quả kiểm file hoặc kết quả tạo (file kết quả chỉ có ở đây, BR-06). */
export interface BulkState extends FormState {
  check?: BulkCheck;
  result?: BulkResult;
}

/** Kiểm file (intent=check) hoặc tạo tài khoản cho các dòng hợp lệ (intent=create), FN-08 B4, B5. */
export async function submitBulk(_prev: BulkState, form: FormData): Promise<BulkState> {
  const file = form.get('file');
  if (!(file instanceof Blob) || file.size === 0) {
    return { errors: { file: vi.bulk.fileRequired } };
  }
  const opts = await adminAuth();
  try {
    if (form.get('intent') === 'create') {
      return { result: (await adminAccountsBulkCreate({ file }, opts)).data };
    }
    return { check: (await adminAccountsBulkCheck({ file }, opts)).data };
  } catch (err) {
    return formError(err);
  }
}
