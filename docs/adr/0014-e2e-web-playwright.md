# 0014. E2E trình duyệt cho web Admin bằng Playwright

- Trạng thái: Chấp nhận
- Ngày: 16/12/2026
- Người quyết định: Diệu (duyệt cài Playwright khi sửa lỗi đăng nhập bằng mật khẩu tạm)

## Bối cảnh

Web Admin chưa có test nào chạy trong trình duyệt. "Test e2e" trong docs/conventions.md là test Go chạy trên Postgres
thật (build tag `integration`), chỉ kiểm API. Lỗi đăng nhập bằng mật khẩu tạm (trang Admin báo "Không kết nối được máy
chủ") nằm ở luồng web: API đúng, nhưng web không chuyển sang bước đặt mật khẩu mới. Test API không bắt được loại lỗi này.

## Quyết định

- Dùng `@playwright/test` (devDependency của `apps/web`, ghim phiên bản), chỉ trình duyệt Chromium.
- Test đặt trong `apps/web/e2e/*.spec.ts`, cấu hình ở `apps/web/playwright.config.ts`. Chạy bằng
  `pnpm --filter @htx/web e2e`.
- Test chạy trên môi trường dev thật: web :3000 (Playwright tự bật nếu chưa chạy), API :4000, Postgres, Mailpit
  (`pnpm infra:up`, `pnpm backend:dev`, dữ liệu seed). Không giả lập API. Thiếu backend thì test báo lỗi, không bỏ qua.
- Dữ liệu thử do test tự tạo qua API bằng tài khoản Admin mẫu của seed: SĐT ngẫu nhiên, email đuôi `example.test`. Không
  dùng dữ liệu thật. Đổi địa chỉ, tài khoản bằng biến `E2E_BASE_URL`, `E2E_API_URL`, `E2E_MAILPIT_URL`,
  `E2E_ADMIN_PHONE`, `E2E_ADMIN_PASSWORD`.
- Chữ trên màn hình lấy từ `vi` của `@htx/shared`, không viết lại trong test.
- Chỉ viết E2E cho luồng quan trọng (đăng nhập, quyền, tiền, kho); logic thuần vẫn test đơn vị trong `packages/shared`.

## Hệ quả

- Bắt được lỗi ở chỗ nối web với API mà test đơn vị và test Go không thấy.
- Máy chạy test phải tải Chromium (khoảng 130 MB, `npx playwright install chromium`).
- Chưa chạy trong CI: CI cần dựng Postgres, Mailpit, backend và web. Việc này làm ở PR riêng.
- API giới hạn mỗi tài khoản 5 lần đăng nhập mỗi phút: một luồng dài dùng chung một trang, một phiên đăng nhập.
