# HTX Platform

Nền tảng quản lý hợp tác xã nông nghiệp của Mekong Green: app mobile cho cán bộ HTX và nông hộ, web Admin, trang truy xuất nguồn gốc khi quét QR.

| Thư mục        | Nội dung                                                                               | Chạy tại                    |
| -------------- | -------------------------------------------------------------------------------------- | --------------------------- |
| `apps/backend` | Backend Go: API REST theo `api/openapi.yaml` ([ADR 0007](docs/adr/0007-backend-go.md)) | http://localhost:4000       |
| `apps/web`     | Next.js: Admin + trang QR `/t/[code]`                                                  | http://localhost:3000/admin |
| `apps/mobile`  | Expo (React Native), offline-first ([build, phát hành](docs/mobile-build.md))          | Expo Go hoặc dev build      |
| `packages/*`   | shared, ui-tokens, api-client (sinh từ OpenAPI), config                                |                             |

Kiến trúc và lý do chọn: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md). Quy ước code: [docs/conventions.md](docs/conventions.md).

## Trạng thái

Repo đang ở mức **khung**: build, lint, test chạy được; nghiệp vụ do team triển khai theo ticket.

- Backend Go có: cấu hình fail-closed, log JSON, kết nối Postgres, migration (schema đầu tiên: HTX, module bật/tắt, người dùng, thành viên, quyền, phiên đăng nhập, nông hộ, idempotency, audit log), xử lý lỗi chung `{code,message,details}`, CORS, `GET /health`.
- Hợp đồng `api/openapi.yaml` đã khai báo các endpoint đăng nhập và nông hộ để web, mobile sinh client; **backend chưa cài các endpoint này** (gọi vào trả 404).
- Việc còn lại (ticket): đăng nhập + JWT, phân quyền 3 lớp, module nông hộ, Idempotency-Key, worker đọc outbox, trang tài liệu API.

## Cài đặt lần đầu (khoảng 10 phút)

Cần: Git, Node 22 (qua nvm hoặc fnm, xem `.nvmrc`), Go 1.21 trở lên (tự tải đúng bản theo dòng `toolchain` trong `apps/backend/go.mod`), Docker Desktop. Dev mobile thêm app Expo Go hoặc Android Studio.

```bash
git clone git@github.com:MEKONG-GREEN/htx-platform.git && cd htx-platform
corepack enable && pnpm install
cp .env.example .env
pnpm infra:up           # Postgres+PostGIS, MinIO, Mailpit
pnpm backend:migrate    # tạo bảng
pnpm backend:seed       # dữ liệu mẫu, đăng nhập 0907555123 / Htx@2026
pnpm backend:dev        # API Go, cổng 4000 (để chạy ở một terminal)
pnpm dev                # web, mobile (terminal khác)
```

Kiểm tra API: `curl -s localhost:4000/health` trả `{"db":true,"status":"ok"}`.

Backend Go tự đọc `.env` ở gốc repo (biến đã có trong shell được ưu tiên). Mobile trên điện thoại thật: đặt `EXPO_PUBLIC_API_URL=http://<IP LAN của máy>:4000` trong `.env`, rồi quét mã QR mà `pnpm dev` in ra. Expo Go không có nhận dạng giọng nói; muốn thử chức năng này thì dùng dev build, xem [docs/mobile-build.md](docs/mobile-build.md).

## Lệnh hay dùng

| Lệnh                                       | Việc                                                             |
| ------------------------------------------ | ---------------------------------------------------------------- |
| `pnpm lint && pnpm typecheck && pnpm test` | Kiểm tra TS trước khi commit                                     |
| `pnpm backend:test`                        | Test unit backend Go                                             |
| `pnpm backend:test:db`                     | Test backend Go cả phần chạy trên Postgres (DB `htx_test`)       |
| `pnpm backend:migration:new <ten_ngan>`    | Tạo cặp tệp migration trong `apps/backend/migrations`            |
| `pnpm backend:migrate`                     | Áp migration chưa chạy                                           |
| `pnpm backend:seed`                        | Tạo admin đầu tiên, dữ liệu mẫu (chạy lại an toàn)               |
| `pnpm backend:generate`                    | Sinh code Go (và TS dùng chung) từ `openapi.yaml`, `shared.json` |
| `pnpm api:gen`                             | Sinh lại `packages/api-client` sau khi đổi `openapi.yaml`        |
| `pnpm format`                              | Định dạng code bằng Prettier                                     |

Lệnh Go chi tiết (lint, test, sinh code): [apps/backend/README.md](apps/backend/README.md).

Pull về thấy lỗi sau khi người khác đổi DB hoặc thư viện: `pnpm install && pnpm backend:migrate`.

## Đóng góp

Đọc [CONTRIBUTING.md](CONTRIBUTING.md). Dùng Claude Code thì Claude tự đọc [CLAUDE.md](CLAUDE.md).
