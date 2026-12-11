import Link from 'next/link';
import { HtxSwitch } from './htx-switch';

export type HeadTab = { label: string; href: string; on: boolean };

/**
 * Thẻ đầu trang một HTX theo thiết kế WebHTXTongQuan / WebHTXChiTiet: tên, dòng phụ (ĐKKD, địa bàn, đại diện),
 * các số nhanh, nút Đổi HTX, hàng tab gạch chân.
 */
export function HtxHead({
  id,
  name,
  sub,
  stats,
  tabs,
  others,
}: {
  id: string;
  name: string;
  sub: string;
  stats: { title: string; value: string }[];
  tabs: HeadTab[];
  others: { id: string; name: string }[];
}) {
  return (
    <section className="flex flex-col gap-3 rounded-lg bg-surface px-[18px] pt-4 shadow-sm">
      <div className="flex items-center gap-4">
        <div className="flex min-w-0 flex-1 flex-col leading-snug">
          <b className="text-lg">{name}</b>
          <span className="text-[13px] text-text-muted">{sub}</span>
        </div>
        <dl className="m-0 flex gap-6">
          {stats.map((s) => (
            <div key={s.title} className="flex flex-col leading-tight">
              <dt className="text-xs text-text-muted">{s.title}</dt>
              <dd className="m-0 text-lg font-bold">{s.value}</dd>
            </div>
          ))}
        </dl>
        <HtxSwitch current={id} options={others} />
      </div>
      <nav className="-mx-[18px] flex gap-2 border-t border-divider px-[18px]">
        {tabs.map((tab) => (
          <Link
            key={tab.label}
            href={tab.href}
            aria-current={tab.on ? 'page' : undefined}
            className={`border-b-[3px] px-3 py-3 text-sm font-bold whitespace-nowrap ${tab.on ? 'border-primary text-primary' : 'border-transparent text-text-muted hover:text-text'}`}
          >
            {tab.label}
          </Link>
        ))}
      </nav>
    </section>
  );
}
