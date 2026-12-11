import Link from 'next/link';
import type { ReactNode } from 'react';
import { formatNumber, vi } from '@htx/shared';
import { Badge } from '@/components/admin/ui';

/** Mảnh giao diện dùng chung cho màn Cây trồng, giống, vật nuôi. */

export const LIST = '/admin/catalog/varieties';

export type Search = Record<string, string | string[] | undefined>;

export function one(v: string | string[] | undefined): string | undefined {
  return Array.isArray(v) ? v[0] : v;
}

/** Trang hiện tại từ tham số page (từ 1). */
export function pageOf(sp: Search): number {
  return Math.max(1, Number(one(sp.page)) || 1);
}

const FOCUS = 'outline-none focus-visible:ring-2 focus-visible:ring-primary-border';

type IconName = 'sprout' | 'paw';

const PATHS: Record<IconName, ReactNode> = {
  sprout: (
    <>
      <path d="M12 21v-9" />
      <path d="M12 12C12 7.5 8.5 5 4 5c0 4.5 3.5 7 8 7" />
      <path d="M12 14c0-4 3-6.5 8-6.5 0 4-3 6.5-8 6.5" />
    </>
  ),
  paw: (
    <>
      <circle cx="5.5" cy="10" r="2" />
      <circle cx="9.5" cy="5.5" r="2" />
      <circle cx="14.5" cy="5.5" r="2" />
      <circle cx="18.5" cy="10" r="2" />
      <path d="M12 12c-3 0-5.5 3.2-5.5 5.5 0 1.6 1.3 2.5 2.8 2.5 1.1 0 1.7-.6 2.7-.6s1.6.6 2.7.6c1.5 0 2.8-.9 2.8-2.5C17.5 15.2 15 12 12 12z" />
    </>
  ),
};

function Icon({ name, size = 18 }: { name: IconName; size?: number }) {
  return (
    <svg
      aria-hidden
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      {PATHS[name]}
    </svg>
  );
}

export function HiddenBadge({ hidden }: { hidden: boolean }) {
  return <Badge tone={hidden ? 'neu' : 'ok'}>{hidden ? vi.admin.hidden : vi.admin.shown}</Badge>;
}

/** Thanh chọn phần Cây trồng | Vật nuôi dạng nút liền (segmented control). */
export function SectionSwitch({ livestock }: { livestock: boolean }) {
  const items = [
    { href: LIST, on: !livestock, label: vi.catalog.variety.sectionCrop, icon: 'sprout' as const },
    {
      href: `${LIST}?section=livestock`,
      on: livestock,
      label: vi.catalog.variety.sectionLivestock,
      icon: 'paw' as const,
    },
  ];
  return (
    <nav
      aria-label={vi.catalog.variety.sectionNav}
      className="inline-flex self-start rounded-lg bg-neutral-soft p-1"
    >
      {items.map((it) => (
        <Link
          key={it.href}
          href={it.href}
          aria-current={it.on ? 'page' : undefined}
          className={`inline-flex h-9 items-center gap-2 rounded-md px-4 text-sm font-bold ${FOCUS} ${it.on ? 'bg-surface text-primary shadow-sm' : 'text-text-muted hover:text-text'}`}
        >
          <Icon name={it.icon} size={16} />
          {it.label}
        </Link>
      ))}
    </nav>
  );
}

/** Trạng thái trống thân thiện: biểu tượng, câu chính, lời dẫn, nút. */
export function EmptyState({
  icon,
  title,
  hint,
  children,
}: {
  icon: IconName;
  title: string;
  hint: string;
  children?: ReactNode;
}) {
  return (
    <div className="flex flex-col items-center gap-3 rounded-lg bg-surface px-6 py-12 text-center shadow-sm">
      <span
        aria-hidden
        className="flex size-14 items-center justify-center rounded-full bg-neutral-soft text-text-muted"
      >
        <Icon name={icon} size={26} />
      </span>
      <div className="flex flex-col gap-1">
        <b className="text-base">{title}</b>
        <span className="text-[13px] text-text-muted">{hint}</span>
      </div>
      {children ? <div className="flex flex-wrap justify-center gap-2.5">{children}</div> : null}
    </div>
  );
}

export const btnFocus = FOCUS;

/** Một dòng giải thích ngắn dưới hàng tab: tab đang mở chứa gì. */
export function Intro({ text }: { text: string }) {
  return <p className="-mt-1 text-[13px] text-text-muted">{text}</p>;
}

/** Ô số đếm bấm được, mở tab con đã lọc theo dòng này. */
export function CountLink({ href, n, label }: { href: string; n: number; label: string }) {
  return (
    <Link
      href={href}
      aria-label={label}
      className={`rounded-sm font-bold text-primary hover:underline ${FOCUS}`}
    >
      {formatNumber(n)}
    </Link>
  );
}
