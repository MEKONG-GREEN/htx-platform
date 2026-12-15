'use client';

import Link from 'next/link';
import { usePathname } from 'next/navigation';
import { useEffect, useRef, useState } from 'react';
import { vi } from '@htx/shared';
import { btnFocus } from './parts';

export interface FilterOption {
  value: string;
  label: string;
  /** Giá trị của ô chọn cha (`FilterSelect.parent`) mà mục này thuộc về, vd mã nhóm cây của một cây trồng. */
  parentValue?: string;
}

export interface FilterSelect {
  name: string;
  label: string;
  value?: string;
  options: readonly FilterOption[];
  /** Ô chọn phụ thuộc ô này (Cây trồng theo Nhóm cây): đổi ô này thì đưa chúng về Tất cả. */
  resets?: readonly string[];
  /** Tên ô chọn cha: khi ô cha có giá trị, chỉ hiện mục có `parentValue` khớp. */
  parent?: string;
}

/**
 * Hàng lọc gửi GET về chính trang, như SearchBox: ô tìm, các ô chọn (Tất cả + từng mục) và Bỏ lọc (chỉ giữ `keep`),
 * không có nút Lọc.
 * Đổi ô chọn là lọc ngay (gửi sau khi các ô phụ thuộc đã về Tất cả); Enter ở ô tìm thì gửi. Trang về 1 vì không giữ
 * tham số page.
 */
export function FilterBar({
  search,
  keep = {},
  selects,
}: {
  /** Ô tìm (tham số q); bỏ trống thì chỉ có ô chọn. */
  search?: { placeholder: string; value?: string };
  keep?: Record<string, string | undefined>;
  selects: readonly FilterSelect[];
}) {
  const [values, setValues] = useState<Record<string, string>>(() =>
    Object.fromEntries(selects.map((s) => [s.name, s.value ?? ''])),
  );
  const pathname = usePathname();
  const kept = new URLSearchParams(
    Object.entries(keep).filter((e): e is [string, string] => Boolean(e[1])),
  ).toString();
  const resetHref = kept ? `${pathname}?${kept}` : pathname;
  const form = useRef<HTMLFormElement>(null);
  /** Đã đổi ô chọn: gửi form sau lần vẽ lại, khi ô phụ thuộc đã về Tất cả. */
  const [pending, setPending] = useState(false);
  useEffect(() => {
    if (pending) form.current?.requestSubmit();
  }, [pending, values]);
  const change = (s: FilterSelect, value: string) => {
    setValues((prev) => ({
      ...prev,
      ...Object.fromEntries((s.resets ?? []).map((name) => [name, ''])),
      [s.name]: value,
    }));
    setPending(true);
  };
  const visible = (s: FilterSelect) => {
    const parentValue = s.parent ? values[s.parent] : '';
    return parentValue ? s.options.filter((o) => o.parentValue === parentValue) : s.options;
  };
  return (
    <form ref={form} role="search" className="flex flex-wrap items-center gap-2.5">
      {Object.entries(keep).map(([k, v]) =>
        v ? <input key={k} type="hidden" name={k} value={v} /> : null,
      )}
      {search ? (
        <input
          name="q"
          defaultValue={search.value}
          placeholder={search.placeholder}
          aria-label={search.placeholder}
          className="h-10 w-60 rounded-md border-[1.5px] border-border bg-surface px-3 text-[13px] outline-none placeholder:text-text-disabled focus:border-primary"
        />
      ) : null}
      {selects.map((s) => (
        <label
          key={s.name}
          className="flex h-10 items-center gap-2 rounded-md border-[1.5px] border-border bg-surface pr-1 pl-3 text-[13px] focus-within:border-primary"
        >
          <span className="font-bold whitespace-nowrap text-text-muted">{s.label}</span>
          <select
            name={s.name}
            value={values[s.name] ?? ''}
            onChange={(e) => change(s, e.currentTarget.value)}
            className="h-full max-w-48 cursor-pointer bg-transparent font-bold text-text outline-none"
          >
            <option value="">{vi.catalog.variety.all}</option>
            {visible(s).map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </select>
        </label>
      ))}
      <Link href={resetHref} className={`adm-link text-[13px] ${btnFocus}`}>
        {vi.catalog.variety.clearFilter}
      </Link>
    </form>
  );
}
