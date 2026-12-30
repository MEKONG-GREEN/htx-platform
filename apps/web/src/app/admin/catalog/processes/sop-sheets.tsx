'use client';

import { type FormEvent, type ReactNode, useId, useState } from 'react';
import type {
  MachineType,
  Material,
  ProcessDayRef,
  ProcessStage,
  ProcessStep,
  ProcessStepKind,
} from '@htx/api-client';
import { ENUMS, formatStageDays, vi } from '@htx/shared';
import { Chips, ErrorBanner, Field, FormGrid, Input, Select } from '@/components/admin/form';
import { useDialogFocus } from '@/components/admin/use-dialog-focus';
import { parseDay } from './sop-content';

const t = vi.catalog.process;

/** Lỗi theo trường; trả về từ onSave khi API từ chối. */
export type FieldErrors = Record<string, string>;

/** Panel bên phải của trình sửa (giống drawer Admin) đóng bằng nút, Esc hoặc bấm nền mờ. */
function Sheet({
  title,
  sub,
  onClose,
  children,
}: {
  title: string;
  sub?: string;
  onClose: () => void;
  children: ReactNode;
}) {
  const titleId = useId();
  const panelRef = useDialogFocus<HTMLDivElement>(onClose);
  return (
    <>
      <button
        type="button"
        tabIndex={-1}
        aria-hidden="true"
        onClick={onClose}
        className="fixed inset-0 z-40 cursor-default bg-sidebar/40"
      />
      <div
        ref={panelRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        tabIndex={-1}
        className="fixed top-0 right-0 bottom-0 z-50 flex w-[620px] max-w-full flex-col bg-surface shadow-xl outline-none"
      >
        <div className="flex h-[72px] flex-none items-center gap-3 border-b border-divider px-6">
          <div className="flex flex-1 flex-col leading-tight">
            <b id={titleId} className="text-lg">
              {title}
            </b>
            {sub ? <small className="text-xs text-text-muted">{sub}</small> : null}
          </div>
          <button
            type="button"
            onClick={onClose}
            className="flex size-9 cursor-pointer items-center justify-center rounded-md border-[1.5px] border-border text-lg text-text-muted"
            aria-label={vi.admin.close}
          >
            ×
          </button>
        </div>
        {children}
      </div>
    </>
  );
}

function Footer({
  onClose,
  saveLabel,
  pending,
}: {
  onClose: () => void;
  saveLabel: string;
  pending: boolean;
}) {
  return (
    <div className="flex flex-none justify-end gap-2.5 border-t border-divider px-6 py-3.5">
      <button type="button" onClick={onClose} className="adm-btn-sec">
        {vi.common.cancel}
      </button>
      <button type="submit" className="adm-btn" disabled={pending}>
        {pending ? vi.common.loading : saveLabel}
      </button>
    </div>
  );
}

/** Gửi form của sheet: kiểm ở trình duyệt, rồi chờ onSave; lỗi thì giữ sheet mở, tô đỏ trường lỗi. */
function useSheetSubmit<T>(
  read: (form: FormData) => { value?: T; errors: FieldErrors },
  onSave: (value: T) => Promise<FieldErrors | undefined>,
) {
  const [errors, setErrors] = useState<FieldErrors>({});
  const [pending, setPending] = useState(false);
  const onSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const { value, errors: local } = read(new FormData(e.currentTarget));
    if (value === undefined || Object.keys(local).length) {
      setErrors(local);
      return;
    }
    setPending(true);
    try {
      setErrors((await onSave(value)) ?? {});
    } catch {
      setErrors({ _form: vi.error.INTERNAL_ERROR });
    } finally {
      setPending(false);
    }
  };
  return { errors, pending, onSubmit };
}

/** Banner lỗi đầu sheet; khóa _form là lỗi chung không gắn với trường nào. */
function SheetErrors({ errors }: { errors: FieldErrors }) {
  const { _form: message, ...fields } = errors;
  return <ErrorBanner errors={fields} message={message} />;
}

const text = (form: FormData, name: string) => {
  const v = form.get(name);
  return typeof v === 'string' ? v.trim() : '';
};

