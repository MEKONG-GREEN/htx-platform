'use client';

import { useState, useTransition } from 'react';
import type { AdmUnit, HtxDetail } from '@htx/api-client';
import { CORE_MODULES, MODULES, type ModuleKey, vi } from '@htx/shared';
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
import { loadCommunes, saveHtx, setHtxStatus } from './actions';

const t = vi.htxAdmin;
const core = CORE_MODULES as readonly ModuleKey[];

/**
 * Form HTX (FN-06): địa chỉ theo ĐVHC 2025, module tùy chọn; 3 module lõi luôn bật. Trạng thái lỗi (artboard
 * WebHTXLoi) là ErrorBanner và ô tô đỏ; lưu xong (WebHTXXong) chuyển sang trang HTX kèm bước tiếp.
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
  const optional = MODULES.filter((m) => !core.includes(m));
  return (
    <>
      <form id="htx" onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
        {value ? <input type="hidden" name="id" value={value.id} /> : null}
        <ErrorBanner errors={state.errors} message={state.message} />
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
          <Field
            label={t.modules}
            wide
            error={err.modules}
            hint={value ? t.moduleOffNote : t.coreNote}
          >
            <div className="flex flex-wrap gap-2">
              {core.map((m) => (
                <span key={m} className="adm-chip adm-chip-on inline-flex items-center opacity-80">
                  {vi.module[m]} · {t.core}
                </span>
              ))}
            </div>
            <Chips
              name="modules"
              multiple
              defaultValue={value ? value.enabledModules : optional}
              options={optional.map((m) => ({ value: m, label: vi.module[m] }))}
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
