import type { ErrorCode } from '../errors.js';
import { ERROR_MESSAGES_VI } from '../generated/shared.js';
import type { ModuleKey, PermissionLevel, Position, Role } from '../modules.js';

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
    staff: 'Cán bộ HTX',
    inventory: 'Kho vật tư',
    service: 'Thuê, mua dịch vụ',
    sales: 'Kinh doanh',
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
  role: {
    manager: 'Quản lý HTX',
    staff: 'Cán bộ HTX',
  } satisfies Record<Role, string>,
  position: {
    accountant: 'Kế toán',
    storekeeper: 'Thủ kho',
    technician: 'Tổ kỹ thuật',
    machinery: 'Tổ máy',
    other: 'Khác',
  } satisfies Record<Position, string>,
  // Câu lỗi khai báo trong data/shared.json (dùng chung với backend Go).
  error: ERROR_MESSAGES_VI satisfies Record<ErrorCode, string>,
  trace: {
    title: 'Truy xuất nguồn gốc',
    lotCode: 'Mã lô',
    notFound: 'Không tìm thấy lô hàng với mã này',
  },
} as const;
