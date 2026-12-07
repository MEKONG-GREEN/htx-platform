# Coding rules và convention

Luật nào máy kiểm được thì đặt trong ESLint (`eslint.config.mjs`), golangci-lint, commitlint và CI để PR vi phạm không merge được; phần còn lại reviewer kiểm theo danh sách này.
Tên trong code viết tiếng Anh theo [glossary.md](glossary.md); chữ hiển thị viết tiếng Việt.

## Quy ước đặt tên

| Đối tượng          | Quy ước                                                   | Ví dụ                                        |
| ------------------ | --------------------------------------------------------- | -------------------------------------------- |
| Thư mục, file (TS) | kebab-case, hậu tố theo vai trò                           | `stock-doc.service.ts`, `stock-doc-form.tsx` |
| Package, file (Go) | package chữ thường một từ; file snake_case                | `package stockdoc`, `stock_doc_service.go`   |
| Định danh Go       | MixedCaps; export viết hoa; viết tắt giữ nguyên hoa       | `HouseholdService`, `htxID`, `parseURL`      |
| Component React    | PascalCase                                                | `StockDocForm`                               |
| Biến, hàm          | camelCase; hàm bắt đầu bằng động từ                       | `calcStockBalance()`, `isOverLand`           |
| Hằng số            | UPPER_SNAKE_CASE                                          | `MAX_FAILED_LOGINS`                          |
| Kiểu, schema       | PascalCase, không tiền tố `I`; schema Zod hậu tố `Schema` | `Household`, `CreateHouseholdSchema`         |
| Bảng, cột          | snake_case, bảng số ít                                    | `stock_doc`, `htx_id`                        |
| Migration          | mốc UTC + tên ngắn snake_case (golang-migrate)            | `20261207093000_add_stock_doc.up.sql`        |
| Endpoint REST      | `/v1/` + danh từ số nhiều, kebab-case                     | `GET /v1/stock-docs?type=in`                 |
| Mã lỗi API         | UPPER_SNAKE_CASE, kèm message tiếng Việt                  | `AREA_EXCEEDS_LAND`                          |
| Biến môi trường    | UPPER_SNAKE_CASE, tiền tố theo app                        | `API_DATABASE_URL`, `EXPO_PUBLIC_API_URL`    |
| Nhánh git          | `<loại>/<mô-tả-ngắn>`                                     | `feat/kho-phieu-nhap`                        |
| Commit             | Conventional Commits, scope = tên module                  | `fix(auth): khóa tạm sau 5 lần sai`          |

## Chung

- Backend viết bằng Go ([ADR 0007](adr/0007-backend-go.md)); web, mobile, package dùng TypeScript.
- TypeScript `strict`; cấm `any`, `@ts-ignore`. Dữ liệu từ ngoài vào dùng `unknown` rồi kiểm bằng Zod.
- Prettier (TS) và `gofmt` (Go) lo định dạng; không bàn format trong review.
- Tiền là số nguyên đồng (`int64` trong Go, truyền qua API dạng chuỗi); diện tích, khối lượng, số lượng dùng `decimal.Decimal` (Go) / chuỗi (API). Không dùng float cho số nghiệp vụ.
- Thời gian lưu UTC; hiển thị giờ `Asia/Ho_Chi_Minh`, ngày `dd/MM/yyyy`, số kiểu Việt Nam (86,5 ha · 12.400.000 đ) qua `packages/shared/src/format.ts`.
- Chữ hiển thị nằm trong `packages/shared/src/i18n/vi.ts`, không viết thẳng trong component.
- Request/response chỉ khai báo trong `apps/backend/api/openapi.yaml`. Enum, ma trận quyền, mã lỗi khai báo một lần trong `packages/shared/data/shared.json`, sinh code cho Go và TS bằng `go generate`.
- Không commit `.env`, khóa, dữ liệu thật của nông hộ. Dữ liệu mẫu chỉ nằm trong seed của backend (`apps/backend/cmd/seed`; bản cũ `packages/db/prisma/seed.ts`).
- Thêm thư viện mới phải nêu lý do trong PR; team `leads` duyệt.

## Backend (Go: API, worker)

Thư viện mặc định: gin, pgx v5, golang-migrate, shopspring/decimal, google/uuid, go-jose v4, golang.org/x/crypto/argon2, log/slog. Bản NestJS cũ (`apps/api`, `apps/worker`) đóng băng, không thêm tính năng.

Cấu trúc `apps/backend`:

```
api/openapi.yaml            hợp đồng API, nguồn duy nhất của request/response
cmd/api, cmd/worker         điểm chạy; cmd/migrate, cmd/seed, cmd/bootstrap-admin chạy một lần
internal/modules/<module>/  module.go (dựng module), handler.go → service.go → repository.go, cùng test
internal/platform/          config, logging, db, httpserver, apperr, pgtest; sau này auth, access (phân quyền 3 lớp), idempotency, audit, outbox
internal/gen/               code sinh (api: từ OpenAPI; shared: từ shared.json): không sửa tay
migrations/                 SQL golang-migrate, chỉ tiến, nhúng vào binary
tools/                      lệnh sinh code (genshared)
```

