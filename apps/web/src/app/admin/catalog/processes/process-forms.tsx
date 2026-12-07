'use client';

import { useState } from 'react';
import type { MachineType, Material, ProcessStep } from '@htx/api-client';
import { vi } from '@htx/shared';
import {
  Chips,
  DangerZone,
  DrawerFooter,
  ErrorBanner,
  Field,
  FormGrid,
  Input,
  Select,
  Strip,
  dangerButton,
  useDrawerForm,
} from '@/components/admin/form';
import { createProcess, saveStep } from './actions';

const t = vi.catalog.process;

/** Soạn quy trình mới: mã, cây, giống (tùy chọn), các giai đoạn. Tạo xong là bản nháp 1. */
export function NewProcessForm({
  crops,
  varieties,
  cancelHref,
}: {
  crops: { id: string; name: string }[];
  varieties: { id: string; name: string; cropId: string }[];
  cancelHref: string;
}) {
  const { state, onSubmit, pending } = useDrawerForm(createProcess);
  const [cropId, setCropId] = useState('');
  const err = state.errors ?? {};
  const stageErr = Object.entries(err).find(([k]) => k.startsWith('stages'))?.[1];
  return (
    <form onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
      <ErrorBanner errors={state.errors} message={state.message} />
      <Strip>{t.hint}</Strip>
      <FormGrid>
        <Field label={t.code} required wide error={err.code} htmlFor="code">
          <Input name="code" placeholder={t.codePh} bad={!!err.code} />
        </Field>
        <Field label={t.crop} required error={err.cropId} htmlFor="cropId">
          <Select
            name="cropId"
            placeholder={vi.admin.choose}
            options={crops.map((c) => ({ value: c.id, label: c.name }))}
            bad={!!err.cropId}
            onChange={setCropId}
          />
        </Field>
        <Field label={t.variety} error={err.varietyId} htmlFor="varietyId">
          <Select
            key={cropId}
            name="varietyId"
            placeholder={t.anyVariety}
            options={varieties
              .filter((v) => v.cropId === cropId)
              .map((v) => ({ value: v.id, label: v.name }))}
            bad={!!err.varietyId}
          />
        </Field>
        <Field label={t.stages} required wide error={stageErr} hint={t.stagesHint} htmlFor="stages">
          <textarea
            id="stages"
            name="stages"
            rows={5}
            defaultValue={t.stagesDefault}
            className={`adm-inp py-2.5 ${stageErr ? 'adm-inp-bad' : ''}`}
          />
        </Field>
      </FormGrid>
      <DrawerFooter cancelHref={cancelHref} saveLabel={t.saveNew} pending={pending} />
    </form>
  );
}

interface MatRow {
  materialId: string;
  qtyPerHa: string;
}

/**
 * Sửa hoặc thêm một bước: tên, giai đoạn, ngày thứ (tính từ ngày bắt đầu kế hoạch, BR-04), vật tư gợi ý kèm định
 * mức/ha, loại máy gợi ý, bắt buộc chụp ảnh, hướng dẫn (bắt buộc).
 */
