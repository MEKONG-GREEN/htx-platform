'use client';

import { ENUMS, type MachineDomain, type MaterialGroup, vi } from '@htx/shared';
import type { MachineType, Material } from '@htx/api-client';
import {
  Chips,
  DangerZone,
  DrawerFooter,
  ErrorBanner,
  Field,
  FormGrid,
  Input,
  MoneyInput,
  Select,
  Strip,
  dangerButton,
  useDrawerForm,
} from '@/components/admin/form';
import { useState } from 'react';
import { saveMachineType, saveMaterial, setHidden } from './actions';

const t = vi.catalog.material;
const c = vi.catalog;
const opts = <K extends string>(keys: readonly K[], labels: Record<K, string>) =>
  keys.map((k) => ({ value: k, label: labels[k] }));

function HideForm({
  id,
  name,
  hidden,
  kind,
  back,
}: {
  id: string;
  name: string;
  hidden: boolean;
  kind: string;
  back: string;
}) {
  return (
    <form id={`hide-${id}`} action={setHidden} hidden>
      <input type="hidden" name="id" value={id} />
      <input type="hidden" name="name" value={name} />
      <input type="hidden" name="kind" value={kind} />
      <input type="hidden" name="hidden" value={String(!hidden)} />
      <input type="hidden" name="back" value={back} />
    </form>
  );
}

/** Nhóm được báo cáo cộng ra kg (Thống kê vụ, Năng suất): chỉ hai nhóm này hỏi số kg mỗi đơn vị. */
const KG_GROUPS: readonly string[] = ['fertilizer', 'seed'] satisfies readonly MaterialGroup[];

/** Khóa so hai đơn vị như báo cáo: không phân biệt chữ hoa, dấu cách. */
const unitKey = (unit: string) => unit.toLowerCase().replaceAll(' ', '');

/** Thêm, sửa vật tư (FN-03). Giá tham khảo là số nguyên đồng; không cảnh báo giá thấp (BRD không có ngưỡng). */
export function MaterialForm({
  value,
  back,
  cancelHref,
}: {
  value?: Material;
  back: string;
  cancelHref: string;
}) {
  const { state, onSubmit, pending } = useDrawerForm(saveMaterial);
  const [unit, setUnit] = useState(value?.unit ?? '');
  // Đổi quy cách (Bao 20kg sang Bao 25kg) thì số kg cũ không còn đúng: xóa ô để Admin nhập lại.
  const unitChanged = !!value && unitKey(value.unit) !== unitKey(unit);
  const [group, setGroup] = useState<string>(value?.group ?? 'fertilizer');
  // Thêm mới mà đổi nhóm là nhập vật tư khác: xóa trắng các ô. Khi sửa thì giữ, đổi nhóm là để chữa nhóm chọn sai.
  const entry = value ? 'saved' : group;
  const err = state.errors ?? {};
  return (
    <>
      <form id="material" onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
        {value ? <input type="hidden" name="id" value={value.id} /> : null}
        <input type="hidden" name="back" value={back} />
        <ErrorBanner errors={state.errors} message={state.message} />
        <Strip grey={!!value}>{value ? t.last : t.hint}</Strip>
        <FormGrid>
          <Field label={t.name} required wide error={err.name} htmlFor="name">
            <Input
              key={entry}
              name="name"
              defaultValue={value?.name}
              placeholder={t.namePh}
              bad={!!err.name}
            />
          </Field>
          <Field label={t.group} required wide error={err.group} hint={t.groupHint}>
            <Chips
              name="group"
              defaultValue={value?.group ?? 'fertilizer'}
              options={opts(ENUMS.materialGroup, c.materialGroup)}
              bad={!!err.group}
              onChange={setGroup}
            />
          </Field>
          <Field label={t.unit} required error={err.unit} htmlFor="unit">
            <Input
              key={entry}
              name="unit"
              defaultValue={value?.unit}
              placeholder={t.unitPh}
              bad={!!err.unit}
              onChange={setUnit}
            />
          </Field>
          {KG_GROUPS.includes(group) ? (
            <Field
              label={t.kgPerUnit}
              error={err.kgPerUnit}
              hint={t.kgPerUnitHint}
              htmlFor="kgPerUnit"
            >
              <Input
                key={unitChanged ? 'new-unit' : entry}
                name="kgPerUnit"
                inputMode="decimal"
                defaultValue={unitChanged ? undefined : value?.kgPerUnit?.replace('.', ',')}
                placeholder={t.kgPerUnitPh}
                unit={t.kgUnit}
                bad={!!err.kgPerUnit}
              />
            </Field>
          ) : null}
          <Field label={t.price} error={err.referencePrice} htmlFor="referencePrice">
            <MoneyInput
              key={entry}
              name="referencePrice"
              defaultValue={value?.referencePrice}
              unit={t.priceUnit}
              bad={!!err.referencePrice}
            />
          </Field>
          <Field label={t.minStock} error={err.minStock} htmlFor="minStock">
            <Input
              key={entry}
              name="minStock"
              inputMode="decimal"
              defaultValue={value?.minStock?.replace('.', ',')}
              unit={value?.unit}
              bad={!!err.minStock}
            />
          </Field>
          {value ? (
            <DangerZone note={value.hidden ? t.showNote : t.delNote}>
              <button type="submit" form={`hide-${value.id}`} className={dangerButton}>
                {value.hidden ? vi.admin.show : t.del}
              </button>
            </DangerZone>
          ) : null}
        </FormGrid>
      </form>
      {value ? (
        <HideForm
          id={value.id}
          name={value.name}
          hidden={value.hidden}
          kind="material"
          back={back}
        />
      ) : null}
      <DrawerFooter
        cancelHref={cancelHref}
        saveLabel={value ? vi.admin.saveChanges : t.titleNew}
        pending={pending}
        form="material"
      />
    </>
  );
}