- Mỗi module 3 lớp: handler (mỏng: đọc request, gọi service, trả response) → service (nghiệp vụ) → repository (SQL, tham số sau `ctx` luôn là `htxID`). Mẫu nhỏ nhất: `internal/modules/health`; mẫu đầy đủ: module households bản Go.
- Handler báo lỗi bằng `_ = c.Error(err)` rồi `return`; middleware của `httpserver` viết `{ code, message, details }` và ghi log lỗi hệ thống.
- Kiểu repository không export; module khác gọi qua interface `Service` được export, không truy vấn bảng của module khác.
- Route nghiệp vụ đăng ký kèm module và mức quyền; route ghi dùng `edit`. Middleware phân quyền kiểm membership, module đã bật, quyền người dùng.
- Lỗi nghiệp vụ trả bằng `apperr` với mã trong danh mục chung; middleware chung trả `{ code, message, details }`. Không `panic` cho lỗi thường; không bỏ qua `err`.
- SQL viết tay bằng pgx, luôn dùng tham số; không ghép chuỗi SQL từ dữ liệu người dùng.
- Đổi kho, tiền, trạng thái hợp đồng: transaction + `audit_log` kèm lý do. Không gọi mạng trong transaction; việc gửi ra ngoài ghi vào outbox cùng transaction.
- Endpoint nhận dữ liệu từ mobile bắt buộc `Idempotency-Key`.
- `context.Context` là tham số đầu của hàm có I/O; truyền timeout từ request xuống DB.
- Không biến toàn cục có trạng thái; phụ thuộc truyền qua constructor (`NewService(repo, ...)`).
- Cấu hình đọc từ biến môi trường, kiểm lúc khởi động; thiếu thì dừng (fail-closed). Kênh ngoài (SMS, push) thiếu cấu hình thì tắt, không báo "đã gửi" giả.
- Mật khẩu Argon2id dạng chuỗi PHC (đọc được hash do bản NestJS tạo).
- Không xóa cứng dữ liệu nghiệp vụ; hủy bằng trạng thái hoặc chứng từ đảo. Không sửa `process_version` đã phát hành.
- Không sửa migration đã merge. Đổi tên hoặc xóa cột làm 2 bước: thêm cột mới trước, xóa cột cũ ở bản phát hành sau.
- Worker lấy việc từ outbox bằng `FOR UPDATE SKIP LOCKED`; job chạy lại nhiều lần không gửi trùng (SMS, push).
- Log JSON bằng `log/slog`, không ghi SĐT, CCCD, mật khẩu, OTP, token.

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

- Service nghiệp vụ có unit test (Go: `*_test.go` cạnh code, dạng bảng; TS: `*.spec.ts`). Endpoint có test e2e chạy trên Postgres thật (Go: build tag `integration`, biến `TEST_DATABASE_URL`; thiếu biến thì test báo lỗi, không SKIP âm thầm).
- Test Go chạy với `-race`.
- Mỗi endpoint có test "người của HTX khác không đọc/ghi được".
- Sửa lỗi phải kèm test tái hiện lỗi.
- Mục tiêu độ phủ từ 70% cho `packages/shared` và service backend; không ép cho code giao diện.

## Pull request và review

- Mỗi PR một mục đích, nên dưới khoảng 400 dòng thay đổi (không tính file sinh tự động).
- Điền checklist trong template PR.
- Reviewer kiểm 6 điểm: phân quyền, lọc `htx_id`, transaction (không gọi mạng bên trong), xử lý `err`, test, chữ tiếng Việt đúng chính tả.

## Luật máy ép

| Luật                                                                          | Công cụ                                                     |
| ----------------------------------------------------------------------------- | ----------------------------------------------------------- |
| Không `any`, không `@ts-ignore`                                               | ESLint `no-explicit-any`, `ban-ts-comment`                  |
| Controller không import Prisma/repository (bản NestJS cũ)                     | ESLint `no-restricted-imports`                              |
| Định dạng Go                                                                  | `gofmt -l` trong CI                                         |
| Lỗi Go thường gặp, bỏ qua `err`, SQL ghép chuỗi                               | `go vet`, golangci-lint (errcheck, gosec…)                  |
| Module Go không dùng repository của module khác                               | Kiểu repository không export (compiler)                     |
| Race condition                                                                | `go test -race` trong CI                                    |
| Không mã màu hex, không chữ tiếng Việt trong JSX (web, mobile)                | ESLint `no-restricted-syntax`                               |
| Commit đúng Conventional Commits                                              | commitlint + husky `commit-msg`                             |
| Format                                                                        | Prettier (lint-staged + CI)                                 |
| Lint, typecheck, test, build, test API trên Postgres                          | GitHub Actions + branch protection                          |
| Code sinh (Go, `api-client`) khớp `openapi.yaml`                              | Bước kiểm tra trong CI                                      |
| Code sinh từ `shared.json` khớp; enum trong `openapi.yaml` khớp `shared.json` | `go generate` + `git diff` trong CI; `api/contract_test.go` |
| Migration chỉ tiến: không sửa tệp đã merge, tệp down để trống                 | Bước CI so với nhánh đích; `migrations/migrations_test.go`  |
| Test Postgres không bị SKIP âm thầm                                           | `pgtest` báo lỗi khi thiếu `TEST_DATABASE_URL`              |
| Không lọt secret                                                              | gitleaks trong CI                                           |

Các dòng Go chạy trong job `Backend Go` của `.github/workflows/ci.yml`.
