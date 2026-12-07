# HTX Platform

Nền tảng quản lý hợp tác xã nông nghiệp: app mobile cho nông hộ và cán bộ HTX, web Admin, trang truy xuất QR công khai.
Monorepo: backend Go, web/mobile TypeScript (pnpm + Turborepo). Backend đang chuyển từ NestJS sang Go theo docs/adr/0007-backend-go.md.

- apps/backend: backend Go (gin, pgx, golang-migrate), modular monolith; API theo apps/backend/api/openapi.yaml, worker đọc outbox trong Postgres
- apps/api, apps/worker: bản NestJS/BullMQ cũ, ĐÓNG BĂNG: chỉ sửa lỗi bảo mật hoặc lỗi chặn demo, không thêm tính năng; xóa khi bản Go đủ chức năng
- apps/web: Next.js (Admin tại /admin, trang QR công khai /t/[code])
- apps/mobile: React Native + Expo Router (offline-first, SQLite + outbox)
- packages/shared: chữ tiếng Việt (i18n), hàm format, enum/ma trận quyền/mã lỗi sinh từ tệp dữ liệu dùng chung với Go
- packages/db: Prisma của bản NestJS, ĐÓNG BĂNG (không thêm migration Prisma)
- packages/ui-tokens: màu, cỡ chữ, bo góc, khoảng cách
- packages/api-client: client TypeScript sinh bằng Orval (không sửa tay src/generated); hiện sinh từ OpenAPI của bản NestJS, chuyển sang apps/backend/api/openapi.yaml khi web/mobile trỏ vào API Go (bước 5 của ADR 0007)

Đọc thêm: docs/ARCHITECTURE.md, docs/conventions.md, docs/adr/, docs/glossary.md (từ điển tên nghiệp vụ Việt - Anh).
Mỗi app có CLAUDE.md riêng cho quy ước của app đó.

## Lệnh

Web, mobile, package TypeScript:

- Cài đặt: `pnpm install` · bật Postgres, Redis, MinIO, Mailpit: `pnpm infra:up` · chạy web, mobile: `pnpm dev`
- Trước khi commit: `pnpm lint && pnpm typecheck && pnpm test`
- Sinh lại packages/api-client: `pnpm api:gen`, rồi commit cả thư mục đó

Backend Go (chạy trong `apps/backend`, hướng dẫn chi tiết ở apps/backend/README.md). Lệnh cần biến môi trường từ `.env` ở gốc repo: `set -a; . ../../.env; set +a`.

- Trước khi commit: `gofmt -l .` (phải rỗng), `go vet ./...`, `golangci-lint run ./...`, `go test -race ./...`
- Test trên Postgres thật: `TEST_DATABASE_URL=postgresql://htx:htx@localhost:5432/htx_test go test -tags=integration ./...`. Thiếu biến thì test phải báo lỗi, không được SKIP âm thầm.
- Sinh code từ `api/openapi.yaml` và `packages/shared/data/shared.json`: `go generate ./...` (commit code sinh ra, gồm cả `packages/shared/src/generated`)
- Tạo migration: `migrate create -ext sql -dir migrations -tz UTC <ten_ngan>`; chỉ viết tệp `.up.sql` (forward-only), tệp `.down.sql` để trống
- Chạy migration rồi API: `go run ./cmd/migrate`, `go run ./cmd/api` (worker `go run ./cmd/worker` có từ bước 4)

Bản NestJS đóng băng (`apps/api`, `apps/worker`, `packages/db`) vẫn chạy bằng lệnh pnpm cũ cho tới khi bị xóa; không tạo migration Prisma mới.

## Luật bắt buộc

Backend (Go):

