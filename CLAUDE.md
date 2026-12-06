# HTX Platform

Nền tảng quản lý hợp tác xã nông nghiệp: app mobile cho nông hộ và cán bộ HTX, web Admin, trang truy xuất QR công khai.
Monorepo pnpm + Turborepo, TypeScript toàn bộ.

- apps/api: NestJS modular monolith, REST + OpenAPI (Swagger tại localhost:4000/docs)
- apps/worker: BullMQ jobs (SMS, push, báo cáo)
- apps/web: Next.js (Admin tại /admin, trang QR công khai /t/[code])
- apps/mobile: React Native + Expo Router (offline-first, SQLite + outbox)
- packages/shared: Zod schema, enum, ma trận quyền, chữ tiếng Việt (i18n), hàm format
- packages/db: Prisma schema, migration, seed
- packages/ui-tokens: màu, cỡ chữ, bo góc, khoảng cách
- packages/api-client: client sinh từ OpenAPI bằng Orval (không sửa tay src/generated)

Đọc thêm: docs/ARCHITECTURE.md, docs/conventions.md, docs/adr/, docs/glossary.md (từ điển tên nghiệp vụ Việt - Anh).
Mỗi app có CLAUDE.md riêng cho quy ước của app đó.

## Lệnh

- Cài đặt: `pnpm install`
- Bật Postgres, Redis, MinIO, Mailpit: `pnpm infra:up`
- Chạy tất cả app: `pnpm dev` · chỉ API: `pnpm --filter @htx/api dev`
- Trước khi commit: `pnpm lint && pnpm typecheck && pnpm test`
- Test API trên Postgres thật: `pnpm test:integration` (dùng DB htx_test)
- Tạo migration: `pnpm db:migrate --name <ten_ngan>` · dữ liệu mẫu: `pnpm db:seed` · làm lại DB local: `pnpm db:reset`
- Sau khi đổi API: `pnpm api:gen` để sinh lại packages/api-client, rồi commit cả thư mục đó

## Luật bắt buộc

- Mọi truy vấn dữ liệu nghiệp vụ đi qua repository và lọc theo `htx_id`. Controller không gọi Prisma (ESLint chặn).
- Endpoint nghiệp vụ gắn `@RequireModule(module, 'view' | 'edit')`; endpoint ghi dùng `'edit'`. Endpoint mới phải có test e2e "người của HTX khác không đọc/ghi được" (mẫu: apps/api/test/households.e2e-spec.ts).
- Ném `AppError('MA_LOI')`, không ném HttpException; mã lỗi và message nằm trong packages/shared.
- Schema và kiểu dữ liệu chỉ khai báo trong packages/shared; không khai báo lại ở app.
- Không sửa migration đã merge, không sửa process_version đã phát hành. Hủy phiếu kho bằng chứng từ đảo, không xóa.
- Thay đổi kho, tiền, trạng thái hợp đồng: chạy trong transaction và ghi audit_log.
- Tiền là BigInt (đồng); diện tích, khối lượng là Decimal (truyền qua API dạng chuỗi). Không dùng float.
- Thời gian lưu UTC, hiển thị Asia/Ho_Chi_Minh, ngày dd/MM/yyyy, qua hàm trong packages/shared/src/format.ts.
- Chữ hiển thị đặt trong packages/shared/src/i18n/vi.ts; màu, cỡ chữ lấy từ @htx/ui-tokens (ESLint chặn hex và chữ tiếng Việt trong JSX).
- Mobile: mọi thao tác ghi đi qua outbox (apps/mobile/src/lib/outbox.ts) với UUID tạo trên máy và header Idempotency-Key.
- Không đọc, không commit .env; không đưa dữ liệu thật của nông hộ vào code, test, log.
- Thêm thư viện mới phải nêu lý do trong PR.

## Cách làm việc

- Trước khi sửa: đọc code xung quanh và ADR liên quan; làm theo mẫu đã có (module households là mẫu chuẩn cho API).
- Nhánh mới tạo từ `dev`, PR vào `dev`; chỉ `dev` (bản phát hành) và `hotfix/*` mới vào `main`. Xem CONTRIBUTING.md.
- PR nhỏ, một mục đích. Commit theo Conventional Commits, scope là tên module: `feat(kho): ...`.
- Viết test cùng lúc với code; sửa lỗi phải kèm test tái hiện lỗi.
- Không tắt luật ESLint, không dùng any hay @ts-ignore để qua lỗi.
- Nghiệp vụ chưa rõ thì hỏi lại, không tự đoán. Quyết định kiến trúc mới thì ghi ADR trong docs/adr/.
