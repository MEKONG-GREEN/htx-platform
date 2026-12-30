'use client';

import { useState } from 'react';
import type { Link, LinkDataType } from '@htx/api-client';
import { ENUMS, linkRefusedTypes, linkShownTypes, planLinkDecision, vi } from '@htx/shared';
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

const names = (types: readonly LinkDataType[]) => types.map((d) => vi.link.dataType[d]).join(', ');

/** Mỗi loại HTX kia đã đồng ý một dòng "Cho xem | Không cho". */
function TypeChoices({
  options,
  allowed,
  onChange,
}: {
  options: readonly LinkDataType[];
  allowed: readonly LinkDataType[];
  onChange: (allowed: LinkDataType[]) => void;
}) {
  return (
    <div className="flex flex-col divide-y divide-divider">
      {options.map((type) => (
        <div key={type} className="flex items-center justify-between gap-3 py-2">
          <span className="text-[13px]">{vi.link.dataType[type]}</span>
          <Chips
            name={`choice-${type}`}
            label={vi.link.dataType[type]}
            options={[
              { value: 'allow', label: vi.link.allow },
              { value: 'refuse', label: vi.link.refuse },
            ]}
            defaultValue={allowed.includes(type) ? 'allow' : 'refuse'}
            onChange={(v) =>
              onChange(options.filter((o) => (o === type ? v === 'allow' : allowed.includes(o))))
            }
          />
        </div>
      ))}
    </div>
  );
}

/**
 * WebDuyetLienKet (và WebLienKetLoi): yêu cầu chờ Admin thì chọn Cho xem hoặc Không cho từng loại HTX kia đã đồng ý, đặt
 * thời hạn; không cho loại nào mới là từ chối cả yêu cầu, có lý do. Liên kết đang chạy thì xem và "Thu hồi liên kết"
 * (FN-27 AC-01). Yêu cầu xin thêm giữ thời hạn liên kết cũ.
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
  const open = l.status === 'pending_admin';
  const shown = linkShownTypes(l);
  const refused = linkRefusedTypes(l);
  const [allowed, setAllowed] = useState<readonly LinkDataType[]>(shown);
  const plan = planLinkDecision(shown, allowed);
  const rejecting = open && plan.decision === 'reject';
  return (
    <>
      <form id="link-review" onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
        <input type="hidden" name="id" value={l.id} />
        <input type="hidden" name="decision" value={plan.decision} />
        {plan.allowed.map((d) => (
          <input key={d} type="hidden" name="dataTypes" value={d} />
        ))}
        <ErrorBanner errors={state.errors} message={state.message} />
        <Strip grey>{last}</Strip>
        {l.parentId ? <Strip>{t.extraOf(names(shown))}</Strip> : null}
        {open && refused.length > 0 ? (
          <Strip>{t.ownerRefused(l.owner.name, names(refused))}</Strip>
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
            required={open}
            wide
            error={err.dataTypes}
            hint={open ? t.dataHint : undefined}
          >
            {open ? (
              <TypeChoices options={shown} allowed={allowed} onChange={setAllowed} />
            ) : (
              <div className="adm-inp flex items-center bg-surface-alt">{names(shown)}</div>
            )}
          </Field>
          {!open && refused.length > 0 ? (
            <Field label={vi.link.refused} wide>
              <div className="adm-inp flex items-center bg-surface-alt">{names(refused)}</div>
            </Field>
          ) : null}
          {/* Ẩn chứ không gỡ khỏi form: đổi qua lại Cho xem, Không cho thì thời hạn và lý do đã nhập còn nguyên. */}
          <div className={rejecting ? 'hidden' : 'contents'}>
            <Field label={t.duration} wide error={err.months}>
              {open && !l.parentId ? (
                <Chips name="months" options={monthOptions} defaultValue={String(l.months)} />
              ) : (
                <div className="adm-inp flex items-center bg-surface-alt">
                  {vi.link.months[l.months] ?? ''}
                </div>
              )}
            </Field>
          </div>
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
            <div className={rejecting ? 'contents' : 'hidden'}>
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
            </div>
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
          saveLabel={vi.link.decideButton(plan.allowed.length, plan.refused.length)}
          pending={pending}
          form="link-review"
        />
      ) : null}
    </>
  );
}
