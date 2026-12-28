'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { type ReactNode, useCallback, useId } from 'react';
import { vi } from '@htx/shared';
import { useDialogFocus } from './use-dialog-focus';

/** Drawer 620px bên phải, nền mờ; đóng bằng link về danh sách hoặc Esc. */
export function Drawer({
  title,
  sub,
  closeHref,
  children,
}: {
  title: string;
  sub?: string;
  closeHref: string;
  children: ReactNode;
}) {
  const router = useRouter();
  const titleId = useId();
  const close = useCallback(() => router.push(closeHref), [router, closeHref]);
  const panelRef = useDialogFocus<HTMLDivElement>(close);
  return (
    <>
      <Link
        href={closeHref}
        tabIndex={-1}
        aria-hidden="true"
        className="absolute inset-0 z-10 bg-sidebar/40"
      />
      <div
        ref={panelRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        tabIndex={-1}
        className="absolute top-0 right-0 bottom-0 z-20 flex w-[620px] max-w-full flex-col bg-surface shadow-xl outline-none"
      >
        <div className="flex h-[72px] flex-none items-center gap-3 border-b border-divider px-6">
          <div className="flex flex-1 flex-col leading-tight">
            <b id={titleId} className="text-lg">
              {title}
            </b>
            {sub ? <small className="text-xs text-text-muted">{sub}</small> : null}
          </div>
          <Link
            href={closeHref}
            className="flex size-9 items-center justify-center rounded-md border-[1.5px] border-border text-lg text-text-muted"
            aria-label={vi.admin.close}
          >
            ×
          </Link>
        </div>
        {children}
      </div>
    </>
  );
}
