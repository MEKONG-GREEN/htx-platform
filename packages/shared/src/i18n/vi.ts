import type { ErrorCode } from '../errors.js';
import type { ModuleKey, PermissionLevel, Position } from '../modules.js';

/**
 * Toàn bộ chữ hiển thị cho người dùng. Không viết chữ tiếng Việt thẳng trong component;
 * thêm khóa ở đây rồi dùng lại cho cả mobile, web và message lỗi của API.
 */
export const vi = {
  app: {
    name: 'HTX Số',
    tagline: 'Quản lý hợp tác xã nông nghiệp',
  },
  common: {
    save: 'Lưu',
    cancel: 'Hủy',
    retry: 'Thử lại',
    loading: 'Đang tải…',
    empty: 'Chưa có dữ liệu',
    offlinePending: 'Chưa đồng bộ',
    required: 'Bắt buộc',
  },
  auth: {
    title: 'Đăng nhập',
    phone: 'Số điện thoại',
    phonePlaceholder: 'Đủ 10 số',
    password: 'Mật khẩu',
    submit: 'Đăng nhập',
    forgot: 'Quên mật khẩu?',
    chooseHtx: 'Chọn hợp tác xã',
    signedInAs: 'Đã đăng nhập',
    signOut: 'Đăng xuất',
  },
  module: {
    plan: 'Kế hoạch sản xuất',
    diary: 'Nhật ký, sản lượng',
    household: 'Nông hộ',
    inventory: 'Kho vật tư',
    service: 'Thuê, mua dịch vụ',
    sales: 'Hợp đồng bán hàng',
    qr: 'Xác thực QR',
    task: 'Công việc',
    linking: 'Liên kết HTX',
    report: 'Báo cáo',
  } satisfies Record<ModuleKey, string>,
  permission: {
    none: 'Không',
    view: 'Xem',
    edit: 'Nhập',
  } satisfies Record<PermissionLevel, string>,
  position: {
    director: 'Giám đốc',
    technician: 'Tổ kỹ thuật',
    accountant: 'Kế toán',
    storekeeper: 'Thủ kho',
    member: 'Xã viên',
  } satisfies Record<Position, string>,
  error: {
    VALIDATION_FAILED: 'Dữ liệu chưa hợp lệ',
    UNAUTHENTICATED: 'Phiên đăng nhập đã hết, vui lòng đăng nhập lại',
    INVALID_CREDENTIALS: 'Số điện thoại hoặc mật khẩu không đúng',
    ACCOUNT_LOCKED: 'Tài khoản tạm khóa do nhập sai 5 lần, thử lại sau 15 phút',
    FORBIDDEN: 'Bạn không có quyền thực hiện thao tác này',
    MODULE_DISABLED: 'HTX chưa bật module này',
    NOT_FOUND: 'Không tìm thấy dữ liệu',
    CONFLICT: 'Dữ liệu đã thay đổi, vui lòng tải lại',
    IDEMPOTENCY_KEY_REQUIRED: 'Thiếu mã chống gửi trùng (Idempotency-Key)',
    AREA_EXCEEDS_LAND: 'Diện tích vượt quá diện tích đất của hộ',
    INTERNAL_ERROR: 'Có lỗi xảy ra, vui lòng thử lại',
  } satisfies Record<ErrorCode, string>,
  trace: {
    title: 'Truy xuất nguồn gốc',
    lotCode: 'Mã lô',
    notFound: 'Không tìm thấy lô hàng với mã này',
  },
} as const;
