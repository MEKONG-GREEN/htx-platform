'use client';

import type { Crop, CropGroupItem } from '@htx/api-client';
import { vi } from '@htx/shared';
import {
  Chips,
  DangerZone,
  DrawerFooter,
  ErrorBanner,
  Field,
  FormGrid,
  Input,
  dangerButton,
  useDrawerForm,
} from '@/components/admin/form';
import { deleteCrop, deleteCropGroup, saveCrop, saveCropGroup, setCropHidden } from './actions';

const t = vi.catalog.variety;

/**
 * Thêm hoặc sửa cây trồng (FN-02). Đổi nhóm chỉ khi cây chưa có giống; cây chưa dùng ở đâu thì xóa được, đã dùng thì
 * chỉ ẩn.
 */
export function CropForm({
  value,
  groups,
  defaultGroup,
  back,
  cancelHref,
}: {
  value?: Crop;
  groups: readonly CropGroupItem[];
  /** Nhóm chọn sẵn cho cây mới (nhóm của cây đang chọn ở cột trái). */
  defaultGroup?: string;
  back: string;
  cancelHref: string;
}) {
  const { state, onSubmit, pending } = useDrawerForm(saveCrop);
  const err = state.errors ?? {};
  const locked = !!value && value.varietyCount > 0;
  return (
    <>
      <form id="crop" onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
        {value ? <input type="hidden" name="id" value={value.id} /> : null}
        <input type="hidden" name="back" value={back} />
        <ErrorBanner errors={state.errors} message={state.message} />
        <FormGrid>
          <Field label={t.cropName} required error={err.name} wide htmlFor="name">
            <Input
              name="name"
              defaultValue={value?.name}
              placeholder={t.cropNamePh}
              bad={!!err.name}
            />
          </Field>
          <Field
            label={t.cropGroupLabel}
            required
            error={err.cropGroup}
            hint={locked ? t.cropGroupLocked(value.varietyCount) : undefined}
            wide
          >
            {locked ? (
              <>
                <input type="hidden" name="cropGroup" value={value.cropGroup} />
                <span className="text-[15px]">{value.cropGroupName}</span>
              </>
            ) : (
              <Chips
                name="cropGroup"
                defaultValue={value?.cropGroup ?? defaultGroup ?? groups[0]?.code}
                options={groups.map((g) => ({ value: g.code, label: g.name }))}
                bad={!!err.cropGroup}
              />
            )}
          </Field>
          {value ? <CropDanger value={value} /> : null}
        </FormGrid>
      </form>
      {value ? (
        <form
          id="crop-danger"
          action={dangerMode(value) === 'delete' ? deleteCrop : setCropHidden}
          hidden
        >
          <input type="hidden" name="id" value={value.id} />
          <input type="hidden" name="name" value={value.name} />
          <input type="hidden" name="hidden" value={String(!value.hidden)} />
          <input type="hidden" name="back" value={back} />
        </form>
      ) : null}
      <DrawerFooter
        cancelHref={cancelHref}
        saveLabel={value ? vi.admin.saveChanges : t.cropSave}
        pending={pending}
        form="crop"
      />
    </>
  );
}

/** Cây đang ẩn thì hiện lại; cây chưa dùng ở đâu thì xóa; cây đã dùng thì chỉ ẩn. */
function dangerMode(value: Crop): 'show' | 'delete' | 'hide' {
  if (value.hidden) return 'show';
  return value.inUse ? 'hide' : 'delete';
}

const DANGER = {
  show: { note: t.cropShowNote, label: vi.admin.show },
  delete: { note: t.cropDelNote, label: t.cropDel },
  hide: { note: t.cropHideNote, label: t.cropHide },
} as const;

function CropDanger({ value }: { value: Crop }) {
  const { note, label } = DANGER[dangerMode(value)];
  return (
    <DangerZone note={note}>
      <button type="submit" form="crop-danger" className={dangerButton}>
        {label}
      </button>
    </DangerZone>
  );
}

/** Thêm hoặc đổi tên nhóm cây (FN-02 B1, Q-17). Chỉ xóa được nhóm Admin thêm, còn trống. */
export function CropGroupForm({
  value,
  back,
  cancelHref,
}: {
  value?: CropGroupItem;
  back: string;
  cancelHref: string;
}) {
  const { state, onSubmit, pending } = useDrawerForm(saveCropGroup);
  const err = state.errors ?? {};
  const deletable =
    !!value && !value.builtin && value.cropCount === 0 && value.machineTypeCount === 0;
  return (
    <>
      <form id="crop-group" onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
        {value ? <input type="hidden" name="code" value={value.code} /> : null}
        <input type="hidden" name="back" value={back} />
        <ErrorBanner errors={state.errors} message={state.message} />
        <FormGrid>
          <Field label={t.groupName} required error={err.name} wide htmlFor="name">
            <Input
              name="name"
              defaultValue={value?.name}
              placeholder={t.groupNamePh}
              bad={!!err.name}
            />
          </Field>
          {value ? (
            <DangerZone
              note={
                value.builtin
                  ? t.groupBuiltinNote
                  : deletable
                    ? t.groupDelNote
                    : t.groupInUseNote(value.cropCount, value.machineTypeCount)
              }
            >
              {deletable ? (
                <button type="submit" form="crop-group-delete" className={dangerButton}>
                  {t.groupDel}
                </button>
              ) : null}
            </DangerZone>
          ) : null}
        </FormGrid>
      </form>
      {deletable ? (
        <form id="crop-group-delete" action={deleteCropGroup} hidden>
          <input type="hidden" name="code" value={value.code} />
          <input type="hidden" name="name" value={value.name} />
          <input type="hidden" name="back" value={back} />
        </form>
      ) : null}
      <DrawerFooter
        cancelHref={cancelHref}
        saveLabel={value ? vi.admin.saveChanges : t.groupSave}
        pending={pending}
        form="crop-group"
      />
    </>
  );
}
