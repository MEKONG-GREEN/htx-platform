# 0007. Backend viết bằng Go

- Trạng thái: Chấp nhận
- Ngày: 07/12/2026
- Người quyết định: chủ sản phẩm Mekong Green

## Bối cảnh

ADR 0001 chọn NestJS cho API và worker để cả repo dùng một ngôn ngữ. Khi backend mới có đăng nhập, nông hộ và một job SMS giả, ta cân nhắc lại:

- Repo hop-tac-xa của công ty, cùng nghiệp vụ HTX, đã viết backend bằng Go (gin, pgx, golang-migrate). Hai repo dùng chung một bộ kỹ năng thì người và code nghiệp vụ chuyển qua lại được.
- Máy demo/staging dùng chung với dự án khác. Image API NestJS khoảng 870 MB, mỗi tiến trình Node 100–200 MB RAM; một binary Go nhỏ hơn hàng chục lần.
- Báo cáo, đồng bộ outbox từ nhiều máy và truy vấn PostGIS cần xử lý song song và kiểm soát SQL, là chỗ Go và SQL thuần mạnh hơn Prisma.
- Tiền và số lượng: Go có `int64` và `shopspring/decimal`, trình biên dịch chặn trộn kiểu; JavaScript phải cẩn thận với `BigInt`.
- `node_modules` nhiều gói, nâng bản lớn thường xuyên (lỗi thiếu `ioredis` của worker là một ví dụ).

Code backend còn nhỏ nên đổi bây giờ rẻ nhất.

## Quyết định

1. **Backend (API, worker, migration, seed) viết bằng Go**, trong module Go `apps/backend`. Web, mobile và các package TypeScript giữ nguyên.
2. **Viết lại toàn bộ** `apps/api` và `apps/worker`. Từ ngày ADR này được chấp nhận, hai thư mục đó đóng băng: chỉ sửa lỗi bảo mật hoặc lỗi chặn demo, không thêm endpoint hay tính năng. Khi bản Go chạy đủ chức năng thì xóa chúng cùng Prisma.
3. **Bộ thư viện giống hop-tac-xa**: Go 1.26, gin, pgx v5 (SQL thuần, không ORM), golang-migrate, shopspring/decimal, google/uuid, go-jose v4 (JWT), golang.org/x/crypto/argon2, log/slog. Thêm thư viện khác phải nêu lý do trong PR.
4. **Hợp đồng API viết trước bằng OpenAPI** (`apps/backend/api/openapi.yaml`), là nguồn duy nhất của request/response. Sinh code Go bằng oapi-codegen và client TypeScript bằng Orval (`packages/api-client`). Đường dẫn `/v1/...` và định dạng lỗi `{ code, message, details }` giữ như bản NestJS để web, mobile không phải sửa.
5. **Dữ liệu dùng chung giữa Go và TypeScript** (enum, ma trận quyền, mã lỗi kèm câu tiếng Việt) khai báo một lần trong tệp dữ liệu và sinh code cho cả hai phía; không viết tay ở hai nơi.
6. **Migration bằng SQL thuần** trong `apps/backend/migrations` (golang-migrate), chỉ tiến (forward-only). Migration đầu tiên của Go là bản chụp schema hiện tại; thư mục migration Prisma đóng băng.
7. **Hàng đợi job**: bảng outbox trong PostgreSQL, ghi cùng transaction nghiệp vụ; worker Go lấy việc bằng `SELECT … FOR UPDATE SKIP LOCKED`. Bỏ Redis/BullMQ. Chỉ thêm broker (RabbitMQ như hop-tac-xa) khi tải đo được cần, kèm ADR mới.
8. **Mật khẩu**: Argon2id với chuỗi PHC (`$argon2id$v=19$m=…,t=…,p=…$salt$hash`) để hash do bản NestJS tạo vẫn đăng nhập được.

Các luật nghiệp vụ hiện có giữ nguyên: lọc theo `htx_id`, phân quyền 3 lớp, tiền là số nguyên đồng, không float, `Idempotency-Key`, `audit_log`, không xóa cứng, test e2e chống đọc/ghi chéo HTX.

## Hệ quả

- Được: image và RAM nhỏ, chạy song song tốt, kiểm soát SQL/PostGIS, ít phụ thuộc, dùng chung kỹ năng với hop-tac-xa.
- Mất: không còn chia sẻ Zod schema trực tiếp giữa API và client; bù bằng OpenAPI và sinh code hai phía. Repo có hai bộ công cụ (Go và pnpm), CI thêm job Go. Người làm web/mobile khó sửa backend hơn.
- Việc phải làm, mỗi bước một PR vào `dev`:
  1. Khung `apps/backend` (cấu hình, log, kết nối DB, `/health`, migration bản chụp schema), job CI Go, `openapi.yaml` lấy từ `packages/api-client/openapi.json` hiện tại.
  2. Đăng nhập (login, refresh, logout, memberships) và phân quyền 3 lớp; test e2e như bản NestJS.
  3. Module nông hộ (mẫu chuẩn cho module Go sau này) và idempotency.
  4. Worker với outbox, job SMS.
  5. Seed và tạo admin đầu tiên bằng Go; chuyển `infra/deploy` và `infra/deploy/demo` sang image Go; web, mobile trỏ vào API Go.
  6. Xóa `apps/api`, `apps/worker`, `packages/db` (Prisma) và phần Zod không còn dùng.
- Thay một phần [ADR 0001](0001-modular-monolith.md): vẫn là modular monolith, nhưng ngôn ngữ backend và hàng đợi theo ADR này.

## Cập nhật 07/12/2026: bỏ NestJS ngay

Chủ sản phẩm quyết định không giữ bản NestJS song song: xóa ngay `apps/api`, `apps/worker`, `packages/db` (Prisma), Redis/BullMQ và image `api`, `worker`, `tools`. Repo chỉ còn khung backend Go; các bước 2 đến 5 ở trên thành ticket cho team, làm trực tiếp trên bản Go:

- `packages/api-client` sinh từ `apps/backend/api/openapi.yaml`; endpoint đã khai trong hợp đồng nhưng chưa cài thì backend trả 404.
- `infra/deploy` và `infra/deploy/demo` dùng image `backend` (lệnh `api` và `migrate`). Chưa có seed và tạo admin đầu tiên cho tới khi làm ticket đó.
- Mục 8 vẫn dùng Argon2id dạng PHC, nhưng không cần đọc hash cũ: không chuyển dữ liệu từ DB của bản NestJS (chỉ có dữ liệu mẫu).
