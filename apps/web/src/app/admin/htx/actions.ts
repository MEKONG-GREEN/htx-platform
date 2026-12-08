'use server';

import {
  type AdmUnit,
  type HtxInput,
  adminCatalogListCommunes,
  adminHtxCreate,
  adminHtxSetStatus,
  adminHtxUpdate,
} from '@htx/api-client';
import { CORE_MODULES, MODULES, type ModuleKey } from '@htx/shared';
import { redirect } from 'next/navigation';
import { type FormState, adminAuth, field, formError, load } from '@/lib/admin';

/** Xã/phường của một tỉnh, cho ô chọn địa chỉ (FN-06 BR-07). */
export async function loadCommunes(provinceCode: string): Promise<AdmUnit[]> {
  if (!provinceCode) return [];
  return (await load((o) => adminCatalogListCommunes(provinceCode, o))).items;
}

function input(form: FormData): HtxInput {
  const picked = form.getAll('modules').map(String);
  const modules = MODULES.filter(
    (m) => picked.includes(m) || (CORE_MODULES as readonly ModuleKey[]).includes(m),
  );
  return {
    name: field(form, 'name') ?? '',
    registrationNo: field(form, 'registrationNo') ?? '',
    representative: field(form, 'representative') ?? '',
    representativePhone: field(form, 'representativePhone') ?? '',
    provinceCode: field(form, 'provinceCode') ?? '',
    communeCode: field(form, 'communeCode') ?? '',
    hamlet: field(form, 'hamlet') ?? null,
    streetAddress: field(form, 'streetAddress') ?? null,
    modules,
  };
}

/** Tạo hoặc sửa HTX (FN-06 B2, luồng phụ). Tạo xong vào trang HTX với thông báo bước tiếp (B3). */
export async function saveHtx(_prev: FormState, form: FormData): Promise<FormState> {
  const id = field(form, 'id');
  const opts = await adminAuth();
  let next: string;
  try {
    const body = input(form);
    if (id) {
      await adminHtxUpdate(id, body, opts);
      next = `/admin/htx/${id}?tab=profile&done=saved`;
    } else {
      const { data } = await adminHtxCreate(body, opts);
      next = `/admin/htx/${data.id}?done=created`;
    }
  } catch (err) {
    return formError(err);
  }
  redirect(next);
}

/** Ngừng hoạt động hoặc hoạt động lại (BR-04). */
export async function setHtxStatus(form: FormData): Promise<void> {
  const id = field(form, 'id') ?? '';
  const status = field(form, 'status') === 'active' ? 'active' : 'inactive';
  const opts = await adminAuth();
  try {
    await adminHtxSetStatus(id, { status }, opts);
  } catch (err) {
    formError(err);
  }
  redirect(
    `/admin/htx/${id}?tab=profile&done=${status === 'active' ? 'activated' : 'deactivated'}`,
  );
}