export function StepForm({
  processId,
  baseVersion,
  published,
  stages,
  stageIndex,
  stepIndex,
  step,
  materials,
  machines,
  cancelHref,
}: {
  processId: string;
  baseVersion: number;
  published: boolean;
  stages: string[];
  stageIndex: number;
  stepIndex?: number;
  step?: ProcessStep;
  materials: Material[];
  machines: MachineType[];
  cancelHref: string;
}) {
  const { state, action, onSubmit, pending } = useDrawerForm(saveStep);
  const [rows, setRows] = useState<MatRow[]>(
    step?.materials.map((m) => ({
      materialId: m.materialId,
      qtyPerHa: m.qtyPerHa.replace('.', ','),
    })) ?? [],
  );
  const err = state.errors ?? {};
  const editing = step !== undefined && stepIndex !== undefined;
  const common = (
    <>
      <input type="hidden" name="id" value={processId} />
      <input type="hidden" name="baseVersion" value={baseVersion} />
      {editing ? (
        <>
          <input type="hidden" name="fromStage" value={stageIndex} />
          <input type="hidden" name="fromStep" value={stepIndex} />
        </>
      ) : null}
    </>
  );
  const unitOf = (id: string) => materials.find((m) => m.id === id)?.unit;
  return (
    <>
      <form id="step" onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
        {common}
        <input
          type="hidden"
          name="materials"
          value={JSON.stringify(rows.filter((r) => r.materialId))}
        />
        <ErrorBanner errors={state.errors} message={state.message} />
        <Strip grey>{published ? t.publishedNote(baseVersion) : t.draftNote}</Strip>
        <FormGrid>
          <Field label={t.stepName} required wide error={err.name} htmlFor="name">
            <Input
              name="name"
              defaultValue={step?.name}
              placeholder={t.stepNamePh}
              bad={!!err.name}
            />
          </Field>
          <Field label={t.stage} required error={err.stage} htmlFor="stage">
            <Select
              name="stage"
              defaultValue={String(stageIndex)}
              options={stages.map((s, i) => ({ value: String(i), label: s }))}
              bad={!!err.stage}
            />
          </Field>
          <Field label={t.dayOffset} required error={err.dayOffset} htmlFor="dayOffset">
            <Input
              name="dayOffset"
              inputMode="numeric"
              defaultValue={step?.dayOffset}
              unit={t.dayOffsetUnit}
              bad={!!err.dayOffset}
            />
          </Field>
          <Field label={t.materials} wide error={err.materials}>
            <div className="flex flex-col gap-2">
              {rows.map((r, i) => (
                <div key={i} className="grid grid-cols-[1fr_180px_auto] items-center gap-2">
                  <select
                    aria-label={t.materials}
                    value={r.materialId}
                    onChange={(e) =>
                      setRows(
                        rows.map((x, j) => (j === i ? { ...x, materialId: e.target.value } : x)),
                      )
                    }
                    className={`adm-inp ${err.materials ? 'adm-inp-bad' : ''}`}
                  >
                    <option value="">{vi.admin.choose}</option>
                    {materials.map((m) => (
                      <option key={m.id} value={m.id}>
                        {m.name}
                      </option>
                    ))}
                  </select>
                  <div
                    className={`adm-inp flex items-center gap-2 ${err.materials ? 'adm-inp-bad' : ''}`}
                  >
                    <input
                      aria-label={t.qtyPerHa}
                      inputMode="decimal"
                      value={r.qtyPerHa}
                      placeholder={t.qtyPerHa}
                      onChange={(e) =>
                        setRows(
                          rows.map((x, j) => (j === i ? { ...x, qtyPerHa: e.target.value } : x)),
                        )
                      }
                      className="min-w-0 flex-1 bg-transparent py-2.5 outline-none"
                    />
                    <span className="flex-none text-text-muted">
                      {unitOf(r.materialId) ? `${unitOf(r.materialId)}/ha` : ''}
                    </span>
                  </div>
                  <button
                    type="button"
                    className="adm-link cursor-pointer text-[13px]"
                    onClick={() => setRows(rows.filter((_, j) => j !== i))}
                  >
                    {t.removeMaterial}
                  </button>
                </div>
              ))}
              <button
                type="button"
                className="adm-link cursor-pointer self-start text-[13px]"
                onClick={() => setRows([...rows, { materialId: '', qtyPerHa: '' }])}
              >
                {t.addMaterial}
              </button>
            </div>
          </Field>
          <Field label={t.machine} error={err.machineTypeId} htmlFor="machineTypeId">
            <Select
              name="machineTypeId"
              defaultValue={step?.machineTypeId}
              placeholder={t.noMachine}
              options={machines.map((m) => ({ value: m.id, label: m.name }))}
              bad={!!err.machineTypeId}
            />
          </Field>
          <Field label={t.photoRequired}>
            <Chips
              name="photoRequired"
              defaultValue={step?.photoRequired ? 'true' : 'false'}
              options={[
                { value: 'true', label: vi.admin.yes },
                { value: 'false', label: vi.admin.no },
              ]}
            />
          </Field>
          <Field label={t.guide} required wide error={err.guide} htmlFor="guide">
            <textarea
              id="guide"
              name="guide"
              rows={3}
              defaultValue={step?.guide}
              placeholder={t.guidePh}
              className={`adm-inp py-2.5 ${err.guide ? 'adm-inp-bad' : ''}`}
            />
          </Field>
          {editing ? (
            <DangerZone note={t.delStepNote}>
              <button type="submit" form="step-delete" className={dangerButton}>
                {t.delStep}
              </button>
            </DangerZone>
          ) : null}
        </FormGrid>
      </form>
      {editing ? (
        <form id="step-delete" action={action} hidden>
          {common}
          <input type="hidden" name="remove" value="1" />
        </form>
      ) : null}
      <DrawerFooter
        cancelHref={cancelHref}
        saveLabel={published ? t.save : t.saveDraft}
        pending={pending}
        form="step"
      />
    </>
  );
}
