import { adminAccountsBulkTemplate } from '@htx/api-client';
import { load } from '@/lib/admin';

/** Tải file Excel mẫu tạo tài khoản hàng loạt (FN-08 B4); token Admin nằm trong cookie nên tải qua web. */
export async function GET(): Promise<Response> {
  const file = await load((o) => adminAccountsBulkTemplate(o));
  return new Response(file, {
    headers: {
      'Content-Type': 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
      'Content-Disposition': 'attachment; filename="mau-tao-tai-khoan.xlsx"',
      'Cache-Control': 'no-store',
    },
  });
}