/** Tên quy trình và tên mốc gốc. */
export function InfoSheet({
  name,
  anchor,
  busy,
  onClose,
  onSave,
}: {
  name: string;
  anchor: string;
  /** Trình sửa đang lưu thao tác khác: khóa nút lưu để không gửi chồng. */
  busy: boolean;
  onClose: () => void;
  onSave: (v: { name: string; anchorName: string }) => Promise<FieldErrors | undefined>;
}) {
  const { errors, pending, onSubmit } = useSheetSubmit((form) => {
    const v = { name: text(form, 'name'), anchorName: text(form, 'anchorName') };
    const e: FieldErrors = {};
    if (!v.name) e.name = vi.common.required;
    if (!v.anchorName) e.anchorName = vi.common.required;
    return { value: v, errors: e };
  }, onSave);
  return (
    <Sheet title={t.infoTitle} onClose={onClose}>
      <form onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
        <SheetErrors errors={errors} />
        <FormGrid>
          <Field label={t.name} required wide error={errors.name} htmlFor="name">
            <Input name="name" defaultValue={name} placeholder={t.namePh} bad={!!errors.name} />
          </Field>
          <Field
            label={t.anchor}
            required
            wide
            error={errors.anchorName}
            hint={t.anchorHint}
            htmlFor="anchorName"
          >
            <Input
              name="anchorName"
              defaultValue={anchor}
              placeholder={t.anchorPh}
              bad={!!errors.anchorName}
            />
          </Field>
        </FormGrid>
        <Footer onClose={onClose} saveLabel={vi.admin.saveChanges} pending={pending || busy} />
      </form>
    </Sheet>
  );
}

/** Thêm, sửa giai đoạn: tên, khoảng ngày (tùy chọn) tính từ mốc gốc. */
export function StageSheet({
  stage,
  defaultName,
  anchor,
  busy,
  onClose,
  onSave,
}: {
  stage?: ProcessStage;
  defaultName: string;
  anchor: string;
  busy: boolean;
  onClose: () => void;
  onSave: (v: Pick<ProcessStage, 'name' | 'dayFrom' | 'dayTo'>) => Promise<FieldErrors | undefined>;
}) {
  const { errors, pending, onSubmit } = useSheetSubmit((form) => {
    const name = text(form, 'name');
    const dayFrom = parseDay(text(form, 'dayFrom'));
    const dayTo = parseDay(text(form, 'dayTo'));
    const e: FieldErrors = {};
    if (!name) e.name = vi.common.required;
    if (Number.isNaN(dayFrom)) e.dayFrom = t.needInt;
    if (Number.isNaN(dayTo)) e.dayTo = t.needInt;
    if (dayFrom === undefined && dayTo !== undefined) e.dayFrom = t.stageNeedFrom;
    if (dayFrom !== undefined && dayTo !== undefined && dayTo < dayFrom) e.dayTo = t.toAfterFrom;
    const usesWindow = stage?.steps.some((s) => s.dayRef === 'stage');
    if (usesWindow && dayFrom === undefined) e.dayFrom = t.stageWindowUsed;
    return { value: { name, dayFrom, dayTo }, errors: e };
  }, onSave);
  return (
    <Sheet
      title={stage ? t.stageTitle : t.stageTitleNew}
      sub={t.anchorLine(anchor)}
      onClose={onClose}
    >
      <form onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
        <SheetErrors errors={errors} />
        <FormGrid>
          <Field label={t.stageName} required wide error={errors.name} htmlFor="name">
            <Input
              name="name"
              defaultValue={stage?.name ?? defaultName}
              placeholder={t.stageNamePh}
              bad={!!errors.name}
            />
          </Field>
          <p className="md:col-span-2 -mb-1 text-[13px] font-bold">{t.stageWindow}</p>
          <Field label={t.from} error={errors.dayFrom} htmlFor="dayFrom">
            <Input
              name="dayFrom"
              inputMode="numeric"
              defaultValue={stage?.dayFrom}
              bad={!!errors.dayFrom}
            />
          </Field>
          <Field label={t.toStage} error={errors.dayTo} htmlFor="dayTo">
            <Input
              name="dayTo"
              inputMode="numeric"
              defaultValue={stage?.dayTo}
              bad={!!errors.dayTo}
            />
          </Field>
          <p className="md:col-span-2 -mt-1 text-xs text-text-muted">{t.stageWindowHint}</p>
        </FormGrid>
        <Footer
          onClose={onClose}
          saveLabel={stage ? vi.admin.saveChanges : t.addStage.replace('+ ', '')}
          pending={pending || busy}
        />
      </form>
    </Sheet>
  );
}

