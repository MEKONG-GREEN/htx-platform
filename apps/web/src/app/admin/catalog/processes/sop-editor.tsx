'use client';

import { useRef, useState } from 'react';
import type {
  MachineType,
  Material,
  ProcessDetail,
  ProcessStage,
  ProcessStep,
  SaveProcessContent,
} from '@htx/api-client';
import { formatDate, formatNumber, formatStageDays, formatStepDays, vi } from '@htx/shared';
import { Badge } from '@/components/admin/ui';
import { discardDraft, publishProcess, saveContent } from './actions';
import {
  carryKeys,
  cleanStages,
  keyOf,
  moveStage,
  moveStep,
  putStage,
  putStep,
  removeStage,
  removeStep,
  scopedErrors,
} from './sop-content';
import { type FieldErrors, InfoSheet, StageSheet, StepSheet } from './sop-sheets';
import { STATUS_TONE } from './status';

const t = vi.catalog.process;

type Sheet =
  | { kind: 'info' }
  | { kind: 'stage'; si?: number }
  | { kind: 'step'; si: number; sj?: number }
  | null;

type Names = Pick<SaveProcessContent, 'name' | 'anchorName'>;

const iconBtn =
  'flex size-8 cursor-pointer items-center justify-center rounded-md border-[1.5px] border-border bg-surface text-[13px] text-text-secondary disabled:cursor-default disabled:opacity-40';

/**
 * Trình sửa SOP (Thư viện SOP): giai đoạn đổi chỗ, sửa, xóa, thêm việc; việc đưa lên, xuống (qua giai đoạn kề),
 * sửa, bỏ. Mỗi thao tác lưu ngay vào bản nháp; Phát hành bản mới thì HTX mới thấy.
 */
