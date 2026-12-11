'use client';

import { useState } from 'react';
import type { Link, LinkDataType } from '@htx/api-client';
import { ENUMS, vi } from '@htx/shared';
import {
  Chips,
  DangerZone,
  DrawerFooter,
  ErrorBanner,
  Field,
  FormGrid,
  Select,
  Strip,
  dangerButton,
  useDrawerForm,
} from '@/components/admin/form';
import { createLink, decideLink, revokeLink } from './actions';

const t = vi.linkAdmin;
const MONTHS = [3, 6, 12] as const;
const monthOptions = MONTHS.map((m) => ({ value: String(m), label: vi.link.months[m] ?? '' }));
const typeOptions = (types: readonly LinkDataType[]) =>
  types.map((d) => ({ value: d, label: vi.link.dataType[d] }));

/** WebTaoLienKet: Admin chọn hai HTX, dữ liệu, thời hạn; hiệu lực ngay (FN-27, G7-13). */
export function NewLinkForm({
  htx,
  cancelHref,
}: {
  htx: { value: string; label: string }[];
  cancelHref: string;
}) {
  const { state, onSubmit, pending } = useDrawerForm(createLink);
  const err = state.errors ?? {};
  return (
    <form onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
      <ErrorBanner errors={state.errors} message={state.message} />
      <Strip>{t.hint}</Strip>
      <FormGrid>
        <Field label={t.viewer} required error={err.viewerHtxId} htmlFor="viewerHtxId">
          <Select
            name="viewerHtxId"
            options={htx}
            placeholder={t.pickHtx}
            bad={!!err.viewerHtxId}
          />
        </Field>
        <Field label={t.owner} required error={err.ownerHtxId} htmlFor="ownerHtxId">
          <Select name="ownerHtxId" options={htx} placeholder={t.pickHtx} bad={!!err.ownerHtxId} />
        </Field>
        <Field label={t.dataTypes} required wide error={err.dataTypes}>
          <Chips
            name="dataTypes"
            multiple
            options={typeOptions(ENUMS.linkDataType)}
            bad={!!err.dataTypes}
          />
        </Field>
        <Field label={t.duration} required wide error={err.months}>
          <Chips name="months" options={monthOptions} defaultValue="6" bad={!!err.months} />
        </Field>
        <Field label={t.reason} wide error={err.reason} htmlFor="reason">
          <textarea id="reason" name="reason" rows={3} className="adm-inp py-2.5" />
        </Field>
      </FormGrid>
      <DrawerFooter cancelHref={cancelHref} saveLabel={t.saveNew} pending={pending} />
    </form>
  );
}

/**
 * WebDuyetLienKet (và WebLienKetLoi): yêu cầu chờ Admin thì chọn Duyệt (chỉ bớt loại, đặt thời hạn) hoặc Từ chối có lý
 * do; liên kết đang chạy thì xem và "Thu hồi liên kết" (FN-27 AC-01). Yêu cầu xin thêm giữ thời hạn liên kết cũ.
 */
export function ReviewLinkForm({
  link: l,
  last,
  cancelHref,
}: {
  link: Link;
  last: string;
  cancelHref: string;
}) {
  const { state, onSubmit, pending } = useDrawerForm(decideLink);
  const err = state.errors ?? {};
  const [decision, setDecision] = useState<'approve' | 'reject'>('approve');
  const open = l.status === 'pending_admin';
  const shown = open || l.status === 'pending_owner' ? l.requestedTypes : l.dataTypes;
  return (
    <>
      <form id="link-review" onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
        <input type="hidden" name="id" value={l.id} />
        <ErrorBanner errors={state.errors} message={state.message} />
        <Strip grey>{last}</Strip>
        {l.parentId ? (
          <Strip>{t.extraOf(shown.map((d) => vi.link.dataType[d]).join(', '))}</Strip>
        ) : null}
        <FormGrid>
          <Field label={t.viewer}>
            <div className="adm-inp flex items-center bg-surface-alt">{l.viewer.name}</div>
          </Field>
          <Field label={t.owner}>
            <div className="adm-inp flex items-center bg-surface-alt">{l.owner.name}</div>
          </Field>
          <Field
            label={t.dataTypes}
            required={open && decision === 'approve'}
            wide
            error={err.dataTypes}
            hint={open ? t.dataHint : undefined}
          >
            {open ? (
              <Chips
                name="dataTypes"
                multiple
                options={typeOptions(l.requestedTypes)}
                defaultValue={[...l.requestedTypes]}
                bad={!!err.dataTypes}
              />
            ) : (
              <div className="adm-inp flex items-center bg-surface-alt">
                {shown.map((d) => vi.link.dataType[d]).join(', ')}
              </div>
            )}
          </Field>
          <Field label={t.duration} wide error={err.months}>
            {open && !l.parentId ? (
              <Chips name="months" options={monthOptions} defaultValue={String(l.months)} />
            ) : (
              <div className="adm-inp flex items-center bg-surface-alt">
                {vi.link.months[l.months] ?? ''}
              </div>
            )}
          </Field>
          {l.reason ? (
            <Field label={t.reasonSent} wide>
              <div className="adm-inp flex items-center bg-surface-alt py-2.5">{l.reason}</div>
            </Field>
          ) : null}
          {l.rejectReason ? (
            <Field label={t.rejectReason} wide>
              <div className="adm-inp flex items-center bg-surface-alt py-2.5">
                {l.rejectReason}
              </div>
            </Field>
          ) : null}
          {open ? (
            <>
              <Field label={t.decision} required wide error={err.decision}>
                <div className="flex flex-wrap gap-2" role="radiogroup">
                  {(['approve', 'reject'] as const).map((d) => (
                    <label key={d} className="cursor-pointer">
                      <input
                        type="radio"
                        name="decision"
                        value={d}
                        checked={decision === d}
                        onChange={() => setDecision(d)}
                        className="peer sr-only"
                      />
                      <span className="adm-chip inline-flex items-center peer-checked:border-primary peer-checked:bg-primary peer-checked:text-surface peer-focus-visible:ring-2 peer-focus-visible:ring-primary-border">
                        {d === 'approve' ? t.approve : t.reject}
                      </span>
                    </label>
                  ))}
                </div>
              </Field>
              {decision === 'reject' ? (
                <Field label={t.rejectReason} required wide error={err.reason} htmlFor="reason">
                  <textarea
                    id="reason"
                    name="reason"
                    rows={3}
                    placeholder={t.rejectPlaceholder}
                    aria-invalid={!!err.reason || undefined}
                    className={`adm-inp py-2.5 ${err.reason ? 'adm-inp-bad' : ''}`}
                  />
                </Field>
              ) : null}
            </>
          ) : null}
          {l.status === 'active' ? (
            <DangerZone note={t.revokeNote}>
              <button type="submit" form="link-revoke" className={dangerButton}>
                {t.revoke}
              </button>
            </DangerZone>
          ) : null}
        </FormGrid>
      </form>
      <form id="link-revoke" action={revokeLink} hidden>
        <input type="hidden" name="id" value={l.id} />
      </form>
      {open ? (
        <DrawerFooter
          cancelHref={cancelHref}
          saveLabel={t.save}
          pending={pending}
          form="link-review"
        />
      ) : null}
    </>
  );
}