- Mỗi module trong `apps/backend/internal/modules/<module>`: handler (mỏng) → service (nghiệp vụ) → repository (SQL, tham số đầu sau `ctx` luôn là `htxID`). Kiểu repository không export; module khác chỉ gọi qua interface `Service` được export. Mẫu chuẩn: module households (bản Go).
- Mọi truy vấn dữ liệu nghiệp vụ lọc theo `htx_id`. SQL viết tay bằng pgx, luôn dùng tham số `$1`, không ghép chuỗi.
- Endpoint nghiệp vụ khai module và mức quyền (`view` | `edit`) khi đăng ký route; endpoint ghi dùng `edit`. Endpoint mới phải có test e2e "người của HTX khác không đọc/ghi được".
- Request/response chỉ khai báo trong `apps/backend/api/openapi.yaml`; code Go và client TS sinh từ đó. Đổi API là đổi tệp này trước.
- Lỗi nghiệp vụ trả bằng mã trong danh mục lỗi dùng chung (`{ code, message, details }`); không trả lỗi Go thô ra client. Lỗi luôn được xử lý hoặc bọc (`fmt.Errorf("...: %w", err)`), không bỏ qua.
- Thay đổi kho, tiền, trạng thái hợp đồng: chạy trong một transaction pgx và ghi audit_log. Không gọi mạng (SMS, HTTP, S3) bên trong transaction; việc gửi đi ghi vào outbox cùng transaction, worker gửi sau.
- Tiền là `int64` (đồng), truyền qua API dạng chuỗi số nguyên; diện tích, khối lượng là `decimal.Decimal`, truyền dạng chuỗi. Không dùng float cho số nghiệp vụ.
- ID mới do server tạo là UUIDv7 (`uuid.NewV7`); nhận UUID do mobile tạo.
- Endpoint nhận dữ liệu từ mobile bắt buộc header Idempotency-Key. Job worker chạy lại nhiều lần không gửi trùng.
- `context.Context` là tham số đầu của mọi hàm có I/O. Cấu hình đọc từ biến môi trường và kiểm lúc khởi động; thiếu thì dừng (fail-closed), không chạy với giá trị dev ở production.
- Log JSON bằng `log/slog`; không ghi SĐT, CCCD, mật khẩu, OTP, token.

Chung:

- Không sửa migration đã merge, không sửa process_version đã phát hành. Hủy phiếu kho bằng chứng từ đảo, không xóa.
- Enum, ma trận quyền, mã lỗi kèm câu tiếng Việt khai báo một lần trong `packages/shared/data/shared.json` và sinh code cho cả Go và TS; không viết tay ở hai nơi.
- Thời gian lưu UTC, hiển thị Asia/Ho_Chi_Minh, ngày dd/MM/yyyy, qua hàm trong packages/shared/src/format.ts.
- Chữ hiển thị đặt trong packages/shared/src/i18n/vi.ts; màu, cỡ chữ lấy từ @htx/ui-tokens (ESLint chặn hex và chữ tiếng Việt trong JSX).
- Mobile: mọi thao tác ghi đi qua outbox (apps/mobile/src/lib/outbox.ts) với UUID tạo trên máy và header Idempotency-Key.
- Không đọc, không commit .env; không đưa dữ liệu thật của nông hộ vào code, test, log.
- Thêm thư viện mới (Go hoặc npm) phải nêu lý do trong PR. Thư viện Go mặc định theo docs/adr/0007-backend-go.md.

## Cách làm việc

- Trước khi sửa: đọc code xung quanh và ADR liên quan; làm theo mẫu đã có (module households bản Go là mẫu chuẩn cho backend).
- Nhánh mới tạo từ `dev`, PR vào `dev`; chỉ `dev` (bản phát hành) và `hotfix/*` mới vào `main`. Xem CONTRIBUTING.md.
- PR nhỏ, một mục đích. Commit theo Conventional Commits, scope là tên module: `feat(kho): ...`.
- Viết test cùng lúc với code; sửa lỗi phải kèm test tái hiện lỗi.
- Không tắt luật ESLint hay golangci-lint, không dùng any, @ts-ignore hay `//nolint` để qua lỗi.
- Nghiệp vụ chưa rõ thì hỏi lại, không tự đoán. Quyết định kiến trúc mới thì ghi ADR trong docs/adr/.
