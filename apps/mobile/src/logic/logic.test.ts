import {
  ApiClientError,
  type Membership,
  type ModuleAccess,
  type Notification,
} from '@htx/api-client';
import { describe, expect, it } from 'vitest';
import { checkAreas, errorListText, fieldErrors, firstError, parseArea, sumAreas } from './area';
import {
  afterLogin,
  checkNewPassword,
  isOtp,
  loginErrorText,
  onlyRole,
  resendLeft,
  roleCards,
  validHtx,
} from './auth';
import { lunarMonthsOf, monthGrid, shiftMonth } from './calendar';
import { dayTitle, homeTiles, moduleAccess } from './home';
import { groupByDay } from './notifications';

const membership = (over: Partial<Membership> = {}): Membership => ({
  htxId: 'h1',
  htxName: 'HTX Cây Trôm',
  householdCount: 42,
  lastSelectedAt: null,
  role: 'manager',
  position: null,
  permissions: {},
  ...over,
});

describe('Banner lỗi khi lưu', () => {
  it('ghi rõ câu lỗi của cả trường không có ô trên màn (planId)', () => {
    const t = errorListText({ planId: 'Kế hoạch chưa tới bước Thu hoạch', quantity: 'Sai' });
    expect(t.split('\n')).toEqual([
      'Còn 2 chỗ cần sửa, sửa xong bấm lưu lại:',
      '• Kế hoạch chưa tới bước Thu hoạch',
      '• Sai',
    ]);
    expect(firstError({ planId: 'A' })).toBe('A');
    expect(firstError({})).toBeUndefined();
  });
});

describe('Phiên: HTX đang chọn', () => {
  const ms = [{ htxId: 'h-moi' }];
  it('HTX của tài khoản trước thì quay về HTX đầu tiên, chọn lại vai trò', () => {
    expect(validHtx({ htxId: 'h-cu', roleChosen: true, memberships: ms })).toEqual({
      htxId: 'h-moi',
      roleChosen: false,
      memberships: ms,
    });
  });
  it('HTX đúng thì giữ nguyên', () => {
    const s = { htxId: 'h-moi', roleChosen: true, memberships: ms };
    expect(validHtx(s)).toBe(s);
  });
});

describe('FN-09 Đăng nhập', () => {
  it('AC-02: sai mật khẩu hiện số lần thử còn lại', () => {
    const err = new ApiClientError(401, 'INVALID_CREDENTIALS', 'Sai tài khoản hoặc mật khẩu', {
      remainingAttempts: 3,
    });
    expect(loginErrorText(err)).toBe('Sai tài khoản hoặc mật khẩu. Còn 3 lần thử.');
  });

  it('AC-03: mật khẩu tạm phải đổi trước khi vào app; B4: còn lại vào Chọn vai trò', () => {
    expect(afterLogin({ mustChangePassword: true })).toBe('/DoiMatKhau');
    expect(afterLogin({ mustChangePassword: false })).toBe('/ChonVaiTro');
  });

  it('tài khoản khóa, mất mạng', () => {
    expect(loginErrorText(new ApiClientError(423, 'ACCOUNT_LOCKED', 'x'))).toContain(
      'Liên hệ quản trị viên',
    );
    expect(loginErrorText(new TypeError('Network request failed'))).toBe(
      'Không kết nối được máy chủ, kiểm tra mạng',
    );
  });

  it('lỗi khác của máy chủ: kèm câu của ô sai đầu tiên (form đổi, đặt mật khẩu)', () => {
    const err = new ApiClientError(400, 'VALIDATION_FAILED', 'Dữ liệu chưa hợp lệ', [
      { path: 'password', message: 'Mật khẩu ít nhất 8 ký tự' },
    ]);
    expect(loginErrorText(err)).toBe('Dữ liệu chưa hợp lệ: Mật khẩu ít nhất 8 ký tự');
    expect(loginErrorText(new ApiClientError(500, 'INTERNAL_ERROR', 'Lỗi máy chủ'))).toBe(
      'Lỗi máy chủ',
    );
  });
});

