import type { ReactNode } from 'react';
import { vi } from '@htx/shared';

/** Khung trang công khai (bên mua ký hợp đồng, người mua quét QR): một cột kiểu điện thoại. */
export function PublicShell({ children }: { children: ReactNode }) {
  return (
    <main className="mx-auto flex w-full max-w-md flex-1 flex-col gap-4 bg-background p-5">
      <p className="text-sm font-bold text-primary">{vi.app.name}</p>
      {children}
    </main>
  );
}

export function Card({ children, className = '' }: { children: ReactNode; className?: string }) {
  return (
    <section className={`rounded-lg bg-surface p-4 shadow-sm ${className}`}>{children}</section>
  );
}

/** Cặp nhãn – giá trị một dòng. Giá trị trống thì bỏ dòng. */
export function Kv({ label, value }: { label: string; value?: string | null }) {
  if (!value) return null;
  return (
    <div className="flex gap-3 border-b border-divider py-2 text-sm last:border-b-0">
      <span className="w-32 flex-none text-text-muted">{label}</span>
      <span className="flex-1 font-medium">{value}</span>
    </div>
  );
}

export function Badge({ tone, children }: { tone: 'ok' | 'wait' | 'muted'; children: ReactNode }) {
  const cls =
    tone === 'ok'
      ? 'bg-success-soft text-primary'
      : tone === 'wait'
        ? 'bg-warning-soft text-warning'
        : 'bg-neutral-soft text-text-muted';
  return <span className={`rounded-full px-2.5 py-0.5 text-xs font-bold ${cls}`}>{children}</span>;
}

/** Trang báo trạng thái cuối (đã xong, hết hạn, không tìm thấy). */
export function Notice({
  title,
  body,
  tone,
  children,
}: {
  title: string;
  body?: string;
  tone: 'ok' | 'danger' | 'muted';
  children?: ReactNode;
}) {
  const dot = tone === 'ok' ? 'bg-primary' : tone === 'danger' ? 'bg-danger' : 'bg-text-disabled';
  return (
    <Card className="flex flex-col items-center gap-2 py-8 text-center">
      <span aria-hidden className={`mb-2 size-12 rounded-full ${dot}`} />
      <h1 className="text-xl font-extrabold tracking-tight">{title}</h1>
      {body ? <p className="text-sm text-text-muted">{body}</p> : null}
      {children}
    </Card>
  );
}
