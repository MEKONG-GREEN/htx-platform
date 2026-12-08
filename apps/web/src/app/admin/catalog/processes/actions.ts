'use server';

import { redirect } from 'next/navigation';
import {
  adminCatalogCloseProcess,
  adminCatalogCreateProcess,
  adminCatalogGetProcess,
  adminCatalogPublishProcess,
  adminCatalogSaveProcessContent,
  adminDataFeedbackSeen,
  type ProcessStage,
  type ProcessStep,
  type ProcessStepMaterial,
} from '@htx/api-client';
import { vi } from '@htx/shared';
import { type FormState, adminAuth, field, formError, href, intField, mutate } from '@/lib/admin';

const LIST = '/admin/catalog/processes';

export async function createProcess(_prev: FormState, form: FormData): Promise<FormState> {
  const opts = await adminAuth();
  const input = {
    code: field(form, 'code') ?? '',
    cropId: field(form, 'cropId') ?? '',
    varietyId: field(form, 'varietyId'),
    stages: (field(form, 'stages') ?? '')
      .split('\n')
      .map((s) => s.trim())
      .filter(Boolean),
  };
  let id: string;
  try {
    id = (await adminCatalogCreateProcess(input, opts)).data.id;
  } catch (err) {
    return formError(err);
  }
  redirect(href(`${LIST}/${id}`, { done: 'created' }));
}

export async function publishProcess(form: FormData): Promise<void> {
  const id = field(form, 'id') ?? '';
  await mutate(
    (o) => adminCatalogPublishProcess(id, o),
    href(`${LIST}/${id}`, { done: 'published' }),
  );
}

export async function closeProcess(form: FormData): Promise<void> {
  const id = field(form, 'id') ?? '';
  await mutate((o) => adminCatalogCloseProcess(id, o), href(`${LIST}/${id}`, { done: 'closed' }));
}

/** Bỏ các trường chỉ để hiển thị trước khi gửi lại nội dung. */
function clean(stages: ProcessStage[]): ProcessStage[] {
  return stages.map((st) => ({
    name: st.name,
    steps: st.steps.map((s) => ({
      name: s.name,
      dayOffset: s.dayOffset,
      machineTypeId: s.machineTypeId,
      photoRequired: s.photoRequired,
      guide: s.guide,
      materials: s.materials.map((m) => ({ materialId: m.materialId, qtyPerHa: m.qtyPerHa })),
    })),
  }));
}

/**
 * Lưu một bước (thêm, sửa, xóa) bằng cách gửi lại toàn bộ nội dung bản mới nhất kèm baseVersion. Bản nháp thì sửa
 * tại chỗ; bản đã phát hành thì API tạo bản mới, kế hoạch đang chạy giữ bản cũ (FN-05 BR-01).
 */
export async function saveStep(_prev: FormState, form: FormData): Promise<FormState> {
  const opts = await adminAuth();
  const id = field(form, 'id') ?? '';
  const baseVersion = intField(form, 'baseVersion') ?? 0;
  const fromStage = intField(form, 'fromStage');
  const fromStep = intField(form, 'fromStep');
  const remove = field(form, 'remove') === '1';

  let detail;
  try {
    detail = (await adminCatalogGetProcess(id, opts)).data;
  } catch (err) {
    return formError(err);
  }
  if (detail.version !== baseVersion) return { message: vi.error.CONFLICT };
  const stages = clean(detail.stages);
  if (fromStage !== undefined && fromStep !== undefined)
    stages[fromStage]?.steps.splice(fromStep, 1);

  let target = { stage: -1, step: -1 };
  if (!remove) {
    let materials: ProcessStepMaterial[];
    try {
      materials = JSON.parse(field(form, 'materials') ?? '[]') as ProcessStepMaterial[];
    } catch {
      materials = [];
    }
    const step: ProcessStep = {
      name: field(form, 'name') ?? '',
      dayOffset: intField(form, 'dayOffset') ?? -1,
      machineTypeId: field(form, 'machineTypeId'),
      photoRequired: field(form, 'photoRequired') === 'true',
      guide: field(form, 'guide') ?? '',
      materials: materials.map((m) => ({
        materialId: m.materialId,
        qtyPerHa: m.qtyPerHa.trim().replace(',', '.'),
      })),
    };
    const si = intField(form, 'stage') ?? 0;
    const steps = stages[si]?.steps;
    if (!steps) return { errors: { stage: vi.catalog.process.stage } };
    // Giữ chỗ cũ nếu không đổi giai đoạn; đổi giai đoạn thì xếp theo ngày thứ.
    let at =
      si === fromStage && fromStep !== undefined
        ? fromStep
        : steps.findIndex((s) => s.dayOffset > step.dayOffset);
    if (at < 0 || at > steps.length) at = steps.length;
    steps.splice(at, 0, step);
    target = { stage: si, step: at };
  }

  let saved;
  try {
    saved = (await adminCatalogSaveProcessContent(id, { baseVersion, stages }, opts)).data;
  } catch (err) {
    const state = formError(err);
    const prefix = `stages[${target.stage}].steps[${target.step}].`;
    const errors: Record<string, string> = {};
    for (const [k, v] of Object.entries(state.errors ?? {})) {
      if (k.startsWith(prefix)) {
        const rest = k.slice(prefix.length);
        errors[rest.startsWith('materials') ? 'materials' : rest] = v;
      } else if (k === `stages[${target.stage}].name` || k === 'stages') {
        errors.stage = v;
      }
    }
    return Object.keys(errors).length
      ? { errors, message: state.message }
      : { message: state.message };
  }
  redirect(
    href(`${LIST}/${id}`, {
      done: saved.published && saved.version > baseVersion ? 'version' : 'draft',
      v: saved.version,
    }),
  );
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
