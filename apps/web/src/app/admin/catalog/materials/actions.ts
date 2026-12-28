'use server';

import {
  adminCatalogCreateMachineType,
  adminCatalogCreateMaterial,
  adminCatalogSetMachineTypeVisibility,
  adminCatalogSetMaterialVisibility,
  adminCatalogUpdateMachineType,
  adminCatalogUpdateMaterial,
} from '@htx/api-client';
import type { FarmingStage, MachineDomain, MaterialGroup, WorkUnit } from '@htx/shared';
import { type FormState, backTo, decimalField, field, moneyField, mutate } from '@/lib/admin';

const LIST = '/admin/catalog/materials';

/** Số kg nhập "1.000" là một nghìn (dấu chấm hàng nghìn), không phải 1; số lẻ dùng dấu phẩy. */
function kgField(form: FormData, name: string): string | undefined {
  const v = decimalField(form, name);
  return v && /^[1-9]\d{0,2}(\.\d{3})+$/.test(field(form, name) ?? '') ? v.replace(/\./g, '') : v;
}

export async function saveMaterial(_prev: FormState, form: FormData): Promise<FormState> {
  const id = field(form, 'id');
  const kgPerUnit = kgField(form, 'kgPerUnit');
  const input = {
    name: field(form, 'name') ?? '',
    group: (field(form, 'group') ?? '') as MaterialGroup,
    unit: field(form, 'unit') ?? '',
    referencePrice: moneyField(form, 'referencePrice'),
    minStock: decimalField(form, 'minStock'),
    kgPerUnit,
    // Để trống ô là xóa số cũ; form không có ô này thì API giữ số cũ.
    clearKgPerUnit: id && form.has('kgPerUnit') && !kgPerUnit ? true : undefined,
  };
  return mutate(
    (o) => (id ? adminCatalogUpdateMaterial(id, input, o) : adminCatalogCreateMaterial(input, o)),
    backTo(LIST, form, id ? 'saved' : 'created', input.name),
  );
}

export async function saveMachineType(_prev: FormState, form: FormData): Promise<FormState> {
  const id = field(form, 'id');
  const domain = (field(form, 'domain') ?? '') as MachineDomain;
  // Máy Chăn nuôi không chọn nhóm cây (API bỏ qua nhóm cây của máy Chăn nuôi).
  const groups = domain === 'livestock' ? [] : form.getAll('cropGroups').map(String);
  const allCrops = groups.includes('all');
  const input = {
    name: field(form, 'name') ?? '',
    domain,
    farmingStage: (field(form, 'farmingStage') ?? '') as FarmingStage,
    allCrops,
    cropGroups: allCrops ? [] : groups,
    workUnit: (field(form, 'workUnit') ?? '') as WorkUnit,
  };
  return mutate(
    (o) =>
      id ? adminCatalogUpdateMachineType(id, input, o) : adminCatalogCreateMachineType(input, o),
    backTo(LIST, form, 'machine', input.name),
  );
}

export async function setHidden(form: FormData): Promise<void> {
  const id = field(form, 'id') ?? '';
  const hidden = field(form, 'hidden') === 'true';
  const machine = field(form, 'kind') === 'machine';
  await mutate(
    (o) =>
      machine
        ? adminCatalogSetMachineTypeVisibility(id, { hidden }, o)
        : adminCatalogSetMaterialVisibility(id, { hidden }, o),
    backTo(LIST, form, hidden ? 'hidden' : 'shown', field(form, 'name')),
  );
}
