import Link from 'next/link';
import type { ReactNode } from 'react';
import { ADMIN_DATA_SECTIONS, vi } from '@htx/shared';
import { ToastAutoClose } from './toast-auto-close';

/** Một mục trên đường dẫn: chữ hoặc liên kết về trang đó. */
export type Crumb = string | { label: string; href: string };

/** Nhóm thanh bên không có trang riêng: bấm trên đường dẫn thì về trang đầu của nhóm, như thứ tự thanh bên. */
const GROUP_HREF: Record<string, string> = {
  [vi.adminData.navOverview]: '/admin/overview',
  [vi.admin.navManage]: '/admin/htx',
  [vi.adminData.navData]: `/admin/data/${ADMIN_DATA_SECTIONS[0]}`,
  [vi.admin.crumbCatalog]: '/admin/catalog/seasons',
};

const toLink = (c: Crumb): { label: string; href?: string } =>
  typeof c === 'string' ? { label: c, href: GROUP_HREF[c] } : c;

/** Thanh trên: đường dẫn (mục nào có trang thì bấm được) và tên màn. */
export function PageTop({
  title,
  crumb = vi.admin.crumbCatalog,
}: {
  title: string;
  crumb?: Crumb | Crumb[];
}) {
  const items = Array.isArray(crumb) ? crumb : [crumb];
  return (
    <header className="flex h-[72px] flex-none items-center gap-4 border-b border-divider bg-surface px-7">
      <div className="flex flex-1 flex-col leading-tight">
        <nav aria-label={vi.admin.breadcrumb} className="text-xs text-text-muted">
          {items.map(toLink).map(({ label, href }) => (
            <span key={label}>
              {href ? (
                <Link href={href} className="hover:text-primary hover:underline">
                  {label}
                </Link>
              ) : (
                label
              )}
              {' / '}
            </span>
          ))}
          <span aria-current="page">{title}</span>
        </nav>
        <b className="text-xl tracking-tight">{title}</b>
      </div>
    </header>
  );
}

export function Content({ children }: { children: ReactNode }) {
  return <div className="flex min-h-0 flex-1 flex-col gap-3.5 px-7 py-[22px]">{children}</div>;
}

/** Hàng công cụ: tìm, tab, nút thêm. */
export function Toolbar({ children }: { children: ReactNode }) {
  return <div className="flex flex-wrap items-center gap-2.5">{children}</div>;
}

export function Spacer() {
  return <span className="flex-1" />;
}

export function TabLink({
  href,
  on,
  children,
}: {
  href: string;
  on: boolean;
  children: ReactNode;
}) {
  return (
    <Link
      href={href}
      className={`adm-tab ${on ? 'adm-tab-on' : ''}`}
      aria-current={on ? 'page' : undefined}
    >
      {children}
    </Link>
  );
}

/** Ô tìm kiếm gửi GET về chính trang (giữ các tham số lọc khác qua hidden). */
export function SearchBox({
  placeholder,
  value,
  keep = {},
}: {
  placeholder: string;
  value?: string;
  keep?: Record<string, string | undefined>;
}) {
  return (
    <form
      className="flex h-10 w-60 items-center rounded-md border-[1.5px] border-border bg-surface px-3"
      role="search"
    >
      {Object.entries(keep).map(([k, v]) =>
        v ? <input key={k} type="hidden" name={k} value={v} /> : null,
      )}
      <input
        name="q"
        defaultValue={value}
        placeholder={placeholder}
        aria-label={placeholder}
        className="w-full text-[13px] outline-none placeholder:text-text-disabled"
      />
    </form>
  );
}

export type Tone = 'ok' | 'info' | 'neu' | 'err';
const TONE: Record<Tone, string> = {
  ok: 'bg-success-soft text-primary',
  info: 'bg-secondary-soft text-secondary',
  neu: 'bg-neutral-soft text-text-muted',
  err: 'bg-danger-soft text-danger',
};

export function Badge({ tone, children }: { tone: Tone; children: ReactNode }) {
  return (
    <span
      className={`inline-flex h-6 items-center rounded-sm px-2 text-xs font-bold whitespace-nowrap ${TONE[tone]}`}
    >
      {children}
    </span>
  );
}

/** Bảng dạng lưới theo thiết kế. cols: tiêu đề; cột cuối là thao tác. */
export function Table({
  cols,
  template,
  children,
  footer,
}: {
  cols: readonly string[];
  template: string;
  children: ReactNode;
  footer?: ReactNode;
}) {
  return (
    <div className="flex min-h-0 flex-col overflow-hidden rounded-lg bg-surface shadow-sm">
      <div
        className="grid items-center border-b border-divider bg-surface-alt"
        style={{ gridTemplateColumns: template }}
      >
        {cols.map((c) => (
          <div key={c} className="adm-th">
            {c}
          </div>
        ))}
        <div className="adm-th" />
      </div>
      <div role="table">{children}</div>
      {footer}
    </div>
  );
}

