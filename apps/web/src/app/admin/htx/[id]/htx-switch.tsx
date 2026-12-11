'use client';

import { useRouter } from 'next/navigation';
import { vi } from '@htx/shared';

/** Nút "Đổi HTX ▾" trên thẻ đầu trang HTX: chọn HTX khác thì mở tab Tổng quan của HTX đó. */
export function HtxSwitch({
  current,
  options,
}: {
  current: string;
  options: { id: string; name: string }[];
}) {
  const router = useRouter();
  const others = options.filter((o) => o.id !== current);
  if (others.length === 0) return null;
  return (
    <select
      aria-label={vi.htxAdmin.switchHtx}
      value=""
      onChange={(e) => {
        if (e.target.value) router.push(`/admin/htx/${e.target.value}?tab=overview`);
      }}
      className="h-9 flex-none cursor-pointer rounded-md border-[1.5px] border-border bg-surface px-3 text-[13px] font-bold text-text-secondary"
    >
      <option value="" disabled>
        {vi.htxAdmin.switchHtx}
      </option>
      {others.map((o) => (
        <option key={o.id} value={o.id}>
          {o.name}
        </option>
      ))}
    </select>
  );
}