/**
 * Thêm, sửa loại máy: lĩnh vực (bắt buộc), khâu canh tác, đơn vị đo công việc (FN-03). Máy Trồng trọt chọn nhóm cây
 * áp dụng hoặc Mọi cây; máy Chăn nuôi không chọn nhóm cây.
 */
export function MachineForm({
  value,
  cropGroups,
  defaultDomain,
  back,
  cancelHref,
}: {
  value?: MachineType;
  cropGroups: { code: string; name: string }[];
  defaultDomain?: MachineDomain;
  back: string;
  cancelHref: string;
}) {
  const { state, onSubmit, pending } = useDrawerForm(saveMachineType);
  const err = state.errors ?? {};
  const groups = value ? (value.allCrops ? ['all'] : value.cropGroups) : [];
  const [domain, setDomain] = useState<string>(value?.domain ?? defaultDomain ?? 'crop');
  return (
    <>
      <form id="machine" onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
        {value ? <input type="hidden" name="id" value={value.id} /> : null}
        <input type="hidden" name="back" value={back} />
        <ErrorBanner errors={state.errors} message={state.message} />
        <FormGrid>
          <Field label={t.machineName} required wide error={err.name} htmlFor="name">
            <Input
              name="name"
              defaultValue={value?.name}
              placeholder={t.machineNamePh}
              bad={!!err.name}
            />
          </Field>
          <Field label={t.domain} required wide error={err.domain}>
            <Chips
              name="domain"
              defaultValue={domain}
              options={opts(ENUMS.machineDomain, c.machineDomain)}
              bad={!!err.domain}
              onChange={setDomain}
            />
          </Field>
          <Field label={t.stage} required error={err.farmingStage} htmlFor="farmingStage">
            <Select
              name="farmingStage"
              defaultValue={value?.farmingStage}
              placeholder={vi.admin.choose}
              options={opts(ENUMS.farmingStage, c.farmingStage)}
              bad={!!err.farmingStage}
            />
          </Field>
          <Field label={t.workUnit} required error={err.workUnit} htmlFor="workUnit">
            <Select
              name="workUnit"
              defaultValue={value?.workUnit ?? 'ha'}
              options={opts(ENUMS.workUnit, c.workUnit)}
              bad={!!err.workUnit}
            />
          </Field>
          {domain === 'livestock' ? null : (
            <Field label={t.cropGroups} required wide error={err.cropGroups}>
              <Chips
                name="cropGroups"
                multiple
                defaultValue={groups}
                options={[
                  { value: 'all', label: t.allCrops },
                  ...cropGroups.map((g) => ({ value: g.code, label: g.name })),
                ]}
                bad={!!err.cropGroups}
              />
            </Field>
          )}
          {value ? (
            <DangerZone note={value.hidden ? t.machineShowNote : t.machineDelNote}>
              <button type="submit" form={`hide-${value.id}`} className={dangerButton}>
                {value.hidden ? vi.admin.show : t.machineDel}
              </button>
            </DangerZone>
          ) : null}
        </FormGrid>
      </form>
      {value ? (
        <HideForm
          id={value.id}
          name={value.name}
          hidden={value.hidden}
          kind="machine"
          back={back}
        />
      ) : null}
      <DrawerFooter
        cancelHref={cancelHref}
        saveLabel={value ? vi.admin.saveChanges : t.machineTitleNew}
        pending={pending}
        form="machine"
      />
    </>
  );
}
