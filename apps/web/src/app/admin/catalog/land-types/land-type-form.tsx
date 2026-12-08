'use client';

import type { LandType } from '@htx/api-client';
import { vi } from '@htx/shared';
import {
  DangerZone,
  DrawerFooter,
  ErrorBanner,
  Field,
  FormGrid,
  Input,
  Strip,
  dangerButton,
  useDrawerForm,
} from '@/components/admin/form';
import { saveLandType, setLandTypeHidden } from './actions';

const t = vi.catalog.landType;

/** Thêm, sửa, ẩn loại đất (Q-07). */
export function LandTypeForm({
  value,
  back,
  cancelHref,
}: {
  value?: LandType;
  back: string;
  cancelHref: string;
}) {
  const { state, onSubmit, pending } = useDrawerForm(saveLandType);
  const err = state.errors ?? {};
  return (
    <>
      <form id="land-type" onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
        {value ? <input type="hidden" name="id" value={value.id} /> : null}
        <input type="hidden" name="back" value={back} />
        <ErrorBanner errors={state.errors} message={state.message} />
        <Strip grey={!!value}>{value ? t.last : t.hint}</Strip>
        <FormGrid>
          <Field label={t.name} required wide error={err.name} htmlFor="name">
            <Input name="name" defaultValue={value?.name} placeholder={t.namePh} bad={!!err.name} />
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
        <form id={`hide-${value.id}`} action={setLandTypeHidden} hidden>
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
        form="land-type"
      />
    </>
  );
}