export function SopEditor({
  initial,
  materials,
  machines,
}: {
  initial: ProcessDetail;
  materials: Material[];
  machines: MachineType[];
}) {
  const [p, setP] = useState(initial);
  const [sheet, setSheet] = useState<Sheet>(null);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState<string>();
  /** Có lần lưu đang chạy: chặn thao tác ghi khác (ref vì hai cú bấm liền nhau cùng thấy `saving` cũ). */
  const inFlight = useRef(false);
  /** Bản mới nhất máy chủ trả về: lần lưu sau gửi đúng baseVersion, không lấy từ closure cũ. */
  const latest = useRef(initial);
  const editable = p.status !== 'closed';
  const steps = p.stages.reduce((n, s) => n + s.steps.length, 0);

  /** Lưu nội dung mới; lỗi của đúng giai đoạn, việc đang sửa trả về cho sheet, lỗi khác hiện ở đầu trang. */
  const save = async (stages: ProcessStage[], scope?: string, names?: Names) => {
    if (inFlight.current) return { _form: t.saving } satisfies FieldErrors;
    inFlight.current = true;
    const before = latest.current;
    setP({ ...before, stages, ...(names?.name ? { name: names.name } : {}) });
    setSaving(true);
    setError(undefined);
    let res: Awaited<ReturnType<typeof saveContent>>;
    try {
      res = await saveContent(before.id, {
        baseVersion: before.version,
        stages: cleanStages(stages),
        ...names,
      });
    } catch {
      // Lỗi mạng, lỗi 500: bỏ thay đổi tạm, báo lỗi chung.
      setP(before);
      setSaved(false);
      setError(vi.error.INTERNAL_ERROR);
      return { _form: vi.error.INTERNAL_ERROR } satisfies FieldErrors;
    } finally {
      inFlight.current = false;
      setSaving(false);
    }
    if (res.process) {
      carryKeys(stages, res.process.stages);
      latest.current = res.process;
      setP(res.process);
      setSaved(true);
      return undefined;
    }
    setP(before);
    setSaved(false);
    const scoped = scope === undefined ? {} : scopedErrors(res.errors, scope);
    if (Object.keys(scoped).length) return scoped;
    const message = Object.values(res.errors ?? {})[0] ?? res.message ?? vi.error.INTERNAL_ERROR;
    setError(message);
    return { _form: message } satisfies FieldErrors;
  };
  const fromSheet = async (stages: ProcessStage[], scope?: string, names?: Names) => {
    const errs = await save(stages, scope, names);
    if (!errs) setSheet(null);
    return errs;
  };
  const quick = (stages: ProcessStage[]) => {
    if (!inFlight.current) void save(stages);
  };

  const stageOf = sheet?.kind === 'step' ? p.stages[sheet.si] : undefined;
  return (
    <div className="flex flex-col gap-3.5 pb-20">
      <Header p={p} steps={steps} editable={editable} onInfo={() => setSheet({ kind: 'info' })} />
      <div className="rounded-md bg-primary-soft px-3.5 py-2.5 text-[13px] text-primary-pressed">
        {editable ? t.guide : t.readOnly}
      </div>
      {error ? (
        <div
          role="alert"
          className="rounded-md border border-danger-border bg-danger-soft px-3.5 py-2.5 text-[13px] text-danger-strong"
        >
          {error}
        </div>
      ) : null}
      <div className="grid min-h-0 grid-cols-[1fr_240px] items-start gap-3.5 max-md:grid-cols-1">
        <div className="flex flex-col gap-3.5">
          {p.stages.map((st, si) => (
            <StageCard
              key={keyOf(st)}
              stage={st}
              si={si}
              first={p.stages.slice(0, si).reduce((n, s) => n + s.steps.length, 0)}
              last={si === p.stages.length - 1}
              anchor={p.anchorName}
              editable={editable}
              busy={saving}
              onStage={(action) => {
                if (action === 'edit') setSheet({ kind: 'stage', si });
                else if (action === 'add') setSheet({ kind: 'step', si });
                else if (action === 'del') {
                  if (p.stages.length === 1) setError(t.stageLast);
                  else if (window.confirm(t.stageDelConfirm(st.name, st.steps.length)))
                    quick(removeStage(p.stages, si));
                } else quick(moveStage(p.stages, si, action === 'up' ? -1 : 1));
              }}
              onStep={(sj, action) => {
                if (action === 'edit') setSheet({ kind: 'step', si, sj });
                else if (action === 'del') quick(removeStep(p.stages, si, sj));
                else quick(moveStep(p.stages, si, sj, action === 'up' ? -1 : 1));
              }}
            />
          ))}
          {editable ? (
            <button
              type="button"
              onClick={() => setSheet({ kind: 'stage' })}
              className="h-12 cursor-pointer rounded-lg border-[1.5px] border-dashed border-primary-border bg-surface text-sm font-bold text-primary"
            >
              {t.addStage}
            </button>
          ) : null}
        </div>
        <Versions p={p} />
      </div>
      {editable ? <BottomBar p={p} steps={steps} saving={saving} saved={saved} /> : null}

      {sheet?.kind === 'info' ? (
        <InfoSheet
          name={p.name}
          anchor={p.anchorName}
          busy={saving}
          onClose={() => setSheet(null)}
          onSave={(v) => fromSheet(p.stages, '', v)}
        />
      ) : null}
      {sheet?.kind === 'stage' ? (
        <StageSheet
          stage={sheet.si === undefined ? undefined : p.stages[sheet.si]}
          defaultName={t.stageDefault(p.stages.length + 1)}
          anchor={p.anchorName}
          busy={saving}
          onClose={() => setSheet(null)}
          onSave={(v) =>
            fromSheet(putStage(p.stages, sheet.si, v), `stages[${sheet.si ?? p.stages.length}].`)
          }
        />
      ) : null}
      {sheet?.kind === 'step' && stageOf ? (
        <StepSheet
          step={sheet.sj === undefined ? undefined : stageOf.steps[sheet.sj]}
          stage={stageOf}
          anchor={p.anchorName}
          materials={materials}
          machines={machines}
          busy={saving}
          onClose={() => setSheet(null)}
          onSave={(step: ProcessStep) =>
            fromSheet(
              putStep(p.stages, sheet.si, sheet.sj, step),
              `stages[${sheet.si}].steps[${sheet.sj ?? stageOf.steps.length}].`,
            )
          }
        />
      ) : null}
    </div>
  );
}

function Header({
  p,
  steps,
  editable,
  onInfo,
}: {
  p: ProcessDetail;
  steps: number;
  editable: boolean;
  onInfo: () => void;
}) {
  return (
    <div className="flex items-center gap-4 rounded-lg bg-surface px-[18px] py-4 shadow-sm">
      <div className="flex flex-1 flex-col leading-snug">
        <b className="text-lg">{p.name}</b>
        <span className="text-[13px] text-text-muted">
          {p.domain === 'livestock'
            ? t.livestockBreed(p.livestockName ?? '', p.livestockBreedName)
            : t.cropVariety(p.cropName ?? '', p.varietyName)}{' '}
          · {t.anchorLine(p.anchorName)}
        </span>
        <span className="text-[13px] text-text-muted">
          {p.code} · {t.versionSub(p.version, p.published)} · {t.structure(p.stages.length, steps)}
        </span>
      </div>
      <Badge tone={STATUS_TONE[p.status]}>{vi.catalog.processStatus[p.status]}</Badge>
      {editable ? (
        <button type="button" onClick={onInfo} className="adm-btn-sec">
          ✎ {t.editInfo}
        </button>
      ) : null}
    </div>
  );
}

