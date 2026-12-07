'use server';

import {
  adminCatalogCreateCrop,
  adminCatalogCreateVariety,
  adminCatalogSetVarietyVisibility,
  adminCatalogUpdateVariety,
} from '@htx/api-client';
import type { CropGroup, CropLifecycle, HarvestMode, SeasonKind, YieldUnit } from '@htx/shared';
import { type FormState, backTo, decimalField, field, intField, mutate } from '@/lib/admin';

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

export async function createCrop(_prev: FormState, form: FormData): Promise<FormState> {
  const input = {
    name: field(form, 'name') ?? '',
    cropGroup: (field(form, 'cropGroup') ?? '') as CropGroup,
  };
  return mutate((o) => adminCatalogCreateCrop(input, o), back(form, 'crop', input.name));
}
