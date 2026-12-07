'use client';

import type { AdmUnit, Byproduct, ByproductParam } from '@htx/api-client';
import { ENUMS, formatDate, formatNumber, vi } from '@htx/shared';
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
import { createPrice, saveByproduct, saveParams, setByproductHidden } from './actions';

const t = vi.catalog.byproduct;
const vn = (s?: string) => s?.replace('.', ',');

export function ByproductForm({
  value,
  back,
  cancelHref,
}: {
  value?: Byproduct;
  back: string;
  cancelHref: string;
}) {
  const { state, onSubmit, pending } = useDrawerForm(saveByproduct);
  const err = state.errors ?? {};
  return (
    <>
      <form id="byproduct" onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
        {value ? <input type="hidden" name="id" value={value.id} /> : null}
        <input type="hidden" name="back" value={back} />
        <ErrorBanner errors={state.errors} message={state.message} />
        <FormGrid>
          <Field label={t.name} required wide error={err.name} htmlFor="name">
            <Input name="name" defaultValue={value?.name} placeholder={t.namePh} bad={!!err.name} />
          </Field>
          <Field label={t.sourceGroup} required error={err.sourceGroup} htmlFor="sourceGroup">
            <Input
              name="sourceGroup"
              defaultValue={value?.sourceGroup}
              placeholder={t.sourceGroupPh}
              bad={!!err.sourceGroup}
            />
          </Field>
          <Field label={t.unit} required error={err.unit} htmlFor="unit">
            <Input name="unit" defaultValue={value?.unit} placeholder={t.unitPh} bad={!!err.unit} />
          </Field>
          {value ? (
            <DangerZone note={value.hidden ? t.showNote : t.delNote}>
              <button type="submit" form="byproduct-hide" className={dangerButton}>
                {value.hidden ? vi.admin.show : t.del}
              </button>
            </DangerZone>
          ) : null}
        </FormGrid>
      </form>
      {value ? (
        <form id="byproduct-hide" action={setByproductHidden} hidden>
          <input type="hidden" name="id" value={value.id} />
          <input type="hidden" name="name" value={value.name} />
          <input type="hidden" name="hidden" value={String(!value.hidden)} />
          <input type="hidden" name="back" value={back} />
        </form>
      ) : null}
      <DrawerFooter
        cancelHref={cancelHref}
        saveLabel={value ? vi.admin.saveChanges : t.titleNew}
        pending={pending}
        form="byproduct"
      />
    </>
  );
}

/** Thông số kiểm mẫu (FN-04): khoảng khối lượng đơn vị chuẩn, quy đổi bình quân, ngưỡng tương đương, số mẫu. */
export function ParamsForm({
  value,
  history,
  back,
  cancelHref,
}: {
  value: Byproduct;
  history: ByproductParam[];
  back: string;
  cancelHref: string;
}) {
  const { state, onSubmit, pending } = useDrawerForm(saveParams);
  const err = state.errors ?? {};
  const cur = value.currentParam;
  const unit = value.unit.toLowerCase();
  return (
    <form onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
      <input type="hidden" name="id" value={value.id} />
      <input type="hidden" name="name" value={value.name} />
      <input type="hidden" name="back" value={back} />
      <ErrorBanner errors={state.errors} message={state.message} />
      <Strip grey>{t.paramsLast}</Strip>
      <FormGrid>
        <Field label={t.weightMin} required error={err.unitWeightMinKg} htmlFor="unitWeightMinKg">
          <Input
            name="unitWeightMinKg"
            inputMode="decimal"
            defaultValue={vn(cur?.unitWeightMinKg)}
            unit="kg"
            bad={!!err.unitWeightMinKg}
          />
        </Field>
        <Field label={t.weightMax} required error={err.unitWeightMaxKg} htmlFor="unitWeightMaxKg">
          <Input
            name="unitWeightMaxKg"
            inputMode="decimal"
            defaultValue={vn(cur?.unitWeightMaxKg)}
            unit="kg"
            bad={!!err.unitWeightMaxKg}
          />
        </Field>
        <Field label={t.avg} error={err.avgKgPerUnit} htmlFor="avgKgPerUnit">
          <Input
            name="avgKgPerUnit"
            inputMode="decimal"
            defaultValue={vn(cur?.avgKgPerUnit)}
            unit={t.avgUnit(unit)}
            bad={!!err.avgKgPerUnit}
          />
        </Field>
        <Field label={t.pct} error={err.equivalencePct} htmlFor="equivalencePct">
          <Input
            name="equivalencePct"
            inputMode="decimal"
            defaultValue={vn(cur?.equivalencePct)}
            unit="%"
            bad={!!err.equivalencePct}
          />
        </Field>
        <Field label={t.samples} error={err.minSamples} htmlFor="minSamples">
          <Input
            name="minSamples"
            inputMode="numeric"
            defaultValue={cur?.minSamples}
            unit={unit}
            bad={!!err.minSamples}
          />
        </Field>
        {history.length ? (
          <div className="col-span-2 flex flex-col gap-1.5">
            <span className="text-[13px] font-bold">{t.paramsHistory}</span>
            <ul className="rounded-md border border-divider">
              {history.map((h) => (
                <li
                  key={h.id}
                  className="flex gap-3 border-b border-divider px-3 py-2 text-[13px] last:border-b-0"
                >
                  <span className="w-24 flex-none text-text-muted">
                    {formatDate(h.effectiveFrom)}
                  </span>
                  <span>
                    {formatNumber(h.unitWeightMinKg)} – {formatNumber(h.unitWeightMaxKg)} kg
                    {h.avgKgPerUnit ? ` · ${t.perUnit(formatNumber(h.avgKgPerUnit), unit)}` : ''}
                    {h.equivalencePct ? ` · ${formatNumber(h.equivalencePct)}%` : ''}
                    {h.minSamples ? ` · ${h.minSamples} ${unit}` : ''}
                  </span>
                </li>
              ))}
            </ul>
          </div>
        ) : null}
      </FormGrid>
      <DrawerFooter cancelHref={cancelHref} saveLabel={t.paramsSave} pending={pending} />
    </form>
  );
}

