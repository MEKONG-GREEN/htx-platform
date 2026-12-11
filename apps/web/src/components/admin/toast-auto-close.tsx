'use client';

import { useRouter } from 'next/navigation';
import { useEffect } from 'react';

/** Thời gian toast "Xong" hiển thị trước khi tự đóng. */
export const TOAST_AUTO_CLOSE_MS = 3000;

/** Tự đóng toast sau TOAST_AUTO_CLOSE_MS: đưa URL về closeHref như khi bấm ×, không thêm mục vào lịch sử. */
export function ToastAutoClose({ closeHref }: { closeHref: string }) {
  const router = useRouter();

  useEffect(() => {
    const id = setTimeout(() => router.replace(closeHref, { scroll: false }), TOAST_AUTO_CLOSE_MS);
    return () => clearTimeout(id);
  }, [router, closeHref]);

  return null;
}
