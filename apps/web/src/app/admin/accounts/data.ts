import 'server-only';
import { adminHtxGet, adminHtxList, authSettings } from '@htx/api-client';
import type { ModuleKey } from '@htx/shared';
import { load } from '@/lib/admin';
import type { HtxOption } from './account-form';

/** HTX đang hoạt động để chọn khi tạo tài khoản (đọc tối đa 10 trang 100 HTX). */
export async function activeHtxOptions(): Promise<HtxOption[]> {
  const out: HtxOption[] = [];
  for (let page = 1; page <= 10; page++) {
    const l = await load((o) => adminHtxList({ status: 'active', page, pageSize: 100 }, o));
    out.push(
      ...l.items.map((h) => ({
        id: h.id,
        name: h.name,
        enabledModules: h.enabledModules as ModuleKey[],
      })),
    );
    if (page * l.pageSize >= l.total) break;
  }
  return out;
}

/**
 * HTX để chọn khi sửa tài khoản: thêm HTX của tài khoản nếu HTX đó không có trong danh sách đang hoạt động
 * (đang tạm dừng), để form vẫn biết module HTX bật và hiện bảng quyền đã lưu.
 */
export async function withAccountHtx(
  options: HtxOption[],
  htxId: string | null | undefined,
): Promise<HtxOption[]> {
  if (!htxId || options.some((h) => h.id === htxId)) return options;
  const h = await load((o) => adminHtxGet(htxId, o));
  return [...options, { id: h.id, name: h.name, enabledModules: h.enabledModules as ModuleKey[] }];
}

/** Công tắc "Gửi OTP và email kích hoạt" hiện tại (FN-08 BR-04). */
export async function otpEnabled(): Promise<boolean> {
  return (await authSettings()).data.otpEnabled;
}