type StageAction = 'up' | 'down' | 'edit' | 'del' | 'add';
type StepAction = 'up' | 'down' | 'edit' | 'del';

function StageCard({
  stage: st,
  si,
  first,
  last,
  anchor,
  editable,
  busy,
  onStage,
  onStep,
}: {
  stage: ProcessStage;
  si: number;
  first: number;
  last: boolean;
  anchor: string;
  editable: boolean;
  busy: boolean;
  onStage: (a: StageAction) => void;
  onStep: (sj: number, a: StepAction) => void;
}) {
  const range = formatStageDays(st.dayFrom, st.dayTo);
  return (
    <section className="rounded-lg bg-surface shadow-sm">
      <div className="sticky top-0 z-10 flex flex-wrap items-center gap-2.5 rounded-t-lg border-b border-divider bg-surface-alt px-4 py-2.5">
        <span className="flex size-7 items-center justify-center rounded-md bg-primary text-[11px] font-extrabold text-surface">
          {si + 1}
        </span>
        <div className="flex flex-1 max-md:min-w-[60%] flex-col leading-tight">
          <b>{st.name}</b>
          <small className="text-xs text-text-muted">
            {t.stageCount(st.steps.length)}
            {range ? ` · ${t.stageDays(range)}` : ''}
          </small>
        </div>
        {editable ? (
          <>
            <button
              type="button"
              className={iconBtn}
              title={t.stageUp}
              aria-label={t.stageUp}
              disabled={busy || si === 0}
              onClick={() => onStage('up')}
            >
              ▲
            </button>
            <button
              type="button"
              className={iconBtn}
              title={t.stageDown}
              aria-label={t.stageDown}
              disabled={busy || last}
              onClick={() => onStage('down')}
            >
              ▼
            </button>
            <button
              type="button"
              className={iconBtn}
              title={t.stageEdit}
              aria-label={t.stageEdit}
              onClick={() => onStage('edit')}
            >
              ✎
            </button>
            <button
              type="button"
              className={iconBtn}
              title={t.stageDel}
              aria-label={t.stageDel}
              disabled={busy}
              onClick={() => onStage('del')}
            >
              ✕
            </button>
            <button
              type="button"
              className="adm-link ml-1 cursor-pointer text-[13px]"
              onClick={() => onStage('add')}
            >
              {t.addStep}
            </button>
          </>
        ) : null}
      </div>
      {st.steps.length === 0 ? (
        <p className="px-4 py-3 text-[13px] text-text-muted">{t.noSteps}</p>
      ) : null}
      {st.steps.map((step, sj) => (
        <StepRow
          key={keyOf(step)}
          step={step}
          n={first + sj + 1}
          anchor={anchor}
          editable={editable}
          busy={busy}
          canUp={si > 0 || sj > 0}
          canDown={!last || sj < st.steps.length - 1}
          onAction={(a) => onStep(sj, a)}
        />
      ))}
    </section>
  );
}

function Chip({ children, tone }: { children: string; tone?: 'info' }) {
  return (
    <span
      className={`inline-flex h-6 items-center rounded-sm px-2 text-xs font-bold whitespace-nowrap ${tone ? 'bg-secondary-soft text-secondary' : 'bg-neutral-soft text-text-muted'}`}
    >
      {children}
    </span>
  );
}

