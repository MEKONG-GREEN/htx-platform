# Backend Go

API (và sau này worker) của HTX Platform, viết lại từ bản NestJS theo [ADR 0007](../../docs/adr/0007-backend-go.md). Quy ước: [docs/conventions.md](../../docs/conventions.md#backend-go-api-worker).

Trạng thái: bước 1 (khung). Đã có cấu hình, log, kết nối DB, migration (bản chụp schema của bản NestJS), `GET /health`, xử lý lỗi chung, CORS. Web, mobile và máy demo vẫn dùng bản NestJS tới bước 5.

## Cần

- Go theo dòng `toolchain` trong `go.mod` (hiện 1.26.10). Có Go 1.21 trở lên thì `go` tự tải đúng bản.
- Postgres của `pnpm infra:up` (gốc repo) và `.env` ở gốc repo (`cp .env.example .env`).
- golangci-lint v2.14 trở lên, build bằng Go 1.26: `go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.14.0`.
- Tạo migration: CLI golang-migrate, `go install -tags postgres github.com/golang-migrate/migrate/v4/cmd/migrate@v4.20.1`.

## Chạy

Các lệnh chạy trong `apps/backend`, sau khi nạp biến môi trường:

```bash
set -a; . ../../.env; set +a
```

```bash
go run ./cmd/migrate
```

```bash
go run ./cmd/api
```

API nghe cổng `API_PORT` (mặc định 4000; đừng chạy cùng lúc với `apps/api`). Kiểm tra: `curl -s localhost:4000/health` trả `{"db":true,"status":"ok"}`.

## Biến môi trường

| Biến               | Bắt buộc              | Ý nghĩa                                                                         |
| ------------------ | --------------------- | ------------------------------------------------------------------------------- |
| `APP_ENV`          | không (`development`) | `development` (log dạng chữ), `test`, `production` (log JSON, bắt buộc đủ biến) |
| `API_DATABASE_URL` | có                    | `postgresql://user:pass@host:port/db`                                           |
| `API_PORT`         | không (4000)          | Cổng HTTP                                                                       |
| `API_CORS_ORIGINS` | có khi production     | Origin được gọi API từ trình duyệt, cách nhau dấu phẩy; không nhận `*`          |
| `API_LOG_LEVEL`    | không (`info`)        | `trace`/`debug`, `info`, `warn`, `error`/`fatal`                                |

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
TEST_DATABASE_URL=postgresql://htx:htx@localhost:5432/htx_test go test -race -tags=integration ./...
```

Test có tag `integration` tạo database riêng cho mỗi test (cần quyền `CREATE DATABASE`) rồi xóa. Thiếu `TEST_DATABASE_URL` thì test báo lỗi. CI chạy đúng các lệnh trên trong job `Backend Go`.

## Sinh code

```bash
go generate ./...
```

- `api/openapi.yaml` → `internal/gen/api` (oapi-codegen, hiện chỉ sinh kiểu).
- `../../packages/shared/data/shared.json` → `internal/gen/shared` và `packages/shared/src/generated/shared.ts` (mã lỗi, module, mức quyền, chức vụ, quyền mặc định).

Commit cả code sinh; CI chạy lại `go generate` và báo lỗi nếu khác. `api/contract_test.go` kiểm enum trong `openapi.yaml` khớp `shared.json`.

## Migration

- Tệp trong `migrations/`, nhúng vào binary; `cmd/migrate` áp các tệp chưa chạy (bảng sổ `schema_migrations`).
- Tạo mới: `migrate create -ext sql -dir migrations -tz UTC <ten_ngan>`, chỉ viết tệp `.up.sql`, để trống tệp `.down.sql`.
- Không sửa tệp đã merge (CI chặn). Đổi tên, xóa cột làm 2 bước qua 2 bản phát hành.
- `20261205045242_init` là bản chụp schema của bản NestJS (Prisma). Test `TestSnapshotMatchesPrismaSchema` so hai schema cho tới khi xóa `packages/db`.
- DB đã tạo bằng Prisma (máy demo) chưa có bảng `schema_migrations`: khi chuyển sang Go ở bước 5 phải đánh dấu đã áp bản chụp trước khi chạy `cmd/migrate`, không chạy lại `init`.
