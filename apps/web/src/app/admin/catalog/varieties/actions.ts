'use server';

import {
  adminCatalogCreateCrop,
  adminCatalogCreateCropGroup,
  adminCatalogCreateLivestock,
  adminCatalogCreateLivestockBreed,
  adminCatalogCreateVariety,
  adminCatalogDeleteCrop,
  adminCatalogDeleteCropGroup,
  adminCatalogDeleteLivestock,
  adminCatalogDeleteLivestockBreed,
  adminCatalogSetCropVisibility,
  adminCatalogSetLivestockBreedVisibility,
  adminCatalogSetLivestockVisibility,
  adminCatalogSetVarietyVisibility,
  adminCatalogUpdateCrop,
  adminCatalogUpdateCropGroup,
  adminCatalogUpdateLivestock,
  adminCatalogUpdateLivestockBreed,
  adminCatalogUpdateVariety,
} from '@htx/api-client';
import { redirect } from 'next/navigation';
import type { CropLifecycle, HarvestMode, SeasonKind, YieldUnit } from '@htx/shared';
import {
  type FormState,
  backTo,
  decimalErrors,
  decimalField,
  field,
  intField,
  mutate,
} from '@/lib/admin';

function varietyInput(form: FormData) {
  return {
    cropId: field(form, 'cropId') ?? '',
    name: field(form, 'name') ?? '',
    lifecycle: (field(form, 'lifecycle') ?? '') as CropLifecycle,
    growthDaysMin: intField(form, 'growthDaysMin'),
    growthDaysMax: intField(form, 'growthDaysMax'),
    seasonKinds: form.getAll('seasonKinds').map(String) as SeasonKind[],
    yieldUnit: (field(form, 'yieldUnit') ?? '') as YieldUnit,
    harvestMode: (field(form, 'harvestMode') ?? '') as HarvestMode,
    strawTonPerHa: decimalField(form, 'strawTonPerHa'),
  };
}

const LIST = '/admin/catalog/varieties';
const back = (form: FormData, done: string, name?: string) => backTo(LIST, form, done, name);

export async function saveVariety(_prev: FormState, form: FormData): Promise<FormState> {
  const errors = decimalErrors(form, ['strawTonPerHa']);
  if (errors) return { errors };
  const id = field(form, 'id');
  const input = varietyInput(form);
  const next = back(form, id ? 'saved' : 'created', input.name);
  return mutate(
    (o) => (id ? adminCatalogUpdateVariety(id, input, o) : adminCatalogCreateVariety(input, o)),
    next,
  );
}

export async function setVarietyHidden(form: FormData): Promise<void> {
  const id = field(form, 'id') ?? '';
  const hidden = field(form, 'hidden') === 'true';
  await mutate(
    (o) => adminCatalogSetVarietyVisibility(id, { hidden }, o),
    back(form, hidden ? 'hidden' : 'shown', field(form, 'name')),
  );
}

/** Thêm hoặc sửa cây trồng (FN-02); đổi nhóm bị chặn ở API khi cây đã có giống. */
export async function saveCrop(_prev: FormState, form: FormData): Promise<FormState> {
  const id = field(form, 'id');
  const input = { name: field(form, 'name') ?? '', cropGroup: field(form, 'cropGroup') ?? '' };
  const next = back(form, id ? 'cropSaved' : 'crop', input.name);
  return mutate(
    (o) => (id ? adminCatalogUpdateCrop(id, input, o) : adminCatalogCreateCrop(input, o)),
    next,
  );
}

export async function setCropHidden(form: FormData): Promise<void> {
  const id = field(form, 'id') ?? '';
  const hidden = field(form, 'hidden') === 'true';
  await mutate(
    (o) => adminCatalogSetCropVisibility(id, { hidden }, o),
    back(form, hidden ? 'cropHidden' : 'cropShown', field(form, 'name')),
  );
}

