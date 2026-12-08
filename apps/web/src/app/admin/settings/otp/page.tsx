import { adminSettingsOtpHistory } from '@htx/api-client';
import { formatDateTime, vi } from '@htx/shared';
import { Badge, Cell, Content, EmptyRow, PageTop, Row, Table, Toast } from '@/components/admin/ui';
import { load } from '@/lib/admin';
import { otpEnabled } from '../../accounts/data';
import { OtpForm } from './otp-form';

const t = vi.otpSetting;
const TEMPLATE = 'minmax(0,1fr) 90px minmax(0,1fr) minmax(0,2fr)';

/**
 * Màn Cấu hình OTP (FN-08 luồng phụ, BR-04, BR-05; chưa có artboard, thiết kế theo BRD): công tắc toàn hệ thống,
 * mặc định Bật, mỗi lần đổi lưu người, thời điểm, lý do.
 */
export default async function WebCauHinhOtp({ searchParams }: PageProps<'/admin/settings/otp'>) {
  const sp = await searchParams;
  const [enabled, history] = await Promise.all([
    otpEnabled(),
    load((o) => adminSettingsOtpHistory(o)),
  ]);
  const done = sp.done === 'on' || sp.done === 'off' ? sp.done : undefined;
  return (
    <>
      <PageTop title={t.title} crumb={vi.admin.navManage} />
      <Content>
        <p className="text-sm text-text-muted">{t.sub}</p>
        <div className="flex items-center gap-3">
          <Badge tone={enabled ? 'ok' : 'neu'}>{enabled ? t.on : t.off}</Badge>
        </div>
        <OtpForm key={String(enabled)} enabled={enabled} />
        <p className="mt-4 font-semibold">{t.history}</p>
        <Table cols={t.historyCols} template={TEMPLATE}>
          {history.items.length === 0 ? <EmptyRow text={vi.common.empty} /> : null}
          {history.items.map((h) => (
            <Row key={h.changedAt} template={TEMPLATE}>
              <Cell first>{formatDateTime(h.changedAt)}</Cell>
              <Cell>{h.enabled ? t.changedOn : t.changedOff}</Cell>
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
