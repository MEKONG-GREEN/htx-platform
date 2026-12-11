'use client';

import { useState, useTransition } from 'react';
import type { AdmUnit, HtxDetail } from '@htx/api-client';
import { MODULES, type ModuleKey, formatDate, vi } from '@htx/shared';
import {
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
import { loadCommunes, saveHtx, setHtxStatus } from './actions';

const t = vi.htxAdmin;

/**
 * Lưới công tắc module (thiết kế WebThemHTX, WebSuaHTX): 2 cột, mỗi dòng tên module, công tắc, chữ Bật/Tắt.
 * Mọi module tắt được; server chặn khi không bật module nào.
 */
function ModuleToggles({ defaultOn, bad }: { defaultOn: readonly ModuleKey[]; bad?: boolean }) {
  const [on, setOn] = useState<ReadonlySet<ModuleKey>>(() => new Set(defaultOn));
  const toggle = (m: ModuleKey) =>
    setOn((cur) => {
      const next = new Set(cur);
      if (next.has(m)) next.delete(m);
      else next.add(m);
      return next;
    });
  return (
    <div
      role="group"
      aria-label={t.modules}
      className={`grid grid-cols-2 overflow-hidden rounded-md border-[1.5px] ${bad ? 'border-danger' : 'border-border'}`}
    >
      {MODULES.map((m, i) => {
        const checked = on.has(m);
        return (
          <label
            key={m}
            className={`flex min-w-0 items-center gap-2 px-3 py-[9px] text-[13px] ${i > 1 ? 'border-t border-divider' : ''} ${i % 2 === 0 ? 'border-r border-divider' : ''} cursor-pointer`}
          >
            <span className="flex-1">{vi.module[m]}</span>
            <input
              type="checkbox"
              name="modules"
              value={m}
              checked={checked}
              onChange={() => toggle(m)}
              className="peer sr-only"
            />
            <span
              aria-hidden
              className={`relative h-5 w-9 flex-none rounded-full transition-colors peer-focus-visible:ring-2 peer-focus-visible:ring-primary-border ${checked ? 'bg-primary' : 'bg-border'}`}
            >
              <span
                className={`absolute top-0.5 size-4 rounded-full bg-surface shadow-sm transition-[left] ${checked ? 'left-[18px]' : 'left-0.5'}`}
              />
            </span>
            <span className="w-7 text-xs font-bold text-text-muted">{checked ? t.on : t.off}</span>
          </label>
        );
      })}
    </div>
  );
}

/**
 * Form HTX (FN-06) theo thiết kế WebThemHTX / WebSuaHTX: thông tin chung, địa chỉ theo ĐVHC 2025, lưới công tắc
 * module (bật ít nhất một module). Trạng thái lỗi (WebHTXLoi) là ErrorBanner và ô tô đỏ; lưu xong (WebHTXXong)
 * chuyển sang trang HTX kèm bước tiếp.
 */
function HtxForm({
  value,
  provinces,
  communes: initialCommunes,
  cancelHref,
}: {
  value?: HtxDetail;
  provinces: AdmUnit[];
  communes: AdmUnit[];
  cancelHref: string;
}) {
  const { state, onSubmit, pending } = useDrawerForm(saveHtx);
  const err = state.errors ?? {};
  const [communes, setCommunes] = useState(initialCommunes);
  const [loading, startLoading] = useTransition();
  const onProvince = (code: string) =>
    startLoading(async () => {
      setCommunes(await loadCommunes(code));
    });
  return (
    <>
      <form id="htx" onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
        {value ? <input type="hidden" name="id" value={value.id} /> : null}
        <ErrorBanner errors={state.errors} message={state.message} />
        {value ? (
          <Strip grey>{t.lastEdit(formatDate(value.createdAt))}</Strip>
        ) : (
          <Strip>{t.hintNew}</Strip>
        )}
        {value?.legacyAddress && !value.provinceCode ? (
          <Strip grey>{t.legacyAddress(value.legacyAddress)}</Strip>
        ) : null}
        <FormGrid>
          <Field label={t.name} required wide error={err.name} htmlFor="name">
            <Input name="name" defaultValue={value?.name} bad={!!err.name} />
          </Field>
          <Field label={t.regNo} required error={err.registrationNo} htmlFor="registrationNo">
            <Input
              name="registrationNo"
              defaultValue={value?.registrationNo}
              bad={!!err.registrationNo}
            />
          </Field>
          <Field
            label={t.representative}
            required
            error={err.representative}
            htmlFor="representative"
          >
            <Input
              name="representative"
              defaultValue={value?.representative ?? undefined}
              bad={!!err.representative}
            />
          </Field>
          <Field
            label={t.representativePhone}
            required
            error={err.representativePhone}
            htmlFor="representativePhone"
          >
            <Input
              name="representativePhone"
              inputMode="numeric"
              defaultValue={value?.representativePhone ?? undefined}
              placeholder={vi.auth.phonePlaceholder}
              bad={!!err.representativePhone}
            />
          </Field>
          <Field label={t.province} required error={err.provinceCode} htmlFor="provinceCode">
            <Select
              name="provinceCode"
              defaultValue={value?.provinceCode ?? undefined}
              placeholder={vi.admin.choose}
              options={provinces.map((p) => ({ value: p.code, label: p.name }))}
              onChange={onProvince}
              bad={!!err.provinceCode}
            />
          </Field>
          <Field label={t.commune} required error={err.communeCode} htmlFor="communeCode">
            <Select
              key={communes.map((c) => c.code).join()}
              name="communeCode"
              defaultValue={value?.communeCode ?? undefined}
              placeholder={communes.length || loading ? vi.admin.choose : t.communeFirst}
              options={communes.map((c) => ({ value: c.code, label: c.name }))}
              bad={!!err.communeCode}
            />
          </Field>
          <Field label={t.hamlet} error={err.hamlet} htmlFor="hamlet">
            <Input name="hamlet" defaultValue={value?.hamlet ?? undefined} bad={!!err.hamlet} />
          </Field>
          <Field label={t.street} error={err.streetAddress} htmlFor="streetAddress">
            <Input
              name="streetAddress"
              defaultValue={value?.streetAddress ?? undefined}
              bad={!!err.streetAddress}
            />
          </Field>
          <Field label={t.modules} required wide error={err.modules} hint={t.moduleHint}>
            <ModuleToggles
              defaultOn={value ? (value.enabledModules as ModuleKey[]) : MODULES}
              bad={!!err.modules}
            />
          </Field>
          {value ? (
            <DangerZone note={value.status === 'active' ? t.deactivateNote : t.activateNote}>
              <button type="submit" form="htx-status" className={dangerButton}>
                {value.status === 'active' ? t.deactivate : t.activate}
              </button>
            </DangerZone>
          ) : null}
        </FormGrid>
      </form>
      {value ? (
        <form id="htx-status" action={setHtxStatus} hidden>
          <input type="hidden" name="id" value={value.id} />
          <input
            type="hidden"
            name="status"
            value={value.status === 'active' ? 'inactive' : 'active'}
          />
        </form>
      ) : null}
      <DrawerFooter
        cancelHref={cancelHref}
        saveLabel={value ? vi.admin.saveChanges : t.create}
        pending={pending}
        form="htx"
      />
    </>
  );
}

type HtxFormProps = Parameters<typeof HtxForm>[0];

/** Artboard WebThemHTX (FN-06 B2). */
export function WebThemHTX(props: Omit<HtxFormProps, 'value'>) {
  return <HtxForm {...props} />;
}

/** Artboard WebSuaHTX (FN-06 luồng phụ: sửa HTX, đổi module bật, ngừng hoạt động). */
export function WebSuaHTX(props: HtxFormProps & { value: HtxDetail }) {
  return <HtxForm {...props} />;
}
