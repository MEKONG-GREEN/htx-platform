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
