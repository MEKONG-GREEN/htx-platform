# Backend Go

API (và sau này worker) của HTX Platform; backend của repo chỉ dùng Go ([ADR 0007](../../docs/adr/0007-backend-go.md)). Quy ước: [docs/conventions.md](../../docs/conventions.md#backend-go-api-worker).

Trạng thái: đã có cấu hình, log, kết nối DB, migration, `GET /health`, xử lý lỗi chung, CORS, đăng nhập (`/v1/auth/...`: đăng nhập, refresh, đăng xuất, đổi mật khẩu, quên mật khẩu bằng OTP email, công tắc OTP) và phân quyền 3 lớp (`internal/platform/access`), lệnh `seed` tạo admin đầu tiên và dữ liệu mẫu. Endpoint Cán bộ HTX đã khai trong `api/openapi.yaml` nhưng chưa cài (trả 404); team làm theo ticket.

Route nghiệp vụ đăng ký sau đăng nhập và guard phân quyền, ví dụ:

```go
v1 := router.Group("/v1", auth.RequireUser(tokens))
v1.GET("/staff", guard.Require(shared.ModuleStaff, shared.LevelView), h.list)
v1.POST("/staff", guard.Require(shared.ModuleStaff, shared.LevelEdit), h.create)
// handler: htxID, _ := access.HtxID(c), repository lọc theo htxID
```

## Cấu trúc

```text
api/openapi.yaml            hợp đồng API, nguồn sinh code Go và packages/api-client
cmd/api                     HTTP API (lệnh con `api healthcheck` cho Docker)
cmd/migrate                 áp migration rồi thoát
cmd/seed                    tạo admin đầu tiên, nạp ĐVHC 2025 và dữ liệu mẫu (dữ liệu giả) rồi thoát; chạy lại an toàn
cmd/import-adm              nạp hoặc cập nhật danh mục đơn vị hành chính (tỉnh, xã) rồi thoát
internal/admunit/           đọc và nạp danh mục ĐVHC; tệp gốc data/dvhc-2025.csv nhúng vào binary
internal/platform/          hạ tầng dùng chung: config, logging, db, httpserver, apperr, pgtest
internal/modules/<module>/  nghiệp vụ: handler → service → repository (mẫu: health)
internal/gen/               code sinh, không sửa tay
migrations/                 SQL forward-only, nhúng vào binary
tools/genshared             sinh enum/mã lỗi Go + TS từ packages/shared/data/shared.json
```

Thêm module: tạo `internal/modules/<module>`, gọi `Register(router)` của module trong `cmd/api/main.go` (như `health`), khai request/response trong `api/openapi.yaml` trước.

## Cần

- Go theo dòng `toolchain` trong `go.mod` (hiện 1.26.10). Có Go 1.21 trở lên thì `go` tự tải đúng bản.
- Postgres của `pnpm infra:up` (gốc repo) và `.env` ở gốc repo (`cp .env.example .env`). Lệnh Go tự đọc `.env` này; biến đã có trong shell, CI, container được ưu tiên.
- golangci-lint v2.14 trở lên, build bằng Go 1.26: `go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.14.0`.

## Chạy

Các lệnh chạy trong `apps/backend` (ở gốc repo: `pnpm backend:migrate`, `pnpm backend:seed`, `pnpm backend:dev`):

```bash
go run ./cmd/migrate
```

```bash
go run ./cmd/seed
```

```bash
go run ./cmd/api
```

`seed` đọc `BOOTSTRAP_ADMIN_PHONE`, `BOOTSTRAP_ADMIN_PASSWORD` (≥ 10 ký tự), `BOOTSTRAP_ADMIN_NAME`, `BOOTSTRAP_ADMIN_EMAIL` để tạo admin đầu tiên (không ghi đè tài khoản đã có), và `SEED_DEMO=true` để thêm dữ liệu mẫu với mật khẩu `SEED_PASSWORD` (máy dev mặc định `Htx@2026`, production bắt buộc đặt). Tài khoản mẫu: 0900000001 Admin, 0939117871 Quản lý HTX Tân Phú, 0907555123 Quản lý HTX Cây Trôm, 0916404515 Cán bộ HTX Cây Trôm (tổ kỹ thuật).

`seed` luôn nạp danh mục ĐVHC 2025 (34 tỉnh, 3.321 xã, hiệu lực 01/07/2025) từ `internal/admunit/data/dvhc-2025.csv`. Khi Nhà nước đổi ĐVHC, cập nhật bằng `go run ./cmd/import-adm -file <tệp.csv>`: tệp CSV UTF-8 (Excel: Lưu thành "CSV UTF-8") cùng cột với tệp gốc `Mã ĐVHC, Tên, Cấp (TINH/XA), Loại, Mã cấp trên, Ngày hiệu lực (dd/mm/yyyy), Hết hiệu lực, Mã mới`. Lệnh chỉ thêm hoặc sửa, không xóa; đơn vị bị gộp thì điền "Hết hiệu lực" và "Mã mới", tỉnh hết hiệu lực không còn chọn được ở bảng giá phụ phẩm. Lệnh kiểm cả tệp trước khi ghi, có dòng sai thì dừng và báo số dòng.

API nghe cổng `API_PORT` (mặc định 4000). Kiểm tra: `curl -s localhost:4000/health` trả `{"db":true,"status":"ok"}`.

## Biến môi trường

| Biến                             | Bắt buộc              | Ý nghĩa                                                                                     |
| -------------------------------- | --------------------- | ------------------------------------------------------------------------------------------- |
| `APP_ENV`                        | không (`development`) | `development` (log dạng chữ), `test`, `production` (log JSON, bắt buộc đủ biến)             |
| `API_DATABASE_URL`               | có                    | `postgresql://user:pass@host:port/db`                                                       |
| `API_PORT`                       | không (4000)          | Cổng HTTP                                                                                   |
| `API_CORS_ORIGINS`               | có khi production     | Origin được gọi API từ trình duyệt, cách nhau dấu phẩy; không nhận `*`                      |
| `API_LOG_LEVEL`                  | không (`info`)        | `trace`/`debug`, `info`, `warn`, `error`/`fatal`                                            |
| `API_TRUSTED_PROXIES`            | có khi production     | IP/CIDR reverse proxy được tin `X-Forwarded-For`, cách nhau dấu phẩy; trống là không tin ai |
| `API_JWT_SECRET`                 | có                    | Khóa ký access token (HS256), ít nhất 32 ký tự; cũng dùng để dẫn khóa băm OTP               |
| `API_ACCESS_TOKEN_TTL_SECONDS`   | không (900)           | Hạn access token, 60–3600 giây                                                              |
| `API_REFRESH_TOKEN_TTL_DAYS`     | không (30)            | Hạn refresh token, 1–365 ngày                                                               |
| `SMTP_HOST`                      | không                 | Máy chủ SMTP gửi OTP; trống thì tắt gửi email (quên mật khẩu trả `EMAIL_UNAVAILABLE`)       |
| `SMTP_PORT`                      | không (587)           | Cổng SMTP; dùng STARTTLS khi máy chủ hỗ trợ                                                 |
| `SMTP_FROM`                      | có khi có `SMTP_HOST` | Người gửi, ví dụ `App HTX <no-reply@ten-mien>`                                              |
| `SMTP_USERNAME`, `SMTP_PASSWORD` | không                 | Đăng nhập SMTP; phải có cả hai hoặc bỏ trống cả hai                                         |

Sai hoặc thiếu biến thì lệnh dừng ngay và in tên biến (không in giá trị). DB không kết nối được lúc khởi động thì `api` dừng.

## Giới hạn request

Chống dội request và dò mật khẩu (mỗi lần đăng nhập băm Argon2id ~19 MiB). Bộ đếm nằm trong bộ nhớ từng tiến trình
API (`internal/platform/ratelimit`); vượt giới hạn trả `429 RATE_LIMITED` kèm header `Retry-After` (giây).

| Endpoint                                               | Giới hạn              | Khóa                     | Hằng số                                      |
| ------------------------------------------------------ | --------------------- | ------------------------ | -------------------------------------------- |
| `POST /v1/auth/login`                                  | 20 lần/phút           | IP client                | `httpserver.LoginPerIPPerMinute`             |
| `POST /v1/auth/login`                                  | 5 lần/phút            | SĐT chuẩn hóa            | `auth.LoginPerAccountPerMinute`              |
| `POST /v1/auth/refresh`                                | 60 lần/phút           | IP client                | `httpserver.RefreshPerIPPerMinute`           |
| `POST /v1/auth/password/forgot`, `verify-otp`, `reset` | 10 lần/phút mỗi route | IP client                | `httpserver.PasswordPerIPPerMinute`          |
| `POST /v1/auth/password/forgot`                        | 3 lần/10 phút         | SĐT hoặc email chuẩn hóa | `auth.ForgotPasswordPerAccount`, `...Window` |
| `/v1/public/...` (truy xuất QR, link hợp đồng)         | 60 lần/phút           | IP client                | `httpserver.PublicPerIPPerMinute`            |

- IP client là `c.ClientIP()`: chỉ đọc `X-Forwarded-For` khi request đến từ proxy trong `API_TRUSTED_PROXIES`.
- Production: máy chủ web (Next.js) gọi API thay trình duyệt và chuyển IP người dùng qua `X-Forwarded-For`, nên
  `API_TRUSTED_PROXIES` phải có IP máy chủ web (và reverse proxy nếu có). Thiếu biến này khi `APP_ENV=production`
  thì `api` dừng lúc khởi động; nếu không, mọi người dùng chung một quota IP.
- Đăng nhập sai 5 lần thì khóa 15 phút; kiểm khóa, so mật khẩu và ghi lần sai chạy trong một transaction giữ khóa
  dòng user (`SELECT ... FOR UPDATE`), nên lần thử song song không vượt được 5 lần.
- Tối đa 8 lần băm mật khẩu chạy cùng lúc (`maxConcurrentHashes`); chờ quá 10 giây trả `RATE_LIMITED`.
- Test dựng router không truyền `RateLimits` và `auth.Deps.AccountRateLimit` thì không giới hạn; `cmd/api` bật cả hai.

## Kiểm tra trước khi commit

```bash
gofmt -l .
```

```bash
go vet -tags=integration ./...
```

```bash
golangci-lint run ./...
```

```bash
go test -race -tags=integration ./...
```

Test có tag `integration` đọc `TEST_DATABASE_URL` (có trong `.env.example`), tạo database riêng cho mỗi test (cần quyền `CREATE DATABASE`) rồi xóa. Thiếu biến thì test báo lỗi, không SKIP. CI chạy đúng các lệnh trên trong job `Backend Go`.

## Sinh code

```bash
go generate ./...
```

- `api/openapi.yaml` → `internal/gen/api` (oapi-codegen, hiện chỉ sinh kiểu).
- `../../packages/shared/data/shared.json` → `internal/gen/shared` và `packages/shared/src/generated/shared.ts` (mã lỗi, module, mức quyền, chức vụ, quyền mặc định).

Commit cả code sinh; CI chạy lại `go generate` và báo lỗi nếu khác. `api/contract_test.go` kiểm enum trong `openapi.yaml` khớp `shared.json`.

## Migration

- Tệp trong `migrations/`, nhúng vào binary; `cmd/migrate` áp các tệp chưa chạy (bảng sổ `schema_migrations`).
- Tạo mới: `pnpm backend:migration:new <ten_ngan>` ở gốc repo (chạy CLI golang-migrate qua `go run`, không cần cài), chỉ viết tệp `.up.sql`, để trống tệp `.down.sql`.
- Không sửa tệp đã merge (CI chặn). Đổi tên, xóa cột làm 2 bước qua 2 bản phát hành.
- `20261205045242_init` tạo schema đầu tiên: htx, htx_module, user, membership, user_permission, refresh_session, household, idempotency_record, audit_log. Thêm bảng, cột bằng migration mới.
- `20261207075106_account_roles_staff_brd` theo ADR 0008: `membership.role` (manager, staff), chức vụ mới, một tài khoản một HTX, `user.email`, `user.must_change_password`; bảng `household` đổi thành `staff_profile`.
