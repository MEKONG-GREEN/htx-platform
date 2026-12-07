# HTX Platform

Nền tảng quản lý hợp tác xã nông nghiệp của Mekong Green: app mobile cho cán bộ HTX và nông hộ, web Admin, trang truy xuất nguồn gốc khi quét QR.

| Thư mục        | Nội dung                                                                                             | Chạy tại                                 |
| -------------- | ---------------------------------------------------------------------------------------------------- | ---------------------------------------- |
| `apps/backend` | Go: API (REST, OpenAPI) và worker; đang viết lại từ NestJS ([ADR 0007](docs/adr/0007-backend-go.md)) | http://localhost:4000                    |
| `apps/api`     | NestJS (đóng băng, sẽ xóa khi bản Go xong)                                                           | http://localhost:4000 (Swagger: `/docs`) |
| `apps/web`     | Next.js: Admin + trang QR `/t/[code]`                                                                | http://localhost:3000/admin              |
| `apps/mobile`  | Expo (React Native), offline-first                                                                   | Expo Go trên điện thoại                  |
| `apps/worker`  | BullMQ (đóng băng, thay bằng worker Go)                                                              | nền                                      |
| `packages/*`   | shared, db (Prisma), ui-tokens, api-client, config                                                   |                                          |

Kiến trúc và lý do chọn: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md). Quy ước code: [docs/conventions.md](docs/conventions.md).

## Cài đặt lần đầu (khoảng 10 phút)

Cần: Git, Node 22 (qua nvm hoặc fnm, xem `.nvmrc`), Go 1.26 (cho backend), Docker Desktop. Dev mobile thêm app Expo Go hoặc Android Studio.

```bash
git clone git@github.com:MEKONG-GREEN/htx-platform.git && cd htx-platform
corepack enable && pnpm install
cp .env.example .env
pnpm infra:up                     # Postgres+PostGIS, Redis, MinIO, Mailpit
pnpm db:migrate && pnpm db:seed   # tạo bảng và dữ liệu mẫu
pnpm dev                          # chạy api, web, worker, mobile
```

Tài khoản mẫu (mật khẩu `Htx@2026`, đổi bằng `SEED_PASSWORD`):

| Số điện thoại | Người dùng         | Vai trò                              |
| ------------- | ------------------ | ------------------------------------ |
| 0900000001    | Admin Mekong Green | Quản trị nền tảng                    |
| 0907555123    | Trần Thị Mai       | Giám đốc HTX Cây Trôm (đủ 10 module) |
| 0939117871    | Phan Văn Lộc       | Giám đốc HTX Tân Phú (5 module)      |
| 0916404515    | Ngô Văn Sang       | Tổ kỹ thuật ở cả 2 HTX               |

Mobile trên điện thoại thật: đặt `EXPO_PUBLIC_API_URL=http://<IP LAN của máy>:4000` trong `.env`, rồi quét mã QR mà `pnpm dev` in ra.

## Lệnh hay dùng

| Lệnh                                       | Việc                                                         |
| ------------------------------------------ | ------------------------------------------------------------ |
| `pnpm lint && pnpm typecheck && pnpm test` | Kiểm tra trước khi commit                                    |
| `pnpm test:integration`                    | Test API trên Postgres thật (DB `htx_test`)                  |
| `pnpm db:migrate --name <ten>`             | Tạo migration sau khi sửa `packages/db/prisma/schema.prisma` |
| `pnpm db:reset`                            | Xóa sạch DB local, chạy lại migration và seed                |
| `pnpm api:gen`                             | Sinh lại `packages/api-client` sau khi đổi API               |
| `pnpm format`                              | Định dạng code bằng Prettier                                 |

Pull về thấy lỗi sau khi người khác đổi DB hoặc thư viện: `pnpm install && pnpm db:migrate`.

## Đóng góp

Đọc [CONTRIBUTING.md](CONTRIBUTING.md). Dùng Claude Code thì Claude tự đọc [CLAUDE.md](CLAUDE.md).
