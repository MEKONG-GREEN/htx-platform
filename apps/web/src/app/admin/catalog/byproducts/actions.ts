'use server';

import {
  adminCatalogCreateByproduct,
  adminCatalogCreateByproductPrice,
  adminCatalogSaveByproductParams,
  adminCatalogSetByproductVisibility,
  adminCatalogUpdateByproduct,
} from '@htx/api-client';
import type { DeliveryPoint } from '@htx/shared';
import {
  type FormState,
  backTo,
  decimalErrors,
  decimalField,
  field,
  intField,
  moneyField,
  mutate,
} from '@/lib/admin';

const LIST = '/admin/catalog/byproducts';

export async function saveByproduct(_prev: FormState, form: FormData): Promise<FormState> {
  const id = field(form, 'id');
  const input = {
    name: field(form, 'name') ?? '',
    sourceGroup: field(form, 'sourceGroup') ?? '',
    unit: field(form, 'unit') ?? '',
  };
  return mutate(
    (o) => (id ? adminCatalogUpdateByproduct(id, input, o) : adminCatalogCreateByproduct(input, o)),
    backTo(LIST, form, 'saved', input.name),
  );
}

export async function setByproductHidden(form: FormData): Promise<void> {
  const id = field(form, 'id') ?? '';
  const hidden = field(form, 'hidden') === 'true';
  await mutate(
    (o) => adminCatalogSetByproductVisibility(id, { hidden }, o),
    backTo(LIST, form, 'saved', field(form, 'name')),
  );
}

/** Lưu thông số kiểm mẫu mới; thông số cũ giữ làm lịch sử (FN-04). */
export async function saveParams(_prev: FormState, form: FormData): Promise<FormState> {
  const errors = decimalErrors(form, [
    'unitWeightMinKg',
    'unitWeightMaxKg',
    'avgKgPerUnit',
    'equivalencePct',
  ]);
  if (errors) return { errors };
  const id = field(form, 'id') ?? '';
  const input = {
    unitWeightMinKg: decimalField(form, 'unitWeightMinKg') ?? '',
    unitWeightMaxKg: decimalField(form, 'unitWeightMaxKg') ?? '',
    avgKgPerUnit: decimalField(form, 'avgKgPerUnit'),
    equivalencePct: decimalField(form, 'equivalencePct'),
    minSamples: intField(form, 'minSamples'),
  };
  return mutate(
    (o) => adminCatalogSaveByproductParams(id, input, o),
    backTo(LIST, form, 'params', field(form, 'name')),
  );
}

export async function createPrice(_prev: FormState, form: FormData): Promise<FormState> {
  const input = {
    byproductId: field(form, 'byproductId') ?? '',
    provinceCode: field(form, 'provinceCode') ?? '',
    deliveryPoint: (field(form, 'deliveryPoint') ?? '') as DeliveryPoint,
    price: moneyField(form, 'price') ?? '',
    effectiveOn: field(form, 'effectiveOn') ?? '',
    marketMin: moneyField(form, 'marketMin'),
    marketMax: moneyField(form, 'marketMax'),
  };
  return mutate((o) => adminCatalogCreateByproductPrice(input, o), backTo(LIST, form, 'price'));
}