describe('FN-10 Quên, đặt mật khẩu mới', () => {
  it('BR-01: ít nhất 8 ký tự, có cả chữ và số; hai mật khẩu phải giống nhau', () => {
    expect(checkNewPassword('abc12345', 'abc12345')).toEqual({});
    expect(checkNewPassword('abcdefgh', 'abcdefgh').password).toBeDefined();
    expect(checkNewPassword('12345678', '12345678').password).toBeDefined();
    expect(checkNewPassword('ab1', 'ab1').password).toBeDefined();
    expect(checkNewPassword('abc12345', 'abc12346').confirm).toBe('Hai mật khẩu chưa giống nhau');
  });

  it('BR-02: OTP 6 số; gửi lại sau 60 giây', () => {
    expect(isOtp('123456')).toBe(true);
    expect(isOtp('12345')).toBe(false);
    expect(isOtp('12345a')).toBe(false);
    expect(resendLeft(0, 15_000)).toBe(45);
    expect(resendLeft(0, 61_000)).toBe(0);
  });
});

describe('FN-11 Chọn vai trò', () => {
  it('AC-01: vai trò chưa gán không chọn được; vai trò được gán kèm HTX và "Lần trước"', () => {
    const cards = roleCards([membership({ lastSelectedAt: '2026-12-01T00:00:00Z' })]);
    expect(cards.map((c) => [c.role, c.membership !== null, c.last])).toEqual([
      ['manager', true, true],
      ['staff', false, false],
    ]);
    expect(cards[0]?.sub).toBe('HTX Cây Trôm · quản lý 42 nông hộ');
  });

  it('BR-01: Admin không có vai trò nào trên app', () => {
    expect(roleCards([]).every((c) => c.membership === null)).toBe(true);
  });

  it('chỉ một vai trò được gán thì vào thẳng vai trò đó; không có vai trò nào thì vẫn ở màn chọn', () => {
    expect(onlyRole(roleCards([membership()]))?.role).toBe('manager');
    expect(onlyRole(roleCards([membership({ role: 'staff' })]))?.role).toBe('staff');
    expect(onlyRole(roleCards([]))).toBeNull();
  });
});

describe('FN-28 Trang chủ', () => {
  const modules = (over: Partial<Record<string, Partial<ModuleAccess>>>): ModuleAccess[] =>
    (
      [
        'plan',
        'diary',
        'staff',
        'inventory',
        'service',
        'sales',
        'qr',
        'task',
        'linking',
        'report',
      ] as const
    ).map((m) => ({
      module: m,
      enabled: true,
      level: 'none',
      ...over[m],
    }));

  it('AC-01: hai người cùng HTX khác quyền thấy lưới module khác nhau; quyền Xem có nhãn "Chỉ xem"', () => {
    const manager = homeTiles(
      modules({
        plan: { level: 'edit' },
        sales: { level: 'edit' },
        report: { enabled: false, level: 'none' },
      }),
    );
    const staff = homeTiles(modules({ plan: { level: 'view' } }));
    expect(manager.map((t) => t.module)).toEqual(['plan', 'sales']);
    expect(staff).toEqual([{ module: 'plan', viewOnly: true }]);
  });

  it('AC-02: mở module không có quyền ra màn khóa', () => {
    const home = { modules: modules({ plan: { level: 'view' }, report: { enabled: false } }) };
    expect(moduleAccess(home, 'plan')).toBe('ok');
    expect(moduleAccess(home, 'sales')).toBe('noPermission');
    expect(moduleAccess(home, 'report')).toBe('disabled');
    expect(moduleAccess(home, 'khong-co')).toBe('disabled');
  });

  it('B1: ngày dương và âm như artboard', () => {
    expect(dayTitle(new Date('2026-12-01T02:00:00Z'))).toBe('Thứ Ba, 01/12 (23/10 ÂL)');
    expect(dayTitle(new Date('2026-11-29T18:00:00Z'))).toBe('Thứ Hai, 30/11 (22/10 ÂL)');
  });

  it('thông báo nhóm theo ngày giờ Việt Nam', () => {
    const n = (id: string, createdAt: string): Notification => ({
      id,
      type: 'task_due',
      title: id,
      body: '',
      link: null,
      createdAt,
      readAt: null,
    });
    const groups = groupByDay(
      [
        n('a', '2026-11-30T00:30:00Z'),
        n('b', '2026-11-29T17:01:00Z'),
        n('c', '2026-11-27T03:00:00Z'),
      ],
      new Date('2026-11-30T05:00:00Z'),
    );
    expect(groups.map((g) => [g.label, g.items.length])).toEqual([
      ['Hôm nay · 30/11', 2],
      ['27/11', 1],
    ]);
  });
});

