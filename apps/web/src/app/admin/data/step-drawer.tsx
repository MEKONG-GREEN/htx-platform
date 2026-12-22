import Link from 'next/link';
import type { ReactNode } from 'react';
import type { AdminDiaryStep } from '@htx/api-client';
import { formatDate, formatDateTime, formatNumber, vi } from '@htx/shared';
import { DangerZone, Field, FormGrid, Strip } from '@/components/admin/form';
import { Drawer } from '@/components/admin/ui';
import { CloseFooter, ReviewForm } from './review-form';

const t = vi.adminData;

function Box({ children }: { children: ReactNode }) {
  return <div className="adm-inp flex items-center py-2.5">{children}</div>;
}

/** Artboard WebDLNhatKyCT: chi tiết một bước nhật ký (FN-31 B4), Admin chỉ xem; gửi "Yêu cầu HTX xem lại" (B5). */
export function StepDrawer({
  step,
  closeHref,
  stepHref,
  reviewHref,
  review,
  path,
  back,
}: {
  step: AdminDiaryStep;
  closeHref: string;
  stepHref: string;
  reviewHref: string;
  review: boolean;
  path: string;
  back: string;
}) {
  const none = vi.admin.none;
  return (
    <Drawer
      title={t.stepTitle(step.position, step.name)}
      sub={t.stepSub(step.htxName, step.planLabel)}
      closeHref={closeHref}
    >
      <Strip grey>
        {step.confirmedByName && step.confirmedAt
          ? t.stepLast(step.confirmedByName, formatDateTime(step.confirmedAt))
          : t.stepPending}
      </Strip>
      <FormGrid>
        <Field label={t.stage}>
          <Box>{step.stageName}</Box>
        </Field>
        <Field label={step.doneOn ? t.doneOn : t.dueOn}>
          <Box>{formatDate(step.doneOn ?? step.dueOn)}</Box>
        </Field>
        {step.areaHa ? (
          <Field label={t.areaHa}>
            <Box>{`${formatNumber(step.areaHa)} ha`}</Box>
          </Field>
        ) : null}
        <Field label={t.materials} wide>
          <Box>
            {step.materials.length
              ? step.materials.map((m) => `${m.name} · ${formatNumber(m.qty)} ${m.unit}`).join('; ')
              : none}
          </Box>
        </Field>
        <Field label={t.machines} wide>
          <Box>
            {step.machines.length
              ? step.machines
                  .map(
                    (m) =>
                      `${m.name} · ${t.machineSource[m.source] ?? m.source} · ${formatNumber(m.workload)} ${m.unit}`,
                  )
                  .join('; ')
              : none}
          </Box>
        </Field>
        <Field label={t.guide} wide>
          <Box>{step.guide ?? none}</Box>
        </Field>
        {step.deviation ? (
          <Field label={t.deviationNote} wide>
            <Box>{step.note ?? none}</Box>
          </Field>
        ) : null}
        <Field label={t.photosLabel} wide hint={step.photoRequired ? t.photoRequired : undefined}>
          <div className="flex flex-wrap gap-2">
            {step.photos.length === 0 ? <span className="text-text-muted">{t.noPhoto}</span> : null}
            {step.photos.map((p, i) => {
              const time = formatDateTime(p.takenAt).slice(0, 5);
              const label = p.url ? t.photoChip(i + 1, time) : t.photoChipWaiting(i + 1, time);
              return p.url ? (
                <a
                  key={p.id}
                  href={p.url}
                  target="_blank"
                  rel="noreferrer"
                  className="adm-chip flex items-center"
                >
                  {label}
                </a>
              ) : (
                <span key={p.id} className="adm-chip flex items-center text-text-muted">
                  {label}
                </span>
              );
            })}
          </div>
        </Field>
        {step.reviews.length ? (
          <Field label={t.reviewsLabel} wide>
            <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[13px] text-text-secondary">
              {step.reviews.map((r) => (
                <li key={r.id}>
                  {t.reviewRow(r.createdByName, formatDateTime(r.createdAt), r.note)}
                </li>
              ))}
            </ul>
          </Field>
        ) : null}
        {review ? null : (
          <DangerZone note={t.reviewNote}>
            <Link
              href={reviewHref}
              className="flex h-9 items-center rounded-md border-[1.5px] border-danger-border bg-surface px-3.5 text-[13px] font-bold text-danger"
            >
              {t.review}
            </Link>
          </DangerZone>
        )}
      </FormGrid>
      {review ? (
        <ReviewForm entityId={step.id} path={path} back={back} cancelHref={stepHref} />
      ) : (
        <CloseFooter href={closeHref} />
      )}
    </Drawer>
  );
}
