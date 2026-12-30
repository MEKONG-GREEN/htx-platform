import Link from 'next/link';
import type { ReactNode } from 'react';
import { activityText, activityTime, vi } from '@htx/shared';
import type { AdminActivity } from '@htx/api-client';

/** Hàng 4 ô số (KPI) theo WebTongQuan, WebHTXTongQuan. */
export function Kpis({
  items,
}: {
  items: { title: string; value: string; sub?: string; href?: string }[];
}) {
  return (
    <div className="grid grid-cols-4 gap-3.5 max-md:grid-cols-2">
      {items.map((k) => {
        const body = (
          <>
            <span className="text-xs font-semibold text-text-muted">{k.title}</span>
            <b className="text-[26px] tracking-tight">{k.value}</b>
            {k.sub ? <small className="text-xs font-bold text-primary">{k.sub}</small> : null}
          </>
        );
        const cls = 'flex flex-col gap-0.5 rounded-lg bg-surface px-[18px] py-4 shadow-sm';
        return k.href ? (
          <Link key={k.title} href={k.href} className={cls}>
            {body}
          </Link>
        ) : (
          <div key={k.title} className={cls}>
            {body}
          </div>
        );
      })}
    </div>
  );
}

export function Panel({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="flex min-w-0 flex-col gap-2.5 rounded-lg bg-surface px-[18px] py-4 shadow-sm">
      <h3 className="m-0 text-[15px] font-bold">{title}</h3>
      {children}
    </section>
  );
}

/** Thanh ngang phần trăm. */
export function Bars({ rows }: { rows: { name: string; pct: number; key: string }[] }) {
  if (rows.length === 0) return <p className="text-text-muted">{vi.common.empty}</p>;
  return (
    <>
      {rows.map((b) => (
        <div key={b.key} className="flex items-center gap-2.5 text-[13px]">
          <span className="w-[160px] flex-none truncate">{b.name}</span>
          <span className="relative h-4 flex-1 rounded-r bg-divider">
            <span
              className="absolute inset-y-0 left-0 rounded-r bg-primary"
              style={{ width: `${Math.min(100, Math.max(0, b.pct))}%` }}
            />
          </span>
          <span className="w-12 text-right font-bold">{b.pct}%</span>
        </div>
      ))}
    </>
  );
}

export function Activities({ items }: { items: AdminActivity[] }) {
  if (items.length === 0) return <p className="text-text-muted">{vi.adminData.noActivity}</p>;
  return (
    <ul className="m-0 flex list-none flex-col p-0">
      {items.map((a, i) => (
        <li
          key={`${a.at}-${i}`}
          className="flex gap-2.5 border-t border-divider py-2 text-[13px] first:border-t-0"
        >
          <time className="w-[70px] flex-none text-text-muted" dateTime={a.at}>
            {activityTime(a.at)}
          </time>
          <span>{activityText(a)}</span>
        </li>
      ))}
    </ul>
  );
}