/**
 * Dòng bảng. clickable: cả dòng bấm được, nhờ một link trong dòng có lớp `after:absolute after:inset-0` phủ kín dòng; nút khác trong
 * dòng (ActionCell) nằm trên lớp phủ nên vẫn bấm riêng được.
 */
export function Row({
  template,
  children,
  highlight,
  clickable,
}: {
  template: string;
  children: ReactNode;
  highlight?: boolean;
  clickable?: boolean;
}) {
  return (
    <div
      role="row"
      className={`grid items-center border-b border-divider ${highlight ? 'bg-row-highlight' : ''} ${clickable ? 'relative cursor-pointer hover:bg-surface-alt' : ''}`}
      style={{ gridTemplateColumns: template }}
    >
      {children}
    </div>
  );
}

export function Cell({ children, first }: { children?: ReactNode; first?: boolean }) {
  return (
    <div className={`adm-td min-w-0 break-words ${first ? 'font-bold' : ''}`}>
      {children ?? vi.admin.none}
    </div>
  );
}

export function ActionCell({ children }: { children: ReactNode }) {
  return (
    <div className="adm-td relative z-[1] flex justify-end gap-3.5 pl-0 whitespace-nowrap">
      {children}
    </div>
  );
}

export function EmptyRow({ text }: { text: string }) {
  return <p className="px-4 py-10 text-center text-text-muted">{text}</p>;
}

/** Phân trang: trang trước, số trang, trang sau. */
export function Pager({
  page,
  pageSize,
  total,
  link,
}: {
  page: number;
  pageSize: number;
  total: number;
  link: (page: number) => string;
}) {
  const pages = Math.max(1, Math.ceil(total / Math.max(pageSize, 1)));
  const from = total === 0 ? 0 : (page - 1) * pageSize + 1;
  const to = Math.min(total, page * pageSize);
  const cls =
    'flex h-8 min-w-8 items-center justify-center rounded-md border-[1.5px] px-2 text-[13px] font-bold';
  return (
    <div className="flex flex-none items-center gap-3 border-t border-divider px-4 py-2.5 text-[13px] text-text-muted">
      <span>{vi.admin.pageText(from, to, total)}</span>
      <Spacer />
      <nav className="flex gap-1.5">
        {page > 1 ? (
          <Link href={link(page - 1)} className={`${cls} border-border`} aria-label={vi.admin.prev}>
            ‹
          </Link>
        ) : null}
        {Array.from({ length: pages }, (_, i) => i + 1)
          .filter((p) => p === 1 || p === pages || Math.abs(p - page) <= 1)
          .map((p) => (
            <Link
              key={p}
              href={link(p)}
              className={`${cls} ${p === page ? 'border-primary bg-primary text-surface' : 'border-border text-text-secondary'}`}
            >
              {p}
            </Link>
          ))}
        {page < pages ? (
          <Link href={link(page + 1)} className={`${cls} border-border`} aria-label={vi.admin.next}>
            ›
          </Link>
        ) : null}
      </nav>
    </div>
  );
}

/** Thông báo xong việc góc trên phải (mẫu "Xong" trong thiết kế). Tự đóng sau 3 giây; thông báo lỗi giữ đến khi bấm ×. */
export function Toast({
  title,
  sub,
  next = [],
  closeHref,
  error,
}: {
  title: string;
  sub?: string;
  next?: string[];
  closeHref: string;
  /** Thông báo lỗi (viền, chữ đỏ, không có dấu ✓). */
  error?: boolean;
}) {
  return (
    <div
      role={error ? 'alert' : 'status'}
      className={`absolute top-[88px] right-7 z-30 flex w-[400px] flex-col gap-1.5 rounded-lg border-l-4 bg-surface px-4 py-3.5 shadow-lg ${error ? 'border-danger' : 'border-primary'}`}
    >
      {error ? null : <ToastAutoClose closeHref={closeHref} />}
      <div className="flex items-start gap-2">
        <b className={`flex-1 text-[15px] ${error ? 'text-danger' : 'text-primary'}`}>
          {error ? title : `✓ ${title}`}
        </b>
        <Link href={closeHref} className="text-text-muted" aria-label={vi.admin.close}>
          ×
        </Link>
      </div>
      {sub ? <span className="text-[13px] text-text-secondary">{sub}</span> : null}
      {next.length ? (
        <ul className="m-0 list-disc pl-4">
          {next.map((n) => (
            <li key={n} className="text-[13px] text-text-secondary">
              {n}
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  );
}

export { Drawer } from './drawer';
