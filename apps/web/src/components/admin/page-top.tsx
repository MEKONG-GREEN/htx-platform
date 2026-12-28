import Link from 'next/link';
import { cookies } from 'next/headers';
import { ADMIN_DATA_SECTIONS, parseSessionUser, vi } from '@htx/shared';
import { USER_COOKIE } from '@/lib/session';
import { UserMenu } from './user-menu';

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

/** Thanh trên: đường dẫn (mục nào có trang thì bấm được), tên màn; góc phải là ô người dùng (bấm để Đăng xuất). */
export async function PageTop({
  title,
  crumb = vi.admin.crumbCatalog,
}: {
  title: string;
  crumb?: Crumb | Crumb[];
}) {
  const items = Array.isArray(crumb) ? crumb : [crumb];
  const user = parseSessionUser((await cookies()).get(USER_COOKIE)?.value);
  return (
    <header className="flex h-[72px] flex-none items-center gap-4 border-b border-divider bg-surface px-7 max-md:gap-2 max-md:px-4">
      <div className="flex min-w-0 flex-1 flex-col leading-tight">
        <nav aria-label={vi.admin.breadcrumb} className="truncate text-xs text-text-muted">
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
        <b className="truncate text-xl tracking-tight max-md:text-lg">{title}</b>
      </div>
      <UserMenu user={user} />
    </header>
  );
}
