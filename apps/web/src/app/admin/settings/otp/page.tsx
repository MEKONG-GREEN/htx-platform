import { adminSettingsOtpHistory } from '@htx/api-client';
import { formatDateTime, vi } from '@htx/shared';
import { Badge, Cell, Content, EmptyRow, Row, Table, Toast } from '@/components/admin/ui';
import { PageTop } from '@/components/admin/page-top';
import { load } from '@/lib/admin';
import { otpEnabled } from '../../accounts/data';
import { OtpForm } from './otp-form';

const t = vi.otpSetting;
const TEMPLATE = '170px 90px minmax(0,1fr) minmax(0,2fr)';

/**
 * Màn Cấu hình OTP (FN-08 luồng phụ, BR-04, BR-05; chưa có artboard, thiết kế theo BRD): công tắc toàn hệ thống,
 * mặc định Bật, mỗi lần đổi lưu người, thời điểm, lý do. Bố cục: thẻ trạng thái (Bật/Tắt khác nhau thế nào, chế độ
 * đang áp dụng được đánh dấu), thẻ đổi công tắc, rồi lịch sử.
 */
export default async function WebCauHinhOtp({ searchParams }: PageProps<'/admin/settings/otp'>) {
  const sp = await searchParams;
  const [enabled, history] = await Promise.all([
    otpEnabled(),
    load((o) => adminSettingsOtpHistory(o)),
  ]);
  const done = sp.done === 'on' || sp.done === 'off' ? sp.done : undefined;
  const last = history.items[0];
  return (
    <>
      <PageTop title={t.title} crumb={vi.admin.navManage} />
      <Content>
        <p className="text-sm text-text-muted">{t.sub}</p>

        <div className="grid gap-3.5 xl:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
          <section
            aria-labelledby="otp-status"
            className="flex flex-col gap-4 rounded-lg bg-surface px-[22px] py-5 shadow-sm"
          >
            <div className="flex items-center gap-3.5">
              <StatusIcon on={enabled} />
              <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span
                  id="otp-status"
                  className="text-xs font-bold tracking-[.03em] text-text-muted"
                >
                  {t.status}
                </span>
                <b className="text-base">{enabled ? t.statusOn : t.statusOff}</b>
                <span className="text-[13px] text-text-muted">
                  {last
                    ? t.lastChange(formatDateTime(last.changedAt), last.changedBy ?? null)
                    : t.neverChanged}
                </span>
              </div>
              <Badge tone={enabled ? 'ok' : 'neu'}>{enabled ? t.on : t.off}</Badge>
            </div>
            <div className="grid gap-3 md:grid-cols-2">
              <Mode title={t.whenOn} points={t.pointsOn} active={enabled} />
              <Mode title={t.whenOff} points={t.pointsOff} active={!enabled} />
            </div>
          </section>

          <section
            aria-labelledby="otp-change"
            className="flex flex-col gap-4 rounded-lg bg-surface px-[22px] py-5 shadow-sm"
          >
            <div className="flex flex-col gap-0.5">
              <b id="otp-change" className="text-base">
                {enabled ? t.changeOff : t.changeOn}
              </b>
              <span className="text-[13px] text-text-muted">{t.changeHint}</span>
            </div>
            <OtpForm key={String(enabled)} enabled={enabled} />
          </section>
        </div>

        <div className="mt-2 flex items-baseline gap-2">
          <h2 className="text-base font-bold">{t.history}</h2>
          <span className="text-[13px] text-text-muted">
            {t.historyCount(history.items.length)}
          </span>
        </div>
        <Table cols={t.historyCols} template={TEMPLATE}>
          {history.items.length === 0 ? <EmptyRow text={vi.common.empty} /> : null}
          {history.items.map((h) => (
            <Row key={h.changedAt} template={TEMPLATE}>
              <Cell first>{formatDateTime(h.changedAt)}</Cell>
              <Cell>
                <Badge tone={h.enabled ? 'ok' : 'neu'}>
                  {h.enabled ? t.changedOn : t.changedOff}
                </Badge>
              </Cell>
              <Cell>{h.changedBy ?? undefined}</Cell>
              <Cell>{h.reason ?? undefined}</Cell>
            </Row>
          ))}
        </Table>
      </Content>
      {done ? <Toast title={t.done(done === 'on')} closeHref="/admin/settings/otp" /> : null}
    </>
  );
}

/** Biểu tượng trạng thái: phong bì trong vòng tròn, xanh khi Bật, xám khi Tắt. */
function StatusIcon({ on }: { on: boolean }) {
  return (
    <span
      aria-hidden
      className={`flex size-11 flex-none items-center justify-center rounded-full ${on ? 'bg-success-soft text-primary' : 'bg-neutral-soft text-text-muted'}`}
    >
      <svg
        width="22"
        height="22"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="2"
      >
        <rect x="3" y="5" width="18" height="14" rx="2" />
        <path d="m3 7 9 6 9-6" />
        {on ? null : <path d="M4 4l16 16" />}
      </svg>
    </span>
  );
}

/** Ô mô tả một chế độ; chế độ đang áp dụng có viền xanh và nhãn "Đang áp dụng". */
function Mode({
  title,
  points,
  active,
}: {
  title: string;
  points: readonly string[];
  active: boolean;
}) {
  return (
    <div
      className={`flex flex-col gap-2 rounded-md border-[1.5px] px-3.5 py-3 ${active ? 'border-primary-border bg-row-highlight' : 'border-border bg-surface-alt'}`}
    >
      <div className="flex items-center gap-2">
        <b className="flex-1 text-sm">{title}</b>
        {active ? <Badge tone="ok">{vi.otpSetting.current}</Badge> : null}
      </div>
      <ul className="flex list-disc flex-col gap-1 pl-4 text-[13px] text-text-secondary">
        {points.map((p) => (
          <li key={p}>{p}</li>
        ))}
      </ul>
    </div>
  );
}
