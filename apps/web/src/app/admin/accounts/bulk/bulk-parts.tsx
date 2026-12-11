import type { ReactNode } from 'react';
import type { BulkRowError } from '@htx/api-client';
import { vi } from '@htx/shared';
import { Badge, Cell, Row, Table } from '@/components/admin/ui';

const t = vi.bulk;
const TEMPLATE = '80px minmax(0,1.2fr) minmax(0,1fr) minmax(0,2.4fr)';

type IconName = 'download' | 'upload' | 'file' | 'check' | 'info';

const PATHS: Record<IconName, ReactNode> = {
  download: (
    <>
      <path d="M12 4v11" />
      <path d="m7 10 5 5 5-5" />
      <path d="M5 20h14" />
    </>
  ),
  upload: (
    <>
      <path d="M12 16V5" />
      <path d="m7 10 5-5 5 5" />
      <path d="M5 20h14" />
    </>
  ),
  file: (
    <>
      <path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z" />
      <path d="M14 3v5h5" />
      <path d="m9 13 6 5m0-5-6 5" />
    </>
  ),
  check: <path d="m5 12.5 4.5 4.5L19 7.5" />,
  info: (
    <>
      <circle cx="12" cy="12" r="9" />
      <path d="M12 11v5" />
      <path d="M12 7.5v.5" />
    </>
  ),
};

export function Icon({ name, size = 18 }: { name: IconName; size?: number }) {
  return (
    <svg
      aria-hidden
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      {PATHS[name]}
    </svg>
  );
}

/** Một bước: số thứ tự (dấu tích khi xong), tiêu đề, lời dẫn, nội dung; đường nối dọc sang bước sau. */
export function Step({
  n,
  title,
  hint,
  done,
  last,
  children,
}: {
  n: number;
  title: string;
  hint: string;
  done?: boolean;
  last?: boolean;
  children: ReactNode;
}) {
  return (
    <li className="relative flex gap-4">
      {last ? null : (
        <span aria-hidden className="absolute top-10 bottom-0 left-[17px] w-0.5 bg-divider" />
      )}
      <span
        aria-hidden
        className={`z-10 flex size-9 flex-none items-center justify-center rounded-full text-sm font-bold ${done ? 'bg-primary text-surface' : 'border-[1.5px] border-primary-border bg-success-soft text-primary'}`}
      >
        {done ? <Icon name="check" size={18} /> : n}
      </span>
      <div className={`flex min-w-0 flex-1 flex-col gap-3 ${last ? '' : 'pb-7'}`}>
        <div className="flex flex-col gap-0.5 pt-1.5">
          <b className="text-base">{title}</b>
          <span className="text-[13px] text-text-muted">{hint}</span>
        </div>
        {children}
      </div>
    </li>
  );
}

/** Ô số liệu sau khi kiểm file. */
export function Stat({
  label,
  value,
  tone,
}: {
  label: string;
  value: number;
  tone?: 'ok' | 'err';
}) {
  const color = tone === 'ok' ? 'text-primary' : tone === 'err' ? 'text-danger' : 'text-text';
  const bg =
    tone === 'ok'
      ? 'bg-success-soft'
      : tone === 'err' && value > 0
        ? 'bg-danger-soft'
        : 'bg-surface-alt';
  return (
    <div className={`flex flex-col gap-0.5 rounded-md px-4 py-3 ${bg}`}>
      <span className="text-xs font-bold tracking-[.03em] text-text-muted">{label}</span>
      <b className={`text-2xl ${color}`}>{value}</b>
    </div>
  );
}

/** Bảng dòng lỗi: số dòng Excel, họ tên, SĐT đã che, lý do. */
export function ErrorRows({ rows }: { rows: BulkRowError[] }) {
  if (rows.length === 0) return null;
  return (
    <div className="flex flex-col gap-2">
      <p className="text-sm font-bold text-danger">{t.errorsTitle(rows.length)}</p>
      <Table cols={t.errorCols} template={TEMPLATE}>
        {rows.map((r) => (
          <Row key={r.row} template={TEMPLATE}>
            <Cell first>
              <Badge tone="err">{r.row}</Badge>
            </Cell>
            <Cell>{r.fullName || undefined}</Cell>
            <Cell>{r.phone || undefined}</Cell>
            <Cell>
              <span className="text-danger">{r.message}</span>
            </Cell>
          </Row>
        ))}
      </Table>
    </div>
  );
}

/** Cột Lưu ý bên phải: chế độ công tắc OTP đang áp dụng và các quy tắc chính. */
export function Notes({ otpOn }: { otpOn: boolean }) {
  return (
    <aside
      aria-labelledby="bulk-notes"
      className="flex flex-col gap-4 self-start rounded-lg bg-surface px-[22px] py-5 shadow-sm"
    >
      <div className="flex items-center gap-2 text-primary">
        <Icon name="info" />
        <b id="bulk-notes" className="text-base text-text">
          {t.asideTitle}
        </b>
      </div>
      <div
        className={`flex flex-col gap-1.5 rounded-md border-[1.5px] px-3.5 py-3 ${otpOn ? 'border-primary-border bg-row-highlight' : 'border-border bg-surface-alt'}`}
      >
        <div className="flex items-center gap-2">
          <b className="flex-1 text-sm">{t.otpLabel}</b>
          <Badge tone={otpOn ? 'ok' : 'neu'}>{otpOn ? vi.otpSetting.on : vi.otpSetting.off}</Badge>
        </div>
        <p className="text-[13px] text-text-secondary">{otpOn ? t.otpOnNote : t.otpOffNote}</p>
        <a href="/admin/settings/otp" className="adm-link text-[13px]">
          {t.otpChange}
        </a>
      </div>
      <ul className="flex list-disc flex-col gap-1.5 pl-4 text-[13px] text-text-secondary">
        {t.notes.map((n) => (
          <li key={n}>{n}</li>
        ))}
      </ul>
    </aside>
  );
}
