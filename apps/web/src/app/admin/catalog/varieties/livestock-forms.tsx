'use client';

import type { Livestock, LivestockBreed } from '@htx/api-client';
import { vi } from '@htx/shared';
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
import {
  deleteBreed,
  deleteLivestock,
  saveBreed,
  saveLivestock,
  setBreedHidden,
  setLivestockHidden,
} from './actions';

const t = vi.catalog.livestock;

/** Đơn vị xuất chuồng của giống vật nuôi: chỉ tấn hoặc kg. */
const BREED_UNITS = ['ton', 'kg'] as const;

type DangerMode = 'show' | 'delete' | 'hide';

/** Mục đang ẩn thì hiện lại; chưa dùng ở đâu thì xóa; đã dùng thì chỉ ẩn. */
function dangerMode(value: { hidden: boolean; inUse: boolean }): DangerMode {
  if (value.hidden) return 'show';
  return value.inUse ? 'hide' : 'delete';
}

/** Form ẩn để nút trong vùng nguy hiểm gửi: hiện, ẩn hoặc xóa. */
function DangerForm({
  id,
  value,
  mode,
  actions,
  back,
}: {
  id: string;
  value: { id: string; name: string; hidden: boolean };
  mode: DangerMode;
  actions: { delete: (form: FormData) => Promise<void>; hide: (form: FormData) => Promise<void> };
  back: string;
}) {
  return (
    <form id={id} action={mode === 'delete' ? actions.delete : actions.hide} hidden>
      <input type="hidden" name="id" value={value.id} />
      <input type="hidden" name="name" value={value.name} />
      <input type="hidden" name="hidden" value={String(!value.hidden)} />
      <input type="hidden" name="back" value={back} />
    </form>
  );
}

const LIVESTOCK_DANGER = {
  show: { note: t.showNote, label: vi.admin.show },
  delete: { note: t.delNote, label: t.del },
  hide: { note: t.hideNote, label: t.hide },
} as const;

/** Thêm hoặc đổi tên vật nuôi. Chưa có giống, quy trình thì xóa được; đã dùng thì chỉ ẩn. */
export function LivestockForm({
  value,
  back,
  cancelHref,
}: {
  value?: Livestock;
  back: string;
  cancelHref: string;
}) {
  const { state, onSubmit, pending } = useDrawerForm(saveLivestock);
  const err = state.errors ?? {};
  const mode = value ? dangerMode(value) : undefined;
  return (
    <>
      <form id="livestock" onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
        {value ? <input type="hidden" name="id" value={value.id} /> : null}
        <input type="hidden" name="back" value={back} />
        <ErrorBanner errors={state.errors} message={state.message} />
        <FormGrid>
          <Field label={t.name} required error={err.name} wide htmlFor="name">
            <Input name="name" defaultValue={value?.name} placeholder={t.namePh} bad={!!err.name} />
          </Field>
          {mode ? (
            <DangerZone note={LIVESTOCK_DANGER[mode].note}>
              <button type="submit" form="livestock-danger" className={dangerButton}>
                {LIVESTOCK_DANGER[mode].label}
              </button>
            </DangerZone>
          ) : null}
        </FormGrid>
      </form>
      {value && mode ? (
        <DangerForm
          id="livestock-danger"
          value={value}
          mode={mode}
          actions={{ delete: deleteLivestock, hide: setLivestockHidden }}
          back={back}
        />
      ) : null}
      <DrawerFooter
        cancelHref={cancelHref}
        saveLabel={value ? vi.admin.saveChanges : t.save}
        pending={pending}
        form="livestock"
      />
    </>
  );
}

const BREED_DANGER = {
  show: { note: t.breedShowNote, label: vi.admin.show },
  delete: { note: t.breedDelNote, label: t.breedDel },
  hide: { note: t.breedHideNote, label: t.breedHide },
} as const;

