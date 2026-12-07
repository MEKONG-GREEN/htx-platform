'use client';

import Link from 'next/link';
import { usePathname } from 'next/navigation';
import { vi } from '@htx/shared';

const ITEMS = [
  { href: '/admin/catalog/seasons', label: vi.catalog.season.nav },
  { href: '/admin/catalog/processes', label: vi.catalog.process.nav },
  { href: '/admin/catalog/varieties', label: vi.catalog.variety.nav },
  { href: '/admin/catalog/materials', label: vi.catalog.material.nav },
  { href: '/admin/catalog/byproducts', label: vi.catalog.byproduct.nav },
];

/** Thanh bên Admin theo thiết kế; chỉ hiện mục đã có màn hình. */
export function Sidebar() {
  const path = usePathname();
  return (
    <aside className="flex w-[248px] flex-none flex-col gap-0.5 bg-sidebar px-3 py-3.5 text-sidebar-text">
      <div className="flex items-center gap-2.5 px-2.5 pt-1 pb-2.5 text-surface">
        <span className="flex size-9 items-center justify-center rounded-md bg-brand text-[15px] font-extrabold">
          MG
        </span>
        <b className="text-[15px] leading-tight">
          {vi.admin.appName}
          <small className="block text-xs font-medium text-primary-border">
            {vi.admin.company}
          </small>
        </b>
      </div>
      <div className="px-2.5 pt-3 pb-1 text-[11px] font-bold tracking-[.08em] text-sidebar-muted uppercase">
        {vi.admin.navCatalog}
      </div>
      {ITEMS.map((item) => {
        const on = path.startsWith(item.href);
        return (
          <Link
            key={item.href}
            href={item.href}
            className={`flex h-[34px] items-center rounded-md px-2.5 text-sm ${
              on ? 'bg-primary font-bold text-surface' : 'font-medium text-sidebar-text'
            }`}
            aria-current={on ? 'page' : undefined}
          >
            {item.label}
          </Link>
        );
      })}
    </aside>
  );
}
