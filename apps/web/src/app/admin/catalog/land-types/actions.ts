'use server';

import {
  adminCatalogCreateLandType,
  adminCatalogSetLandTypeVisibility,
  adminCatalogUpdateLandType,
} from '@htx/api-client';
import { type FormState, backTo, field, mutate } from '@/lib/admin';

const LIST = '/admin/catalog/land-types';

export async function saveLandType(_prev: FormState, form: FormData): Promise<FormState> {
  const id = field(form, 'id');
  const input = { name: field(form, 'name') ?? '' };
  return mutate(
    (o) => (id ? adminCatalogUpdateLandType(id, input, o) : adminCatalogCreateLandType(input, o)),
    backTo(LIST, form, id ? 'saved' : 'created', input.name),
  );
}

export async function setLandTypeHidden(form: FormData): Promise<void> {
  const id = field(form, 'id') ?? '';
  const hidden = field(form, 'hidden') === 'true';
  await mutate(
    (o) => adminCatalogSetLandTypeVisibility(id, { hidden }, o),
    backTo(LIST, form, hidden ? 'hidden' : 'shown', field(form, 'name')),
  );
}