/** Xóa cây chưa dùng; nếu vừa có người dùng (API trả CONFLICT) thì quay lại với thông báo lỗi. */
export async function deleteCrop(form: FormData): Promise<void> {
  const id = field(form, 'id') ?? '';
  await mutate(
    (o) => adminCatalogDeleteCrop(id, o),
    back(form, 'cropDeleted', field(form, 'name')),
  );
  redirect(back(form, 'blocked'));
}

/** Thêm hoặc đổi tên nhóm cây (FN-02 B1, Q-17). */
export async function saveCropGroup(_prev: FormState, form: FormData): Promise<FormState> {
  const code = field(form, 'code');
  const name = field(form, 'name') ?? '';
  const next = back(form, code ? 'groupSaved' : 'group', name);
  return mutate(
    (o) =>
      code
        ? adminCatalogUpdateCropGroup(code, { name }, o)
        : adminCatalogCreateCropGroup({ name }, o),
    next,
  );
}

export async function deleteCropGroup(form: FormData): Promise<void> {
  const code = field(form, 'code') ?? '';
  await mutate(
    (o) => adminCatalogDeleteCropGroup(code, o),
    back(form, 'groupDeleted', field(form, 'name')),
  );
  redirect(back(form, 'blocked'));
}

/** Thêm hoặc đổi tên vật nuôi. */
export async function saveLivestock(_prev: FormState, form: FormData): Promise<FormState> {
  const id = field(form, 'id');
  const input = { name: field(form, 'name') ?? '' };
  const next = back(form, id ? 'livestockSaved' : 'livestock', input.name);
  return mutate(
    (o) => (id ? adminCatalogUpdateLivestock(id, input, o) : adminCatalogCreateLivestock(input, o)),
    next,
  );
}

export async function setLivestockHidden(form: FormData): Promise<void> {
  const id = field(form, 'id') ?? '';
  const hidden = field(form, 'hidden') === 'true';
  await mutate(
    (o) => adminCatalogSetLivestockVisibility(id, { hidden }, o),
    back(form, hidden ? 'livestockHidden' : 'livestockShown', field(form, 'name')),
  );
}

/** Xóa vật nuôi chưa dùng; vừa có giống hoặc quy trình (API trả CONFLICT) thì quay lại với thông báo lỗi. */
export async function deleteLivestock(form: FormData): Promise<void> {
  const id = field(form, 'id') ?? '';
  await mutate(
    (o) => adminCatalogDeleteLivestock(id, o),
    back(form, 'livestockDeleted', field(form, 'name')),
  );
  redirect(back(form, 'blocked'));
}

/** Thêm hoặc sửa giống vật nuôi: thời gian nuôi (ngày) và đơn vị xuất chuồng tấn hoặc kg. */
export async function saveBreed(_prev: FormState, form: FormData): Promise<FormState> {
  const id = field(form, 'id');
  const input = {
    livestockId: field(form, 'livestockId') ?? '',
    name: field(form, 'name') ?? '',
    raisingDaysMin: intField(form, 'raisingDaysMin'),
    raisingDaysMax: intField(form, 'raisingDaysMax'),
    yieldUnit: (field(form, 'yieldUnit') ?? '') as YieldUnit,
  };
  const next = back(form, id ? 'breedSaved' : 'breed', input.name);
  return mutate(
    (o) =>
      id
        ? adminCatalogUpdateLivestockBreed(id, input, o)
        : adminCatalogCreateLivestockBreed(input, o),
    next,
  );
}

export async function setBreedHidden(form: FormData): Promise<void> {
  const id = field(form, 'id') ?? '';
  const hidden = field(form, 'hidden') === 'true';
  await mutate(
    (o) => adminCatalogSetLivestockBreedVisibility(id, { hidden }, o),
    back(form, hidden ? 'breedHidden' : 'breedShown', field(form, 'name')),
  );
}

export async function deleteBreed(form: FormData): Promise<void> {
  const id = field(form, 'id') ?? '';
  await mutate(
    (o) => adminCatalogDeleteLivestockBreed(id, o),
    back(form, 'breedDeleted', field(form, 'name')),
  );
  redirect(back(form, 'blocked'));
}