function StepRow({
  step,
  n,
  anchor,
  editable,
  busy,
  canUp,
  canDown,
  onAction,
}: {
  step: ProcessStep;
  n: number;
  anchor: string;
  editable: boolean;
  busy: boolean;
  canUp: boolean;
  canDown: boolean;
  onAction: (a: StepAction) => void;
}) {
  const extra = [
    ...step.materials.map(
      (m) => `${m.materialName ?? ''} · ${formatNumber(m.qtyPerHa)} ${m.unit ?? ''}/ha`,
    ),
    step.machineTypeName,
    step.photoRequired ? t.photo : undefined,
  ].filter(Boolean);
  return (
    <div className="grid grid-cols-[32px_1fr_auto] items-start gap-3 border-t border-divider px-4 py-3 first-of-type:border-t-0">
      <span className="flex size-7 items-center justify-center rounded-full border-[1.5px] border-primary-border text-xs font-bold text-primary">
        {n}
      </span>
      <div className="flex min-w-0 flex-col gap-1">
        <b>{step.name || t.unnamed}</b>
        <div className="flex flex-wrap gap-1.5">
          <Chip>{vi.catalog.processStepKind[step.kind]}</Chip>
          <Chip tone="info">{formatStepDays(step, anchor)}</Chip>
        </div>
        {extra.length ? (
          <span className="text-[13px] text-text-muted">{extra.join(' · ')}</span>
        ) : null}
      </div>
      {editable ? (
        <div className="grid grid-cols-4 gap-1.5 max-md:grid-cols-2">
          <button
            type="button"
            className={iconBtn}
            title={t.stepUp}
            aria-label={t.stepUp}
            disabled={busy || !canUp}
            onClick={() => onAction('up')}
          >
            ▲
          </button>
          <button
            type="button"
            className={iconBtn}
            title={t.stepDown}
            aria-label={t.stepDown}
            disabled={busy || !canDown}
            onClick={() => onAction('down')}
          >
            ▼
          </button>
          <button
            type="button"
            className={iconBtn}
            title={t.stepEdit}
            aria-label={t.stepEdit}
            onClick={() => onAction('edit')}
          >
            ✎
          </button>
          <button
            type="button"
            className={iconBtn}
            title={t.stepDel}
            aria-label={t.stepDel}
            disabled={busy}
            onClick={() => onAction('del')}
          >
            ✕
          </button>
        </div>
      ) : (
        <span />
      )}
    </div>
  );
}

function Versions({ p }: { p: ProcessDetail }) {
  const current = p.versions.find((v) => v.published)?.version;
  return (
    <aside className="sticky top-4 flex flex-col gap-2 rounded-lg bg-surface px-[18px] py-4 shadow-sm">
      <h3 className="m-0 text-[15px] font-bold">{t.versions}</h3>
      {p.versions.map((ver) => (
        <div
          key={ver.version}
          className="flex flex-wrap items-center gap-2 border-t border-divider pt-2 text-[13px] first-of-type:border-t-0"
        >
          <b>{t.version(ver.version)}</b>
          <span className="text-text-muted">
            {ver.publishedAt ? t.publishedAt(formatDate(ver.publishedAt)) : t.draft}
          </span>
          {ver.version === current ? <Badge tone="ok">{t.current}</Badge> : null}
        </div>
      ))}
    </aside>
  );
}

/** Thanh dưới cố định: trạng thái lưu, Hủy bản nháp, Phát hành bản mới. */
function BottomBar({
  p,
  steps,
  saving,
  saved,
}: {
  p: ProcessDetail;
  steps: number;
  saving: boolean;
  saved: boolean;
}) {
  if (p.published) return null;
  const fresh = p.versions.every((v) => !v.published);
  return (
    <div className="sticky bottom-0 z-20 -mx-7 flex items-center gap-2.5 border-t border-divider bg-surface px-7 py-3 shadow-lg">
      <span className="flex-1 text-[13px] text-text-muted">
        {saving ? t.saving : saved ? t.saved : t.versionSub(p.version, false)}
      </span>
      <form
        action={discardDraft}
        onSubmit={(e) => {
          if (!window.confirm(fresh ? t.discardNewConfirm : t.discardConfirm)) e.preventDefault();
        }}
      >
        <input type="hidden" name="id" value={p.id} />
        <input type="hidden" name="name" value={p.name} />
        <input type="hidden" name="fresh" value={fresh ? '1' : ''} />
        <button className="adm-btn-sec" disabled={saving}>
          {fresh ? t.discardNew : t.discard}
        </button>
      </form>
      <form action={publishProcess}>
        <input type="hidden" name="id" value={p.id} />
        <input type="hidden" name="name" value={p.name} />
        <input type="hidden" name="version" value={p.version} />
        <button
          className="adm-btn bg-secondary"
          disabled={saving || steps === 0}
          title={steps === 0 ? t.publishNeedStep : t.publishNote}
        >
          {t.publish}
        </button>
      </form>
    </div>
  );
}
