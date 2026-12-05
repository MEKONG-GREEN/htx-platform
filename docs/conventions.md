# Coding rules và convention

Luật nào máy kiểm được thì đặt trong ESLint (`eslint.config.mjs`), commitlint và CI để PR vi phạm không merge được; phần còn lại reviewer kiểm theo danh sách này.
Tên trong code viết tiếng Anh theo [glossary.md](glossary.md); chữ hiển thị viết tiếng Việt.

## Quy ước đặt tên

| Đối tượng           | Quy ước                                                   | Ví dụ                                        |
| ------------------- | --------------------------------------------------------- | -------------------------------------------- |
| Thư mục, file       | kebab-case, hậu tố theo vai trò                           | `stock-doc.service.ts`, `stock-doc-form.tsx` |
| Component React     | PascalCase                                                | `StockDocForm`                               |
| Biến, hàm           | camelCase; hàm bắt đầu bằng động từ                       | `calcStockBalance()`, `isOverLand`           |
| Hằng số             | UPPER_SNAKE_CASE                                          | `MAX_FAILED_LOGINS`                          |
| Kiểu, schema        | PascalCase, không tiền tố `I`; schema Zod hậu tố `Schema` | `Household`, `CreateHouseholdSchema`         |
| Model Prisma → bảng | PascalCase, map sang snake_case                           | `model StockDoc` → `@@map("stock_doc")`      |
| Endpoint REST       | `/v1/` + danh từ số nhiều, kebab-case                     | `GET /v1/stock-docs?type=in`                 |
| Mã lỗi API          | UPPER_SNAKE_CASE, kèm message tiếng Việt                  | `AREA_EXCEEDS_LAND`                          |
| Biến môi trường     | UPPER_SNAKE_CASE, tiền tố theo app                        | `API_DATABASE_URL`, `EXPO_PUBLIC_API_URL`    |
| Nhánh git           | `<loại>/<mô-tả-ngắn>`                                     | `feat/kho-phieu-nhap`                        |
| Commit              | Conventional Commits, scope = tên module                  | `fix(auth): khóa tạm sau 5 lần sai`          |

## Chung

- TypeScript `strict`; cấm `any`, `@ts-ignore`. Dữ liệu từ ngoài vào dùng `unknown` rồi kiểm bằng Zod.
- Prettier lo định dạng; không bàn format trong review.
- Tiền là số nguyên đồng (`BigInt`); diện tích, khối lượng, số lượng dùng `Decimal`. Không dùng float cho số nghiệp vụ.
- Thời gian lưu UTC; hiển thị giờ `Asia/Ho_Chi_Minh`, ngày `dd/MM/yyyy`, số kiểu Việt Nam (86,5 ha · 12.400.000 đ) qua `packages/shared/src/format.ts`.
- Chữ hiển thị nằm trong `packages/shared/src/i18n/vi.ts`, không viết thẳng trong component.
- Schema, enum, ma trận quyền chỉ khai báo một lần trong `packages/shared`.
- Không commit `.env`, khóa, dữ liệu thật của nông hộ. Dữ liệu mẫu chỉ nằm trong `packages/db/prisma/seed.ts`.
- Thêm thư viện mới phải nêu lý do trong PR; team `leads` duyệt.

## Backend (API, worker)

- Mỗi module 3 lớp: controller (mỏng) → service (nghiệp vụ) → repository (truy cập DB, tham số đầu luôn là `htxId`). Mẫu: `apps/api/src/modules/households`.
- Module không import repository của module khác; gọi qua service được export.
- Endpoint nghiệp vụ gắn `@RequireModule(module, level)`; endpoint ghi dùng `'edit'`.
- Lỗi: ném `AppError('MA_LOI')`; filter chung trả `{ code, message, details }`.
- Đổi kho, tiền, trạng thái hợp đồng: transaction + `audit_log` kèm lý do.
- Endpoint nhận dữ liệu từ mobile gắn `@Idempotent()` (bắt buộc header `Idempotency-Key`).
- Không xóa cứng dữ liệu nghiệp vụ; hủy bằng trạng thái hoặc chứng từ đảo. Không sửa `process_version` đã phát hành.
- Không sửa migration đã merge. Đổi tên hoặc xóa cột làm 2 bước: thêm cột mới trước, xóa cột cũ ở bản phát hành sau.
- Job nền chạy lại nhiều lần không gây gửi trùng (SMS, push).
- Log JSON, không ghi SĐT, CCCD, mật khẩu, OTP, token.

## Mobile

- Màn hình chỉ hiển thị; logic trong hook. Thao tác ghi đi qua outbox, không gọi API ghi thẳng từ màn hình.
- Mỗi màn có đủ trạng thái: đang tải, trống, lỗi, chưa đồng bộ.
- Vùng chạm tối thiểu 44px, chữ tối thiểu 14px; màu, cỡ chữ, bo góc từ `@htx/ui-tokens`.
- Ảnh nén cạnh dài tối đa 1600px trước khi tải lên.
- Ẩn nút theo quyền để dễ dùng, nhưng không coi đó là kiểm tra quyền.

## Web

- Mặc định Server Components; chỉ `'use client'` khi cần tương tác.
- Gọi API từ phía server; token trong cookie httpOnly.
- Bảng Admin phân trang, lọc, sắp xếp phía server.
- Trang `/t/[code]` không dùng dữ liệu cần đăng nhập và có cache ngắn.

## Kiểm thử

- Service nghiệp vụ có unit test (`*.spec.ts` cạnh code). Endpoint có test e2e chạy trên Postgres thật (`apps/api/test`).
- Mỗi endpoint có test "người của HTX khác không đọc/ghi được".
- Sửa lỗi phải kèm test tái hiện lỗi.
- Mục tiêu độ phủ từ 70% cho `packages/shared` và các service; không ép cho code giao diện.

## Pull request và review

- Mỗi PR một mục đích, nên dưới khoảng 400 dòng thay đổi (không tính file sinh tự động).
- Điền checklist trong template PR.
- Reviewer kiểm 5 điểm: phân quyền, lọc `htx_id`, transaction, test, chữ tiếng Việt đúng chính tả.

## Luật máy ép

| Luật                                                           | Công cụ                                    |
| -------------------------------------------------------------- | ------------------------------------------ |
| Không `any`, không `@ts-ignore`                                | ESLint `no-explicit-any`, `ban-ts-comment` |
| Controller không import Prisma/repository                      | ESLint `no-restricted-imports`             |
| Module không import repository của module khác                 | ESLint `no-restricted-imports`             |
| Không mã màu hex, không chữ tiếng Việt trong JSX (web, mobile) | ESLint `no-restricted-syntax`              |
| Commit đúng Conventional Commits                               | commitlint + husky `commit-msg`            |
| Format                                                         | Prettier (lint-staged + CI)                |
| Lint, typecheck, test, build, test API trên Postgres           | GitHub Actions + branch protection         |
| `api-client` khớp API, schema Prisma có migration              | Bước kiểm tra trong CI                     |
| Không lọt secret                                               | gitleaks trong CI                          |
