import Link from 'next/link';
import type { ProcessDetail, ProcessStage, ProcessStep } from '@htx/api-client';
import { formatDate, formatNumber, formatStageDays, formatStepDays, vi } from '@htx/shared';
import { Badge } from '@/components/admin/ui';
import { STATUS_TONE } from './status';

const t = vi.catalog.process;

/** Bản HTX đang dùng: bản đã phát hành mới nhất (danh sách bản xếp từ mới đến cũ). */
export function inUseVersion(p: Pick<ProcessDetail, 'versions'>): number | undefined {
  return p.versions.find((v) => v.published)?.version;
}

/** Màn xem chi tiết quy trình (chỉ đọc): thông tin chung, chọn bản, giai đoạn và đủ nội dung từng việc. */
export function ProcessView({ p, self }: { p: ProcessDetail; self: string }) {
  const inUse = inUseVersion(p);
  const steps = p.stages.reduce((n, s) => n + s.steps.length, 0);
  /** Số thứ tự việc đầu của mỗi giai đoạn (đánh số liền qua các giai đoạn). */
  const starts = p.stages.map((_, i) =>
    p.stages.slice(0, i).reduce((n, s) => n + s.steps.length, 0),
  );
  return (
    <div className="flex flex-col gap-3.5">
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
            {p.code} · {t.structure(p.stages.length, steps)}
          </span>
        </div>
        <Badge tone={STATUS_TONE[p.status]}>{vi.catalog.processStatus[p.status]}</Badge>
      </div>

      <nav aria-label={t.viewVersion} className="flex flex-wrap items-center gap-2">
        <span className="text-[13px] font-bold text-text-secondary">{t.viewVersion}</span>
        {p.versions.map((ver) => {
          const on = ver.version === p.version;
          const note = ver.publishedAt
            ? ver.version === inUse
              ? t.current
              : formatDate(ver.publishedAt)
            : t.draft;
          return (
            <Link
              key={ver.version}
              href={`${self}?v=${ver.version}`}
              aria-current={on ? 'page' : undefined}
              className={`inline-flex min-h-9 items-center rounded-md border-[1.5px] px-3 text-[13px] font-bold ${on ? 'border-primary bg-primary-soft text-primary-pressed' : 'border-border bg-surface text-text-secondary'}`}
            >
              {t.version(ver.version)} · {note}
            </Link>
          );
        })}
      </nav>

      <div className="rounded-md bg-primary-soft px-3.5 py-2.5 text-[13px] text-primary-pressed">
        {t.viewNote(p.version, p.published, p.version === inUse)}
      </div>

      {p.stages.map((st, si) => (
        <StageView
          key={`${si}-${st.name}`}
          stage={st}
          si={si}
          first={starts[si] ?? 0}
          anchor={p.anchorName}
        />
      ))}
    </div>
  );
}

function StageView({
  stage: st,
  si,
  first,
  anchor,
}: {
  stage: ProcessStage;
  si: number;
  first: number;
  anchor: string;
}) {
  const range = formatStageDays(st.dayFrom, st.dayTo);
  return (
    <section className="rounded-lg bg-surface shadow-sm">
      <div className="flex items-center gap-2.5 rounded-t-lg border-b border-divider bg-surface-alt px-4 py-2.5">
        <span className="flex size-7 items-center justify-center rounded-md bg-primary text-[11px] font-extrabold text-surface">
          {si + 1}
        </span>
        <div className="flex flex-1 flex-col leading-tight">
          <b>{st.name}</b>
          <small className="text-xs text-text-muted">
            {t.stageCount(st.steps.length)}
            {range ? ` · ${t.stageDays(range)}` : ''}
          </small>
        </div>
      </div>
      {st.steps.length === 0 ? (
        <p className="px-4 py-3 text-[13px] text-text-muted">{t.noSteps}</p>
      ) : null}
      {st.steps.map((step, sj) => (
        <StepView key={`${sj}-${step.name}`} step={step} n={first + sj + 1} anchor={anchor} />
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

function StepView({ step, n, anchor }: { step: ProcessStep; n: number; anchor: string }) {
  const materials = step.materials.map(
    (m) => `${m.materialName ?? ''} · ${formatNumber(m.qtyPerHa)} ${m.unit ?? ''}/ha`,
  );
  return (
    <div className="grid grid-cols-[32px_1fr] items-start gap-3 border-t border-divider px-4 py-3 first-of-type:border-t-0">
      <span className="flex size-7 items-center justify-center rounded-full border-[1.5px] border-primary-border text-xs font-bold text-primary">
        {n}
      </span>
      <div className="flex min-w-0 flex-col gap-1.5">
        <b>{step.name || t.unnamed}</b>
        <div className="flex flex-wrap gap-1.5">
          <Chip>{vi.catalog.processStepKind[step.kind]}</Chip>
          <Chip tone="info">{formatStepDays(step, anchor)}</Chip>
          {step.photoRequired ? <Chip>{t.photoRequired}</Chip> : null}
        </div>
        <dl className="m-0 grid grid-cols-[max-content_1fr] gap-x-3 gap-y-1 text-[13px]">
          <dt className="text-text-muted">{t.guideLabel}</dt>
          <dd className="m-0 whitespace-pre-line">{step.guide}</dd>
          <dt className="text-text-muted">{t.materials}</dt>
          <dd className="m-0">{materials.length ? materials.join('; ') : t.noMaterials}</dd>
          <dt className="text-text-muted">{t.machine}</dt>
          <dd className="m-0">{step.machineTypeName ?? t.noMachine}</dd>
        </dl>
      </div>
    </div>
  );
}
