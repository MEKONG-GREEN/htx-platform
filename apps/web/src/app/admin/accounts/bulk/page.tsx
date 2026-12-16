import { vi } from '@htx/shared';
import { Content } from '@/components/admin/ui';
import { PageTop } from '@/components/admin/page-top';
import { otpEnabled } from '../data';
import { BulkForm } from './bulk-form';

/** Màn Tạo hàng loạt (FN-08 B4, B5; chưa có artboard, thiết kế theo BRD): ba bước bên trái, cột Lưu ý bên phải. */
export default async function WebTaoHangLoat() {
  const otpOn = await otpEnabled();
  return (
    <>
      <PageTop
        title={vi.bulk.title}
        crumb={[vi.admin.navManage, { label: vi.account.title, href: '/admin/accounts' }]}
      />
      <Content>
        <BulkForm otpOn={otpOn} listHref="/admin/accounts" />
      </Content>
    </>
  );
}
