'use client';

import { useRouter } from 'next/navigation';
import { ENUMS, vi } from '@htx/shared';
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
import { closeSeason, createSeasonYear, updateSeason } from './actions';

const t = vi.catalog.season;

interface Dates {
  kind: (typeof ENUMS.seasonKind)[number];
  startsOn: string;
  endsOn: string;
}

/** Tạo mùa vụ cho một năm: chọn năm, khung ngày đề xuất điền sẵn, sửa được (FN-01). */
export function NewYearForm({
  year,
  years,
  defaults,
  cancelHref,
}: {
  year: number;
  years: number[];
  defaults: Dates[];
  cancelHref: string;
}) {
  const router = useRouter();
  const { state, onSubmit, pending } = useDrawerForm(createSeasonYear);
  const err = state.errors ?? {};
  return (
    <form onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col" key={year}>
      <ErrorBanner errors={state.errors} message={state.message} />
      <Strip>{t.hint}</Strip>
      <FormGrid>
        <Field label={t.year} required wide error={err.year} htmlFor="year">
          <Select
            name="year"
            defaultValue={String(year)}
            bad={!!err.year}
            options={years.map((y) => ({ value: String(y), label: t.yearLabel(y) }))}
            onChange={(v) => router.replace(`?new=1&ny=${v}`)}
          />
        </Field>
        {defaults.map((d) => {
          const i = ENUMS.seasonKind.indexOf(d.kind);
          const p = `seasons[${i}]`;
          const e = err[`${p}.startsOn`] ?? err[`${p}.endsOn`] ?? err[`${p}.kind`];
          return (
            <Field key={d.kind} label={vi.catalog.seasonKind[d.kind]} required wide error={e}>
              <div className="grid grid-cols-2 gap-3">
                <Input
                  type="date"
                  name={`${d.kind}.startsOn`}
                  defaultValue={d.startsOn}
                  bad={!!e}
                />
                <Input type="date" name={`${d.kind}.endsOn`} defaultValue={d.endsOn} bad={!!e} />
              </div>
            </Field>
          );
        })}
        {err.seasons ? (
          <p className="md:col-span-2 text-xs font-semibold text-danger">{err.seasons}</p>
        ) : null}
      </FormGrid>
      <DrawerFooter cancelHref={cancelHref} saveLabel={t.saveNew} pending={pending} />
    </form>
  );
}

/** Sửa ngày một mùa, hoặc đóng mùa. */
export function EditSeasonForm({
  id,
  year,
  name,
  startsOn,
  endsOn,
  closed,
  cancelHref,
}: {
  id: string;
  year: number;
  name: string;
  startsOn: string;
  endsOn: string;
  closed: boolean;
  cancelHref: string;
}) {
  const { state, onSubmit, pending } = useDrawerForm(updateSeason);
  const err = state.errors ?? {};
  return (
    <>
      <form id="season-edit" onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
        <input type="hidden" name="id" value={id} />
        <input type="hidden" name="year" value={year} />
        <ErrorBanner errors={state.errors} message={state.message} />
        <Strip grey>{t.last}</Strip>
        <FormGrid>
          <Field label={t.season} wide>
            <div className="adm-inp flex items-center bg-surface-alt">{name}</div>
          </Field>
          <Field label={t.from} required error={err.startsOn} htmlFor="startsOn">
            <Input type="date" name="startsOn" defaultValue={startsOn} bad={!!err.startsOn} />
          </Field>
          <Field label={t.to} required error={err.endsOn} htmlFor="endsOn">
            <Input type="date" name="endsOn" defaultValue={endsOn} bad={!!err.endsOn} />
          </Field>
          {closed ? null : (
            <DangerZone note={t.delNote}>
              <button type="submit" form="season-close" className={dangerButton}>
                {t.del}
              </button>
            </DangerZone>
          )}
        </FormGrid>
      </form>
      <form id="season-close" action={closeSeason} hidden>
        <input type="hidden" name="id" value={id} />
        <input type="hidden" name="year" value={year} />
      </form>
      <DrawerFooter
        cancelHref={cancelHref}
        saveLabel={vi.admin.saveChanges}
        pending={pending}
        form="season-edit"
      />
    </>
  );
}