describe('FN-12 Khai báo HTX', () => {
  it('đọc diện tích dạng chuỗi, tối đa 3 chữ số lẻ', () => {
    expect(parseArea('86.5')).toBe(86500n);
    expect(parseArea('10,25')).toBe(10250n);
    expect(parseArea('1.2345')).toBeNull();
  });

  it('ngoại lệ: chưa có dòng diện tích, dòng trống hoặc 0; lỗi từ API tô đúng ô', () => {
    expect(checkAreas([])).toEqual({ areas: 'Nhập diện tích ít nhất một loại' });
    expect(
      checkAreas([
        { cropId: 'a', areaHa: '' },
        { cropId: 'b', areaHa: '0' },
        { cropId: 'c', areaHa: '12,5' },
      ]),
    ).toEqual({
      'areas.0.areaHa': 'Nhập diện tích',
      'areas.1.areaHa': 'Diện tích phải là số lớn hơn 0, tối đa 3 chữ số lẻ',
    });
    expect(checkAreas([{ cropId: 'a', areaHa: '86.5' }])).toEqual({});
    const err = new ApiClientError(400, 'VALIDATION_FAILED', 'x', [
      { path: 'registrationNo', message: 'Số ĐKKD này đã có HTX Tân Phú đăng ký' },
    ]);
    expect(fieldErrors(err)).toEqual({ registrationNo: 'Số ĐKKD này đã có HTX Tân Phú đăng ký' });
  });

  it('tổng diện tích cộng các dòng hợp lệ, bỏ dòng đang gõ dở', () => {
    expect(
      sumAreas([
        { cropId: 'a', areaHa: '86,5' },
        { cropId: 'b', areaHa: '24' },
        { cropId: 'c', areaHa: '12.5' },
        { cropId: 'd', areaHa: 'abc' },
      ]),
    ).toBe('123');
    expect(sumAreas([])).toBe('0');
  });
});

describe('FN-29 Lịch thời tiết', () => {
  it('AC-01: ô lịch có âm lịch Việt Nam, đánh dấu Mùng 1, Rằm; tuần bắt đầu Thứ Hai', () => {
    const weeks = monthGrid(2026, 2, [{ date: '2026-02-16', rainMm: '12' }], '2026-02-17');
    expect(weeks[0]?.[0]).toBeNull(); // 01/02/2026 là Chủ nhật
    const cells = weeks.flat().filter((c) => c !== null);
    const tet = cells.find((c) => c.iso === '2026-02-17');
    expect(tet).toMatchObject({ lunar: 'T1', lunarMark: true, today: true });
    expect(cells.find((c) => c.iso === '2026-02-16')?.rainMm).toBe('12');
    expect(cells.find((c) => c.iso === '2026-03-03')).toBeUndefined();
    expect(lunarMonthsOf(2026, 11)).toEqual([9, 10]);
  });

  it('chuyển tháng qua năm', () => {
    expect(shiftMonth(2026, 1, -1)).toEqual({ year: 2025, month: 12 });
    expect(shiftMonth(2026, 12, 1)).toEqual({ year: 2027, month: 1 });
  });
});
