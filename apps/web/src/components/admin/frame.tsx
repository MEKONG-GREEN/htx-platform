import type { ReactNode } from 'react';
import { ApiClientError, adminHtxList, adminLinkList } from '@htx/api-client';
import { vi } from '@htx/shared';
import { Sidebar } from '@/components/admin/sidebar';
import { load } from '@/lib/admin';

/** Khung trang Admin: thanh bên (kèm số liên kết chờ Admin duyệt, FN-27) và nội dung. Chỉ Admin hệ thống vào được (API trả FORBIDDEN cho người khác). */
export async function AdminFrame({ children }: { children: ReactNode }) {
  let forbidden = false;
  let pendingLinks = 0;
  try {
    const [, links] = await Promise.all([
      load((o) => adminHtxList({ pageSize: 1 }, o)),
      load((o) => adminLinkList({ pageSize: 1, tab: 'pending_admin' }, o)),
    ]);
    pendingLinks = links.counts.pendingAdmin;
  } catch (err) {
    if (!(err instanceof ApiClientError) || err.status !== 403) throw err;
    forbidden = true;
  }
  return (
    <div className="relative flex min-h-screen overflow-hidden bg-background text-sm leading-normal max-md:flex-col">
      <Sidebar pendingLinks={pendingLinks} />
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
