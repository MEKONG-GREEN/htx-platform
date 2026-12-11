'use client';

import { vi } from '@htx/shared';

/**
 * Lỗi khi dựng trang Admin, gồm lúc API trục trặc tạm thời nên proxy chưa làm mới được token (lib/admin.ts
 * `adminAuth`). Không đăng xuất; người dùng bấm Thử lại khi API hoạt động lại.
 */
export default function AdminError({ reset }: { error: Error; reset: () => void }) {
  return (
    <main className="mx-auto mt-24 max-w-md px-6 text-center">
      <p className="text-[15px] text-text">{vi.form.offline}</p>
      <button type="button" className="adm-btn mt-4" onClick={reset}>
        {vi.common.retry}
      </button>
    </main>
  );
}
