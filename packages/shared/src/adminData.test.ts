import { describe, expect, it } from 'vitest';
import {
  activityText,
  activityTime,
  adminCell,
  adminColLabel,
  isAdminDataSection,
  scorePct,
  shortRange,
} from './adminData.js';

describe('adminData', () => {
  it('formats cells by column kind', () => {
    expect(adminCell('money', 'amount', '12400000')).toBe('12.400.000 đ');
    expect(adminCell('qty', 'area_ha', '86.5')).toBe('86,5 ha');
    expect(adminCell('qty', 'on_hand', '12.25')).toBe('12,25');
    expect(adminCell('date', 'done_on', '2026-11-25')).toBe('25/11/2026');
    expect(adminCell('text', 'plan', '')).toBeUndefined();
    expect(adminCell('masked', 'phone', '090****678')).toBe('090****678');
  });

  it('labels status values per column, same value can differ', () => {
    expect(adminCell('status', 'check', 'ok')).toBe('Đúng quy trình');
    expect(adminCell('status', 'alert', 'ok')).toBe('Đủ');
    expect(adminCell('status', 'qr', 'module_off')).toBe('Module QR tắt');
    expect(adminCell('status', 'payment', 'unpaid')).toBe('Chưa thu');
  });

  it('names columns per section', () => {
    expect(adminColLabel('contracts', 'code')).toBe('Hợp đồng');
    expect(adminColLabel('inventory', 'code')).toBe('Phiếu');
    expect(adminColLabel('services', 'recipient')).toBe('Thành viên HTX');
    expect(adminColLabel('tasks', 'recipient')).toBe('Người nhận');
  });

  it('accepts only the 7 sections', () => {
    expect(isAdminDataSection('diary')).toBe(true);
    expect(isAdminDataSection('collection')).toBe(false);
    expect(isAdminDataSection(undefined)).toBe(false);
  });

  it('writes activity text from audit action', () => {
    expect(activityText({ action: 'plan.create', htxName: 'HTX A', userName: 'Lê B' })).toBe(
      'HTX A · Lê B tạo kế hoạch',
    );
    expect(activityText({ action: 'season.create' })).toBe('Admin tạo mùa vụ');
    expect(activityText({ action: 'link.admin_approve', htxName: 'HTX A', userName: 'Lê B' })).toBe(
      'HTX A · Lê B duyệt liên kết dữ liệu',
    );
    expect(activityText({ action: 'password.change', userName: 'Lê B' })).toBe('Lê B đổi mật khẩu');
  });

  // Các mã audit_log backend đang ghi (trừ access.*, API đã bỏ).
  it.each(
    `byproduct.create byproduct.hide byproduct.params byproduct.show byproduct.update byproduct_price.create collection.create collection.step contract.buyer_sign contract.cancel contract.cancel_request contract.complete contract.create contract.payment contract.resend contract.sign contract.update crop.create crop.delete crop.update crop_group.create crop_group.delete crop_group.update diary.confirm diary.photo diary.unconfirm diary.update harvest.create harvest.delete harvest.finish harvest.update htx.activate htx.create htx.deactivate htx.profile_save htx.terms_accept htx.update issue.cancel issue.create issue.payment link.admin_approve link.admin_create link.admin_merge link.admin_reject link.grant link.owner_approve link.owner_reject link.request link.revoke livestock.create livestock.delete livestock.update livestock_breed.create livestock_breed.delete livestock_breed.update machine_type.create machine_type.update material.create material.hide material.show material.update password.change password.reset plan.close plan.create plan.remove plan.season plan.update process.close process.content process.create process.delete process.discard_draft process.publish qr.create receipt.cancel receipt.create receipt.photo receipt.update review.request season.close season.create season.update service.cancel service.create service.payment service.update setting.otp_enabled staff.create staff.status staff.update stock.minimum stocktake.create stocktake.draft stocktake.save team.create team.update user.create user.lock user.reset_password user.unlock user.update variety.create variety.update weigh.create weigh.photo weigh.return weigh.review weigh.sample`.split(
      ' ',
    ),
  )('writes %s in Vietnamese without the raw code', (action) => {
    const text = activityText({ action, userName: '#' });
    expect(text).not.toBe(activityText({ action: 'unknown.unknown', userName: '#' }));
    const words = text.split(' ');
    for (const code of action.split('.')) expect(words).not.toContain(code);
  });

  it('hides unknown codes behind a general sentence', () => {
    expect(activityText({ action: 'new_thing.do_it', userName: 'Lê B' })).toBe(
      'Lê B cập nhật dữ liệu',
    );
    expect(activityText({ action: 'plan.do_it', userName: 'Lê B' })).toBe('Lê B cập nhật kế hoạch');
  });

  it('shows activity time in Vietnam time', () => {
    const now = new Date('2026-12-08T03:00:00Z'); // 10:00 08/12 giờ VN
    expect(activityTime('2026-12-08T01:12:00Z', now)).toBe('08:12');
    expect(activityTime('2026-12-07T05:00:00Z', now)).toBe('Hôm qua');
    expect(activityTime('2026-11-29T05:00:00Z', now)).toBe('29/11');
  });

  it('short sowing range and score percent', () => {
    expect(shortRange('2026-11-18', '2026-11-25')).toBe('18/11 → 25/11');
    expect(scorePct('0.67')).toBe(67);
    expect(scorePct('1.00')).toBe(100);
  });
});