/**
 * Thêm hoặc sửa giống vật nuôi: vật nuôi, tên, thời gian nuôi (ngày, cho phép khoảng), đơn vị xuất chuồng. Giống đã
 * có quy trình thì không đổi vật nuôi, không xóa được (chỉ ẩn).
 */
export function BreedForm({
  value,
  livestock,
  defaultLivestockId,
  back,
  cancelHref,
}: {
  value?: LivestockBreed;
  livestock: readonly Livestock[];
  /** Vật nuôi chọn sẵn cho giống mới (vật nuôi đang chọn ở cột trái). */
  defaultLivestockId?: string;
  back: string;
  cancelHref: string;
}) {
  const { state, onSubmit, pending } = useDrawerForm(saveBreed);
  const err = state.errors ?? {};
  const mode = value ? dangerMode(value) : undefined;
  const locked = !!value && value.inUse;
  return (
    <>
      <form id="breed" onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
        {value ? <input type="hidden" name="id" value={value.id} /> : null}
        <input type="hidden" name="back" value={back} />
        <ErrorBanner errors={state.errors} message={state.message} />
        <Strip grey={!!value}>{value ? t.breedLast : t.breedHint}</Strip>
        <FormGrid>
          <Field label={t.breedName} required error={err.name} htmlFor="name">
            <Input
              name="name"
              defaultValue={value?.name}
              placeholder={t.breedNamePh}
              bad={!!err.name}
            />
          </Field>
          <Field
            label={t.livestock}
            required
            error={err.livestockId}
            hint={locked ? t.livestockLocked : undefined}
            htmlFor="livestockId"
          >
            {locked ? (
              <>
                <input type="hidden" name="livestockId" value={value.livestockId} />
                <span className="text-[15px]">{value.livestockName}</span>
              </>
            ) : (
              <Select
                name="livestockId"
                defaultValue={value?.livestockId ?? defaultLivestockId}
                placeholder={t.livestockPh}
                bad={!!err.livestockId}
                options={livestock.map((l) => ({ value: l.id, label: l.name }))}
              />
            )}
          </Field>
          <Field label={t.raising} error={err.raisingDaysMin ?? err.raisingDaysMax}>
            <div className="grid grid-cols-2 gap-3">
              <Input
                name="raisingDaysMin"
                inputMode="numeric"
                defaultValue={value?.raisingDaysMin}
                placeholder={vi.catalog.variety.growthMin}
                unit={vi.catalog.variety.daysUnit}
                bad={!!err.raisingDaysMin}
              />
              <Input
                name="raisingDaysMax"
                inputMode="numeric"
                defaultValue={value?.raisingDaysMax}
                placeholder={vi.catalog.variety.growthMax}
                unit={vi.catalog.variety.daysUnit}
                bad={!!err.raisingDaysMax}
              />
            </div>
          </Field>
          <Field label={t.yieldUnit} required error={err.yieldUnit} htmlFor="yieldUnit">
            <Select
              name="yieldUnit"
              defaultValue={value?.yieldUnit ?? 'ton'}
              bad={!!err.yieldUnit}
              options={BREED_UNITS.map((u) => ({ value: u, label: vi.catalog.yieldUnit[u] }))}
            />
          </Field>
          {mode ? (
            <DangerZone note={BREED_DANGER[mode].note}>
              <button type="submit" form="breed-danger" className={dangerButton}>
                {BREED_DANGER[mode].label}
              </button>
            </DangerZone>
          ) : null}
        </FormGrid>
      </form>
      {value && mode ? (
        <DangerForm
          id="breed-danger"
          value={value}
          mode={mode}
          actions={{ delete: deleteBreed, hide: setBreedHidden }}
          back={back}
        />
      ) : null}
      <DrawerFooter
        cancelHref={cancelHref}
        saveLabel={value ? vi.admin.saveChanges : t.breedSave}
        pending={pending}
        form="breed"
      />
    </>
  );
}