interface MatRow {
  materialId: string;
  qtyPerHa: string;
}

const DAY_REFS: readonly ProcessDayRef[] = ENUMS.processDayRef;
const KINDS: readonly ProcessStepKind[] = ENUMS.processStepKind;

/** Đọc việc từ form; kiểm tên, hướng dẫn, khoảng ngày, vật tư ở trình duyệt trước khi gửi. */
function readStep(form: FormData, ref: ProcessDayRef, rows: MatRow[]) {
  const e: FieldErrors = {};
  const name = text(form, 'name');
  const guide = text(form, 'guide');
  const usesDays = ref !== 'none' && ref !== 'stage';
  const from = usesDays ? parseDay(text(form, 'dayOffset')) : 0;
  const to = usesDays ? parseDay(text(form, 'dayTo')) : undefined;
  if (!name) e.name = vi.common.required;
  if (!guide) e.guide = vi.common.required;
  if (from === undefined || Number.isNaN(from)) e.dayOffset = t.needInt;
  if (Number.isNaN(to)) e.dayTo = t.needInt;
  if (from !== undefined && to !== undefined && to < from) e.dayTo = t.toAfterFrom;
  const materials = rows
    .filter((r) => r.materialId)
    .map((r) => ({ materialId: r.materialId, qtyPerHa: r.qtyPerHa.trim().replace(',', '.') }));
  const machine = text(form, 'machineTypeId');
  const step: ProcessStep = {
    name,
    kind: text(form, 'kind') as ProcessStepKind,
    dayRef: ref,
    dayOffset: from ?? 0,
    dayTo: to,
    machineTypeId: machine || undefined,
    photoRequired: text(form, 'photoRequired') === 'true',
    guide,
    materials,
  };
  return { value: step, errors: e };
}

/**
 * Thêm, sửa việc: tên, loại việc, tính ngày theo (mốc gốc, ngày thu hoạch dự kiến, thực tế, theo giai đoạn, không
 * ngày), Từ, Đến, vật tư - liều khuyến cáo, loại máy, bắt buộc ảnh, hướng dẫn.
 */
