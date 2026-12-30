'use client';

import { useEffect, useId, useRef, useState } from 'react';
import { avatarInitial, vi } from '@htx/shared';
import { logoutAction } from '@/app/admin/login/actions';

interface UserMenuProps {
  /** null khi phiên đăng nhập cũ chưa có cookie tên: hiện chữ chung. */
  user: { fullName: string; isPlatformAdmin: boolean } | null;
}

/**
 * Ô người dùng góc trên bên phải: ảnh đại diện (chữ đầu tên gọi), họ tên, vai trò. Bấm mở menu có Đăng xuất; bấm ra
 * ngoài hoặc Esc thì đóng.
 */
export function UserMenu({ user }: UserMenuProps) {
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  const signOut = useRef<HTMLButtonElement>(null);
  const id = useId();
  const name = user?.fullName || vi.admin.userFallback;
  const role = user?.isPlatformAdmin ? vi.account.role.admin : undefined;

  useEffect(() => {
    if (!open) return;
    // Mở menu thì đưa con trỏ bàn phím vào mục đầu (Đăng xuất).
    signOut.current?.focus();
    const onDown = (e: PointerEvent) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false);
    };
    document.addEventListener('pointerdown', onDown);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('pointerdown', onDown);
      document.removeEventListener('keydown', onKey);
    };
  }, [open]);

  return (
    <div ref={box} className="relative flex-none">
      <button
        type="button"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={id}
        aria-label={vi.admin.userMenu}
        onClick={() => setOpen((v) => !v)}
        className="flex cursor-pointer items-center gap-2.5 rounded-lg px-2 py-1.5 text-left hover:bg-background focus-visible:outline-2 focus-visible:outline-primary"
      >
        <span
          aria-hidden
          className="flex size-9 flex-none items-center justify-center rounded-full bg-primary text-base font-bold text-surface"
        >
          {avatarInitial(name)}
        </span>
        <span className="flex flex-col leading-tight max-md:hidden">
          <b className="max-w-[200px] truncate text-sm">{name}</b>
          {role ? <span className="text-xs text-text-muted">{role}</span> : null}
        </span>
        <span aria-hidden className={`text-xs text-text-muted ${open ? 'rotate-180' : ''}`}>
          ▾
        </span>
      </button>
      <div
        id={id}
        role="menu"
        hidden={!open}
        className="absolute top-full right-0 z-20 mt-1 w-56 rounded-lg border border-border bg-surface p-1.5 shadow-lg"
      >
        <form action={logoutAction}>
          <button
            ref={signOut}
            type="submit"
            role="menuitem"
            className="flex h-10 w-full cursor-pointer items-center rounded-md px-3 text-left text-sm font-bold text-danger hover:bg-danger-soft"
          >
            {vi.auth.signOut}
          </button>
        </form>
      </div>
    </div>
  );
}
