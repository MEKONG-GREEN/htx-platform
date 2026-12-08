import { vi } from '@htx/shared';
import { Content, PageTop } from '@/components/admin/ui';
import { otpEnabled } from '../data';
import { BulkForm } from './bulk-form';

/** Màn Tạo hàng loạt (FN-08 B4, B5; chưa có artboard, thiết kế theo BRD). */
export default async function WebTaoHangLoat() {
  const otpOn = await otpEnabled();
  return (
    <>
      <PageTop title={vi.bulk.title} crumb={vi.admin.navManage} />
      <Content>
        <p className="text-sm text-text-muted">{vi.bulk.sub}</p>
        <BulkForm otpOn={otpOn} listHref="/admin/accounts" />
      </Content>
    </>
  );
}