export function StepSheet({
  step,
  stage,
  anchor,
  materials,
  machines,
  busy,
  onClose,
  onSave,
}: {
  step?: ProcessStep;
  stage: ProcessStage;
  anchor: string;
  materials: Material[];
  machines: MachineType[];
  busy: boolean;
  onClose: () => void;
  onSave: (step: ProcessStep) => Promise<FieldErrors | undefined>;
}) {
  const hasWindow = stage.dayFrom !== undefined && stage.dayFrom !== null;
  const [ref, setRef] = useState<ProcessDayRef>(step?.dayRef ?? 'start');
  const [rows, setRows] = useState<MatRow[]>(
    step?.materials.map((m) => ({
      materialId: m.materialId,
      qtyPerHa: m.qtyPerHa.replace('.', ','),
    })) ?? [],
  );
  const { errors, pending, onSubmit } = useSheetSubmit((form) => readStep(form, ref, rows), onSave);
  const refLabels = vi.catalog.processDayRef(anchor);
  const refOptions = DAY_REFS.map((r) => ({
    value: r,
    label:
      r === 'stage'
        ? hasWindow
          ? t.stageRefOn(formatStageDays(stage.dayFrom, stage.dayTo))
          : t.stageRefOff
        : refLabels[r],
    disabled: r === 'stage' && !hasWindow,
  }));
  const unitOf = (id: string) => materials.find((m) => m.id === id)?.unit;
  const usesDays = ref !== 'none' && ref !== 'stage';
  return (
    <Sheet title={step ? t.stepTitle : t.stepTitleNew} sub={stage.name} onClose={onClose}>
      <form onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
        <SheetErrors errors={errors} />
        <FormGrid>
          <Field label={t.stepName} required wide error={errors.name} htmlFor="name">
            <Input
              name="name"
              defaultValue={step?.name}
              placeholder={t.stepNamePh}
              bad={!!errors.name}
            />
          </Field>
          <Field label={t.kind} required error={errors.kind} htmlFor="kind">
            <Select
              name="kind"
              defaultValue={step?.kind ?? 'other'}
              options={KINDS.map((k) => ({ value: k, label: vi.catalog.processStepKind[k] }))}
              bad={!!errors.kind}
            />
          </Field>
          <Field label={t.dayRef} required error={errors.dayRef} htmlFor="dayRef">
            <select
              id="dayRef"
              name="dayRef"
              value={ref}
              onChange={(e) => setRef(e.target.value as ProcessDayRef)}
              aria-invalid={!!errors.dayRef || undefined}
              className={`adm-inp ${errors.dayRef ? 'adm-inp-bad' : ''}`}
            >
              {refOptions.map((o) => (
                <option key={o.value} value={o.value} disabled={o.disabled}>
                  {o.label}
                </option>
              ))}
            </select>
          </Field>
          {usesDays ? (
            <>
              <Field label={t.from} required error={errors.dayOffset} htmlFor="dayOffset">
                <Input
                  name="dayOffset"
                  inputMode="numeric"
                  defaultValue={step?.dayOffset ?? 0}
                  bad={!!errors.dayOffset}
                />
              </Field>
              <Field label={t.to} error={errors.dayTo} htmlFor="dayTo">
                <Input
                  name="dayTo"
                  inputMode="numeric"
                  defaultValue={step?.dayTo}
                  bad={!!errors.dayTo}
                />
              </Field>
            </>
          ) : null}
          <Field label={t.materials} wide error={errors.materials}>
            <MaterialRows
              rows={rows}
              setRows={setRows}
              materials={materials}
              unitOf={unitOf}
              bad={!!errors.materials}
            />
          </Field>
          <Field label={t.machine} error={errors.machineTypeId} htmlFor="machineTypeId">
            <Select
              name="machineTypeId"
              defaultValue={step?.machineTypeId}
              placeholder={t.noMachine}
              options={machines.map((m) => ({ value: m.id, label: m.name }))}
              bad={!!errors.machineTypeId}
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
          <Field label={t.guideLabel} required wide error={errors.guide} htmlFor="guide">
            <textarea
              id="guide"
              name="guide"
              rows={3}
              defaultValue={step?.guide}
              placeholder={t.guidePh}
              className={`adm-inp py-2.5 ${errors.guide ? 'adm-inp-bad' : ''}`}
            />
          </Field>
        </FormGrid>
        <Footer onClose={onClose} saveLabel={t.saveStep} pending={pending || busy} />
      </form>
    </Sheet>
  );
}

function MaterialRows({
  rows,
  setRows,
  materials,
  unitOf,
  bad,
}: {
  rows: MatRow[];
  setRows: (rows: MatRow[]) => void;
  materials: Material[];
  unitOf: (id: string) => string | undefined;
  bad: boolean;
}) {
  const set = (i: number, patch: Partial<MatRow>) =>
    setRows(rows.map((x, j) => (j === i ? { ...x, ...patch } : x)));
  return (
    <div className="flex flex-col gap-2">
      {rows.map((r, i) => (
        <div key={i} className="grid grid-cols-[1fr_180px_auto] items-center gap-2">
          <select
            aria-label={t.materials}
            value={r.materialId}
            onChange={(e) => set(i, { materialId: e.target.value })}
            className={`adm-inp ${bad ? 'adm-inp-bad' : ''}`}
          >
            <option value="">{vi.admin.choose}</option>
            {materials.map((m) => (
              <option key={m.id} value={m.id}>
                {m.name}
              </option>
            ))}
          </select>
          <div className={`adm-inp flex items-center gap-2 ${bad ? 'adm-inp-bad' : ''}`}>
            <input
              aria-label={t.qtyPerHa}
              inputMode="decimal"
              value={r.qtyPerHa}
              placeholder={t.qtyPerHa}
              onChange={(e) => set(i, { qtyPerHa: e.target.value })}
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
  );
}
