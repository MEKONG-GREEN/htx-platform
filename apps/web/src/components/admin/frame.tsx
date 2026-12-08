import type { ReactNode } from 'react';
import { ApiClientError, adminHtxList } from '@htx/api-client';
import { vi } from '@htx/shared';
import { Sidebar } from '@/components/admin/sidebar';
import { load } from '@/lib/admin';

/** Khung trang Admin: thanh bên và nội dung. Chỉ Admin hệ thống vào được (API trả FORBIDDEN cho người khác). */
export async function AdminFrame({ children }: { children: ReactNode }) {
  let forbidden = false;
  try {
    await load((o) => adminHtxList({ pageSize: 1 }, o));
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