/** Thêm giá theo tỉnh, điểm giao, ngày áp dụng (FN-04). */
export function PriceForm({
  byproducts,
  provinces,
  back,
  cancelHref,
  today,
}: {
  byproducts: Byproduct[];
  provinces: AdmUnit[];
  back: string;
  cancelHref: string;
  today: string;
}) {
  const { state, onSubmit, pending } = useDrawerForm(createPrice);
  const err = state.errors ?? {};
  return (
    <form onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
      <input type="hidden" name="back" value={back} />
      <ErrorBanner errors={state.errors} message={state.message} />
      {provinces.length === 0 ? <Strip grey>{t.provinceEmpty}</Strip> : null}
      <FormGrid>
        <Field label={t.name} required error={err.byproductId} htmlFor="byproductId">
          <Select
            name="byproductId"
            placeholder={vi.admin.choose}
            options={byproducts.map((b) => ({ value: b.id, label: b.name }))}
            bad={!!err.byproductId}
          />
        </Field>
        <Field label={t.province} required error={err.provinceCode} htmlFor="provinceCode">
          <Select
            name="provinceCode"
            placeholder={vi.admin.choose}
            options={provinces.map((p) => ({ value: p.code, label: p.name }))}
            bad={!!err.provinceCode}
          />
        </Field>
        <Field label={t.deliveryPointLabel} required wide error={err.deliveryPoint}>
          <Chips
            name="deliveryPoint"
            defaultValue="field"
            options={ENUMS.deliveryPoint.map((d) => ({
              value: d,
              label: vi.catalog.deliveryPoint[d],
            }))}
            bad={!!err.deliveryPoint}
          />
        </Field>
        <Field label={t.price} required error={err.price} htmlFor="price">
          <Input
            name="price"
            inputMode="numeric"
            unit={vi.catalog.material.priceUnit}
            bad={!!err.price}
          />
        </Field>
        <Field label={t.effectiveOn} required error={err.effectiveOn} htmlFor="effectiveOn">
          <Input name="effectiveOn" type="date" defaultValue={today} bad={!!err.effectiveOn} />
        </Field>
        <Field label={t.marketMin} error={err.marketMin} htmlFor="marketMin">
          <Input
            name="marketMin"
            inputMode="numeric"
            unit={vi.catalog.material.priceUnit}
            bad={!!err.marketMin}
          />
        </Field>
        <Field label={t.marketMax} error={err.marketMax} htmlFor="marketMax">
          <Input
            name="marketMax"
            inputMode="numeric"
            unit={vi.catalog.material.priceUnit}
            bad={!!err.marketMax}
          />
        </Field>
      </FormGrid>
      <DrawerFooter cancelHref={cancelHref} saveLabel={t.priceSave} pending={pending} />
    </form>
  );
}
