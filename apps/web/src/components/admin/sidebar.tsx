'use client';

import Image from 'next/image';
import Link from 'next/link';
import { usePathname } from 'next/navigation';
import { useId, useState } from 'react';
import { ADMIN_DATA_SECTIONS, vi } from '@htx/shared';

const CATALOG = [
  { href: '/admin/catalog/seasons', label: vi.catalog.season.nav },
  { href: '/admin/catalog/processes', label: vi.catalog.process.nav },
  { href: '/admin/catalog/varieties', label: vi.catalog.variety.nav },
  { href: '/admin/catalog/materials', label: vi.catalog.material.nav },
  { href: '/admin/catalog/byproducts', label: vi.catalog.byproduct.nav },
];

const OVERVIEW = [{ href: '/admin/overview', label: vi.adminData.navDashboard }];
const DATA = ADMIN_DATA_SECTIONS.map((s) => ({
  href: `/admin/data/${s}`,
  label: vi.adminData.section[s],
}));

/**
 * Thanh bên Admin theo thiết kế (Q-14): Tổng quan (Bảng điều khiển, FN-32), nhóm Tổ chức (Hợp tác xã, Tài khoản,
 * Duyệt liên kết HTX có số chờ duyệt; Cấu hình OTP chốt ở O-10), Dữ liệu theo module (7 mục, G8-06) và Danh mục
 * dùng chung. Các nhóm thu gọn, bấm tên nhóm để mở.
 */
export function Sidebar({ pendingLinks = 0 }: { pendingLinks?: number }) {
  const path = usePathname();
  const manage = [
    { href: '/admin/htx', label: vi.admin.navHtx },
    { href: '/admin/accounts', label: vi.admin.navAccounts },
    { href: '/admin/links', label: vi.admin.navLinks, badge: pendingLinks },
    { href: '/admin/settings/otp', label: vi.admin.navOtp },
  ];
  return (
    <aside className="flex w-[248px] flex-none flex-col gap-0.5 bg-sidebar px-3 py-3.5 text-sidebar-text">
      <div className="flex items-center gap-2 px-1.5 pt-1 pb-2.5 text-surface">
        <Image
          src="/images/logo-white.png"
          alt={vi.admin.company}
          width={50}
          height={34}
          priority
          className="flex-none"
        />
        <b className="text-[14px] leading-tight whitespace-nowrap">
          {vi.admin.appName}
          <small className="block text-xs font-medium text-primary-border">
            {vi.admin.company}
          </small>
        </b>
      </div>
      <Section title={vi.adminData.navOverview} items={OVERVIEW} path={path} />
      <Section title={vi.admin.navManage} items={manage} path={path} />
      <Section title={vi.adminData.navData} items={DATA} path={path} />
      <Section title={vi.admin.navCatalog} items={CATALOG} path={path} />
    </aside>
  );
}

interface NavItem {
  href: string;
  label: string;
  badge?: number;
}

/**
 * Nhóm menu thu gọn: bấm tên nhóm để mở, đóng. Nhóm chứa trang đang xem tự mở (cả khi tới trang đó từ link khác);
 * nhóm đang đóng vẫn hiện tổng số cần xử lý (vd liên kết chờ duyệt) cạnh tên nhóm.
 */
function Section({ title, items, path }: { title: string; items: NavItem[]; path: string }) {
  const hasActive = items.some((item) => path.startsWith(item.href));
  const [open, setOpen] = useState(hasActive);
  const [wasActive, setWasActive] = useState(hasActive);
  if (hasActive !== wasActive) {
    setWasActive(hasActive);
    if (hasActive) setOpen(true);
  }
  const id = useId();
  const pending = items.reduce((n, item) => n + (item.badge ?? 0), 0);
  return (
    <>
      <button
        type="button"
        aria-expanded={open}
        aria-controls={id}
        onClick={() => setOpen((v) => !v)}
        className="mt-1.5 flex min-h-[34px] cursor-pointer items-center gap-2 rounded-md px-2.5 text-left text-[11px] font-bold tracking-[.08em] text-sidebar-muted uppercase hover:text-surface focus-visible:outline-2 focus-visible:outline-primary-border"
      >
        <span className="flex-1">{title}</span>
        {!open && pending ? <Badge n={pending} /> : null}
        <span aria-hidden className={`text-xs transition-transform ${open ? 'rotate-180' : ''}`}>
          ▾
        </span>
      </button>
      <div id={id} hidden={!open} className="flex flex-col gap-0.5">
        {items.map((item) => {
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
              <span className="flex-1">{item.label}</span>
              {item.badge ? <Badge n={item.badge} /> : null}
            </Link>
          );
        })}
      </div>
    </>
  );
}

function Badge({ n }: { n: number }) {
  return (
    <span className="rounded-full bg-danger px-1.5 text-xs font-bold tracking-normal text-surface">
      {n}
    </span>
  );
}
