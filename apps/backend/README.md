# Backend Go

API (và sau này worker) của HTX Platform; backend của repo chỉ dùng Go ([ADR 0007](../../docs/adr/0007-backend-go.md)). Quy ước: [docs/conventions.md](../../docs/conventions.md#backend-go-api-worker).

Trạng thái: đã có cấu hình, log, kết nối DB, migration, `GET /health`, xử lý lỗi chung, CORS, đăng nhập (`/v1/auth/*`), phân quyền 3 lớp và lệnh `seed`. Endpoint Cán bộ HTX đã khai trong `api/openapi.yaml` nhưng chưa cài (trả 404); team làm theo ticket.

## Cấu trúc

```text
api/openapi.yaml            hợp đồng API, nguồn sinh code Go và packages/api-client
cmd/api                     HTTP API (lệnh con `api healthcheck` cho Docker)
cmd/migrate                 áp migration rồi thoát
cmd/seed                    tạo admin đầu tiên và dữ liệu mẫu rồi thoát (chạy lại an toàn)
internal/platform/          hạ tầng dùng chung: config, logging, db, httpserver, apperr, pgtest,
                            authn (mật khẩu Argon2id, JWT, RequireUser), access (phân quyền 3 lớp)
internal/modules/<module>/  nghiệp vụ: handler → service → repository (mẫu: health, auth)
internal/seed/              dữ liệu mẫu (dữ liệu giả) và admin đầu tiên
internal/gen/               code sinh, không sửa tay
migrations/                 SQL forward-only, nhúng vào binary
tools/genshared             sinh enum/mã lỗi Go + TS từ packages/shared/data/shared.json
```

Thêm module: tạo `internal/modules/<module>`, gọi `Register(router)` của module trong `cmd/api/main.go` (như `health`), khai request/response trong `api/openapi.yaml` trước. Route nghiệp vụ gắn `authn.RequireUser(tokens, nil)` rồi `guard.Require(shared.ModuleX, shared.LevelView|LevelEdit)`; handler lấy HTX đang làm việc bằng `access.HtxID(c)`. Ví dụ và test "người của HTX khác không đọc/ghi được": `internal/modules/auth/auth_integration_test.go` (`TestGuardThreeLayers`).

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

Tài khoản mẫu (`SEED_DEMO=true`, mật khẩu `SEED_PASSWORD`, máy dev mặc định `Htx@2026`): 0900000001 Admin, 0939117871 Quản lý HTX Tân Phú, 0907555123 Quản lý HTX Cây Trôm, 0916404515 Cán bộ HTX Cây Trôm (tổ kỹ thuật).

API nghe cổng `API_PORT` (mặc định 4000). Kiểm tra: `curl -s localhost:4000/health` trả `{"db":true,"status":"ok"}`.

## Biến môi trường

| Biến                                                                                                 | Bắt buộc              | Ý nghĩa                                                                             |
| ---------------------------------------------------------------------------------------------------- | --------------------- | ----------------------------------------------------------------------------------- |
| `APP_ENV`                                                                                            | không (`development`) | `development` (log dạng chữ), `test`, `production` (log JSON, bắt buộc đủ biến)     |
| `API_DATABASE_URL`                                                                                   | có                    | `postgresql://user:pass@host:port/db`                                               |
| `API_PORT`                                                                                           | không (4000)          | Cổng HTTP                                                                           |
| `API_CORS_ORIGINS`                                                                                   | có khi production     | Origin được gọi API từ trình duyệt, cách nhau dấu phẩy; không nhận `*`              |
| `API_LOG_LEVEL`                                                                                      | không (`info`)        | `trace`/`debug`, `info`, `warn`, `error`/`fatal`                                    |
| `API_JWT_SECRET`                                                                                     | có khi production     | Khóa ký access token (HS256), ít nhất 32 ký tự; máy dev có mặc định                 |
| `API_ACCESS_TOKEN_TTL_SECONDS`                                                                       | không (900)           | Thời hạn access token                                                               |
| `API_REFRESH_TOKEN_TTL_DAYS`                                                                         | không (30)            | Thời hạn refresh token                                                              |
| `BOOTSTRAP_ADMIN_PHONE`, `BOOTSTRAP_ADMIN_PASSWORD`, `BOOTSTRAP_ADMIN_NAME`, `BOOTSTRAP_ADMIN_EMAIL` | không                 | Lệnh `seed`: admin đầu tiên (mật khẩu ≥ 10 ký tự); không ghi đè tài khoản đã có     |
| `SEED_DEMO`, `SEED_PASSWORD`                                                                         | không                 | Lệnh `seed`: `SEED_DEMO=true` thêm dữ liệu mẫu; production bắt buộc `SEED_PASSWORD` |

Sai hoặc thiếu biến thì lệnh dừng ngay và in tên biến (không in giá trị). DB không kết nối được lúc khởi động thì `api` dừng.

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
