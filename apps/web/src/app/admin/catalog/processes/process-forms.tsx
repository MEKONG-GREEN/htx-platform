'use client';

import { useState } from 'react';
import { ENUMS, vi } from '@htx/shared';
import {
  Chips,
  DrawerFooter,
  ErrorBanner,
  Field,
  FormGrid,
  Input,
  Select,
  Strip,
  useDrawerForm,
} from '@/components/admin/form';
import { createProcess } from './actions';

const t = vi.catalog.process;

type Option = { id: string; name: string };

/** Chọn loài rồi giống (tùy chọn, lọc theo loài đã chọn): dùng chung cho cây trồng và vật nuôi. */
function SubjectFields({
  subjectName,
  subjectLabel,
  subjects,
  subjectError,
  childName,
  childLabel,
  childPlaceholder,
  childHint,
  childOptions,
  childError,
}: {
  subjectName: string;
  subjectLabel: string;
  subjects: Option[];
  subjectError?: string;
  childName: string;
  childLabel: string;
  childPlaceholder: string;
  childHint: string;
  childOptions: (Option & { parentId: string })[];
  childError?: string;
}) {
  const [parentId, setParentId] = useState('');
  return (
    <>
      <Field label={subjectLabel} required error={subjectError} htmlFor={subjectName}>
        <Select
          name={subjectName}
          placeholder={vi.admin.choose}
          options={subjects.map((s) => ({ value: s.id, label: s.name }))}
          bad={!!subjectError}
          onChange={setParentId}
        />
      </Field>
      <Field label={childLabel} error={childError} htmlFor={childName}>
        <Select
          key={parentId}
          name={childName}
          placeholder={childPlaceholder}
          options={childOptions
            .filter((c) => c.parentId === parentId)
            .map((c) => ({ value: c.id, label: c.name }))}
          bad={!!childError}
        />
      </Field>
      <p className="md:col-span-2 -mt-2 text-xs text-text-muted">{childHint}</p>
    </>
  );
}

/**
 * Tạo quy trình mới (Thư viện SOP): chọn quy trình cho Cây trồng hay Vật nuôi, rồi loài và giống (tùy chọn; trống
 * là quy trình chung của loài), tên quy trình, tên mốc gốc. Tạo xong là bản nháp có sẵn Giai đoạn 1, mở trình sửa để
 * thêm giai đoạn, thêm việc.
 */
export function NewProcessForm({
  crops,
  varieties,
  livestock,
  breeds,
  cancelHref,
}: {
  crops: Option[];
  varieties: { id: string; name: string; cropId: string }[];
  livestock: Option[];
  breeds: { id: string; name: string; livestockId: string }[];
  cancelHref: string;
}) {
  const { state, onSubmit, pending } = useDrawerForm(createProcess);
  const [domain, setDomain] = useState<string>('crop');
  const err = state.errors ?? {};
  return (
    <form onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
      <ErrorBanner errors={state.errors} message={state.message} />
      <Strip>{t.hint}</Strip>
      <FormGrid>
        <Field label={t.domain} required wide>
          <Chips
            name="domain"
            defaultValue={domain}
            options={ENUMS.processDomain.map((d) => ({
              value: d,
              label: vi.catalog.processDomain[d],
            }))}
            onChange={setDomain}
          />
        </Field>
        {domain === 'livestock' ? (
          <SubjectFields
            key="livestock"
            subjectName="livestockId"
            subjectLabel={t.livestock}
            subjects={livestock}
            subjectError={err.livestockId}
            childName="livestockBreedId"
            childLabel={t.breed}
            childPlaceholder={t.generalBreed}
            childHint={t.breedHint}
            childError={err.livestockBreedId}
            childOptions={breeds.map((b) => ({ id: b.id, name: b.name, parentId: b.livestockId }))}
          />
        ) : (
          <SubjectFields
            key="crop"
            subjectName="cropId"
            subjectLabel={t.crop}
            subjects={crops}
            subjectError={err.cropId}
            childName="varietyId"
            childLabel={t.variety}
            childPlaceholder={t.generalVariety}
            childHint={t.varietyHint}
            childError={err.varietyId}
            childOptions={varieties.map((v) => ({ id: v.id, name: v.name, parentId: v.cropId }))}
          />
        )}
        <Field label={t.name} required wide error={err.name} htmlFor="name">
          <Input name="name" placeholder={t.namePh} bad={!!err.name} />
        </Field>
        <Field
          label={t.anchor}
          required
          wide
          error={err.anchorName}
          hint={t.anchorHint}
          htmlFor="anchorName"
        >
          <Input
            name="anchorName"
            defaultValue={t.anchorDefault}
            placeholder={t.anchorPh}
            bad={!!err.anchorName}
          />
        </Field>
      </FormGrid>
      <DrawerFooter cancelHref={cancelHref} saveLabel={t.saveNew} pending={pending} />
    </form>
  );
}
