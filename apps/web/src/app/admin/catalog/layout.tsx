import { ApiClientError, adminCatalogListCrops } from '@htx/api-client';
import { vi } from '@htx/shared';
import { Sidebar } from '@/components/admin/sidebar';
import { load } from '@/lib/admin';

/** Khung Admin danh mục dùng chung. Chỉ Admin hệ thống vào được (API trả FORBIDDEN cho người khác). */
export default async function CatalogLayout({ children }: LayoutProps<'/admin/catalog'>) {
  let forbidden = false;
  try {
    await load((o) => adminCatalogListCrops(o));
  } catch (err) {
    if (!(err instanceof ApiClientError) || err.status !== 403) throw err;
    forbidden = true;
  }
  return (
    <div className="relative flex min-h-screen overflow-hidden bg-background text-sm leading-normal">
      <Sidebar />
      <div className="flex min-w-0 flex-1 flex-col">
        {forbidden ? (
          <p className="m-8 rounded-lg bg-surface p-6 text-text-muted">{vi.admin.forbidden}</p>
        ) : (
          children
        )}
      </div>
    </div>
  );
}
