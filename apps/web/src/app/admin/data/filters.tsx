import Link from 'next/link';
import { vi } from '@htx/shared';
import { AutoForm } from '@/components/admin/auto-form';

const t = vi.adminData;

export interface Option {
  value: string;
  label: string;
}

export type FilterField =
  | {
      kind: 'select';
      name: string;
      label: string;
      value?: string;
      options: Option[];
      all?: boolean;
    }
  | { kind: 'date'; name: string; label: string; value?: string }
  | { kind: 'check'; name: string; label: string; value: string; on: boolean };

/** Bộ lọc dạng form GET (B2): đổi HTX, mùa vụ, cây, ngày… là lọc ngay (không có nút Lọc); giữ tab và từ khóa qua ô ẩn. */
export function Filters({
  fields,
  keep,
  resetHref,
}: {
  fields: FilterField[];
  keep: Record<string, string | undefined>;
  resetHref: string;
}) {
  return (
    <AutoForm className="flex flex-wrap items-end gap-2.5" label={t.filterApply}>
      {Object.entries(keep).map(([k, v]) =>
        v ? <input key={k} type="hidden" name={k} value={v} /> : null,
      )}
      {fields.map((f) => (
        <label key={f.name} className="flex flex-col gap-1 text-xs font-bold text-text-muted">
          {f.kind === 'check' ? null : f.label}
          {f.kind === 'select' ? (
            <select name={f.name} defaultValue={f.value ?? ''} className="adm-inp h-9 min-h-9 w-52">
              {f.all === false ? null : <option value="">{vi.admin.all}</option>}
              {f.options.map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </select>
          ) : f.kind === 'date' ? (
            <input
              type="date"
              name={f.name}
              defaultValue={f.value}
              className="adm-inp h-9 min-h-9 w-40"
            />
          ) : (
            <span className="flex h-9 items-center gap-2 text-sm text-text">
              <input type="checkbox" name={f.name} value={f.value} defaultChecked={f.on} />
              {f.label}
            </span>
          )}
        </label>
      ))}
      <Link href={resetHref} className="adm-link flex h-9 items-center text-[13px]">
        {t.filterReset}
      </Link>
    </AutoForm>
  );
}
