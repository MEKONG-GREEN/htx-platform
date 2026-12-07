'use client';

import { ENUMS, vi } from '@htx/shared';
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
import { createCrop, saveVariety, setVarietyHidden } from './actions';

const t = vi.catalog.variety;
const c = vi.catalog;

export interface VarietyValue {
  id: string;
  cropId: string;
  name: string;
  lifecycle: string;
  growthDaysMin?: number;
  growthDaysMax?: number;
  seasonKinds: string[];
  yieldUnit: string;
  harvestMode: string;
  strawTonPerHa?: string;
  hidden: boolean;
}

const opts = <K extends string>(keys: readonly K[], labels: Record<K, string>) =>
  keys.map((k) => ({ value: k, label: labels[k] }));

/** Thêm hoặc sửa giống (FN-02). Hệ số rơm tính bằng tấn/ha, chỉ nhập cho lúa (BRD). */
export function VarietyForm({
  value,
  crops,
  back,
  cancelHref,
}: {
  value?: VarietyValue;
  crops: { id: string; name: string; cropGroup: string }[];
  back: string;
  cancelHref: string;
}) {
  const { state, onSubmit, pending } = useDrawerForm(saveVariety);
  const err = state.errors ?? {};
  return (
    <>
      <form id="variety" onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
        {value ? <input type="hidden" name="id" value={value.id} /> : null}
        <input type="hidden" name="back" value={back} />
        <ErrorBanner errors={state.errors} message={state.message} />
        <Strip grey={!!value}>{value ? t.last : t.hint}</Strip>
        <FormGrid>
          <Field label={t.name} required error={err.name} htmlFor="name">
            <Input name="name" defaultValue={value?.name} placeholder={t.namePh} bad={!!err.name} />
          </Field>
          <Field label={t.crop} required error={err.cropId} htmlFor="cropId">
            <Select
              name="cropId"
              defaultValue={value?.cropId}
              placeholder={t.cropPh}
              bad={!!err.cropId}
              options={crops.map((cr) => ({
                value: cr.id,
                label: `${cr.name} · ${c.cropGroup[cr.cropGroup as keyof typeof c.cropGroup] ?? cr.cropGroup}`,
              }))}
            />
          </Field>
          <Field label={t.lifecycle} required error={err.lifecycle} wide>
            <Chips
              name="lifecycle"
              defaultValue={value?.lifecycle ?? 'short'}
              options={opts(ENUMS.cropLifecycle, c.cropLifecycle)}
              bad={!!err.lifecycle}
            />
          </Field>
          <Field label={t.growth} error={err.growthDaysMin ?? err.growthDaysMax}>
            <div className="grid grid-cols-2 gap-3">
              <Input
                name="growthDaysMin"
                inputMode="numeric"
                defaultValue={value?.growthDaysMin}
                placeholder={t.growthMin}
                unit={t.daysUnit}
                bad={!!err.growthDaysMin}
              />
              <Input
                name="growthDaysMax"
                inputMode="numeric"
                defaultValue={value?.growthDaysMax}
                placeholder={t.growthMax}
                unit={t.daysUnit}
                bad={!!err.growthDaysMax}
              />
            </div>
          </Field>
          <Field
            label={t.strawLabel}
            error={err.strawTonPerHa}
            hint={t.strawHint}
            htmlFor="strawTonPerHa"
          >
            <Input
              name="strawTonPerHa"
              inputMode="decimal"
              defaultValue={value?.strawTonPerHa?.replace('.', ',')}
              unit={t.strawUnit}
              bad={!!err.strawTonPerHa}
            />
          </Field>
          <Field label={t.seasons} error={err.seasonKinds} wide>
            <Chips
              name="seasonKinds"
              multiple
              defaultValue={value?.seasonKinds}
              options={opts(ENUMS.seasonKind, c.seasonKind)}
              bad={!!err.seasonKinds}
            />
          </Field>
          <Field label={t.yieldUnit} required error={err.yieldUnit} htmlFor="yieldUnit">
            <Select
              name="yieldUnit"
              defaultValue={value?.yieldUnit ?? 'ton'}
              bad={!!err.yieldUnit}
              options={opts(ENUMS.yieldUnit, c.yieldUnit)}
            />
          </Field>
          <Field label={t.harvestMode} required error={err.harvestMode}>
            <Chips
              name="harvestMode"
              defaultValue={value?.harvestMode ?? 'single'}
              options={opts(ENUMS.harvestMode, c.harvestMode)}
              bad={!!err.harvestMode}
            />
          </Field>
          {value ? (
            <DangerZone note={value.hidden ? t.showNote : t.delNote}>
              <button type="submit" form="variety-hide" className={dangerButton}>
                {value.hidden ? vi.admin.show : t.del}
              </button>
            </DangerZone>
          ) : null}
        </FormGrid>
      </form>
      {value ? (
        <form id="variety-hide" action={setVarietyHidden} hidden>
          <input type="hidden" name="id" value={value.id} />
          <input type="hidden" name="name" value={value.name} />
          <input type="hidden" name="hidden" value={String(!value.hidden)} />
          <input type="hidden" name="back" value={back} />
        </form>
      ) : null}
      <DrawerFooter
        cancelHref={cancelHref}
        saveLabel={value ? vi.admin.saveChanges : t.add.replace('+ ', '')}
        pending={pending}
        form="variety"
      />
    </>
  );
}

export function CropForm({ back, cancelHref }: { back: string; cancelHref: string }) {
  const { state, onSubmit, pending } = useDrawerForm(createCrop);
  const err = state.errors ?? {};
  return (
    <form onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
      <input type="hidden" name="back" value={back} />
      <ErrorBanner errors={state.errors} message={state.message} />
      <FormGrid>
        <Field label={t.cropName} required error={err.name} wide htmlFor="name">
          <Input name="name" placeholder={t.cropNamePh} bad={!!err.name} />
        </Field>
        <Field label={t.cropGroupLabel} required error={err.cropGroup} wide>
          <Chips
            name="cropGroup"
            defaultValue="rice"
            options={opts(ENUMS.cropGroup, c.cropGroup)}
            bad={!!err.cropGroup}
          />
        </Field>
      </FormGrid>
      <DrawerFooter cancelHref={cancelHref} saveLabel={t.cropSave} pending={pending} />
    </form>
  );
}
