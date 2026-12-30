# Kế hoạch triển khai App HTX theo BRD v1.8 (G0)

Ngày lập: 07/12/2026. Trạng thái: bản nháp chờ duyệt, chưa có code tính năng.

Quy ước ghi nguồn:

- `FN-xx BR-yy`, `AC-yy`: quy tắc và tiêu chí trong BRD v1.8, mục V.
- `BRD IV.x`, `VI.x`, `VII`, `IX.x`, `PL-A` (Phụ lục A): các mục khác của BRD.
- Tên màn viết nguyên văn như artboard trong thiết kế (ví dụ `WebMuaVu`).
- Đường dẫn repo viết dạng `apps/backend/...`, đọc trên nhánh PR 15 (`claude/project-thread-5elx6f`).
- **Đề xuất**: ý kiến của người lập kế hoạch, chưa có trong BRD hay repo. Cần duyệt.

## 0. Đã đọc gì, chưa đọc gì

| Nguồn                                      | Tình trạng                                                    | Ghi chú                                                                                                                                                                                                                  |
| ------------------------------------------ | ------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| BRD_App_HTX_final.docx v1.8 (Google Drive) | Đã đọc hết phần chữ (1.118 dòng sau khi chuyển sang markdown) | Hình 1–4 (BPMN) là ảnh, **chưa đọc được**. Bản markdown lưu ngoài repo (repo public).                                                                                                                                    |
| canvas.json (artifact thiết kế)            | Đã đọc                                                        | 4 trang: dn, sx, kd, ad. Mọi board ghi READY FOR DEV 01/12/2026. Mobile 390×844, web 1440×900.                                                                                                                           |
| 159 tệp `*.dc.html`                        | Đã lướt toàn bộ ở mức chữ                                     | Màn web là khuôn dùng chung một đối tượng dữ liệu `D` và chế độ list/new/edit/err/done/view. Đã trích chữ và đối tượng `D` từ script. **Chưa xem ảnh chụp giao diện**, nên chưa so bố cục, khoảng cách hay màu từng màn. |
| `ds/mekonggreen/tokens.json`               | Đã đọc                                                        | Bảng màu trùng 100% với `packages/ui-tokens/design/mekonggreen.tokens.json`. Chỉ khác phần meta.                                                                                                                         |
| `admin.css`                                | Đã lướt                                                       | Không thấy biến màu hex riêng.                                                                                                                                                                                           |
| Repo trên nhánh PR 15                      | Đã khảo sát (mục 2)                                           | Chưa chạy build hay test ở G0.                                                                                                                                                                                           |

Tệp BRD và thiết kế **không có trong repo**. Chỉ đọc được qua connector (Drive, artifact). Nơi đặt vào repo đang chờ duyệt (OPEN_QUESTIONS Q-00).

## 1. Phạm vi và thứ tự giai đoạn

Thứ tự giai đoạn G1–G8 do chủ dự án đặt. Nhóm dữ liệu lấy theo BRD IV.2.

| Giai đoạn | FN                                                                              | Nền tảng                                  |
| --------- | ------------------------------------------------------------------------------- | ----------------------------------------- |
| G1        | FN-01..05 (danh mục dùng chung)                                                 | Web Admin + API                           |
| G2        | FN-06..08 (HTX, module, người dùng, tài khoản, OTP)                             | Web Admin + API                           |
| G3        | FN-09..12, 28, 29 (đăng nhập, chọn vai trò, khai báo HTX, trang chủ, thời tiết) | Mobile + API                              |
| G4        | FN-14..16 (kế hoạch, nhật ký, sản lượng)                                        | Mobile (offline FN-15, 16) + API          |
| G5        | FN-17..19, 13 (kho, hồ sơ cán bộ)                                               | Mobile + API                              |
| G6        | FN-20..24 (dịch vụ, hợp đồng và ký, QR, thu gom, bảng giá)                      | Mobile, link ký, trang QR công khai + API |
| G7        | FN-25..27 (giao việc, liên kết HTX)                                             | Mobile + Web + API                        |
| G8        | FN-30..32 (báo cáo, dữ liệu theo module, bảng điều khiển)                       | Mobile + Web + API                        |

Lưu ý thứ tự: FN-09/10 (đăng nhập, OTP) và lớp phân quyền đã có code trong PR 15 (mục 2). G3 chủ yếu nối mobile vào API đã có.

## 2. Hiện trạng repo (chỉ ghi điều đã thấy)

- Monorepo pnpm + Turborepo: `apps/backend` (Go), `apps/web` (Next.js), `apps/mobile` (Expo Router), `packages/{api-client,config,shared,ui-tokens}`. Nguồn: `CLAUDE.md`, `docs/adr/0007-backend-go.md`.
- Backend: gin + pgx + golang-migrate. Hiện có module `auth` và `health` (`apps/backend/internal/modules/`).
  - Hạ tầng: `platform/access` (guard 3 lớp), `platform/auth` (JWT, Argon2id), `apperr`, `config`, `db`, `httpserver`, `logging`, `mail` (SMTP), `pgtest`.
  - Lệnh `cmd/seed`.
- Migration (`apps/backend/migrations/`):
  - `init`: htx, htx_module, user, membership, user_permission, refresh_session, household, idempotency_record, audit_log.
  - `account_roles_staff_brd`: membership.role manager/staff, user.email, must_change_password, household → staff_profile.
  - `auth_password_reset`: password_reset, system_setting.
- Chênh lệch giữa schema và Phụ lục A:
  - Bảng `htx` có `address TEXT`, không có mã tỉnh, mã xã ĐVHC, ấp, ngày đồng ý điều khoản (PL-A, FN-06 BR-07, FN-12 BR-05).
  - Không bảng nào có `created_by` hay `updated_by`. PL-A yêu cầu trường hệ thống "người tạo, người sửa cuối".
- `api/openapi.yaml` (688 dòng):
  - Có các path `/v1/auth/*`, `/v1/admin/settings/otp`, `/v1/auth/memberships`, `/v1/staff`, `/v1/staff/{id}`.
  - **Chưa có module `staff` trong `internal/modules`**, nên `/v1/staff` mới khai báo, chưa cài.
  - Chưa có endpoint danh mục nào.
- Phân quyền: `internal/platform/access/policy.go`. Quyền = HTX đang hoạt động ∩ module bật ∩ quyền cấp. Manager có `edit`, Admin nền tảng có `view` mọi HTX. Khớp BRD VI.1.
  - Code chưa ép "3 module lõi luôn bật" (FN-06 BR-06): grep `core|lõi` không thấy.
- `packages/shared/data/shared.json`:
  - 10 module: plan, diary, staff, inventory, service, sales, qr, task, linking, report. Khớp 10 module BRD IV.3, trong đó `sales` = Kinh doanh.
  - roles manager/staff; positions accountant, storekeeper, technician, machinery, other; defaultPermissions theo chức vụ.
- Web: `apps/web/src/app/admin/{page.tsx, login/}`, `t/[code]/page.tsx`, `proxy.ts`, `lib/{api,session}.ts`. Chưa có màn danh mục.
- Mobile: `apps/mobile/src/app/{index,login,home,_layout}.tsx`.
- Test:
  - Backend: unit test và test tích hợp trên Postgres (`*_integration_test.go`), `api/contract_test.go`, `migrations_test.go`.
  - TS: `packages/shared/src/{modules,format}.test.ts`. Không thấy test web hay mobile.
- `packages/ui-tokens/src/index.ts`: màu lấy từ tokens Mekong Green. Primary = brand-deep `#178011`, brand `#22B81A`, secondary `#0B82AD`. Không trộn hai bộ: bộ của thiết kế và bộ của repo cùng một nguồn.
- `docs/ARCHITECTURE.md` ghi giới hạn OTP "tối đa 5 mã mỗi giờ, sai 5 lần thì mã hết dùng". BRD FN-10 không có giới hạn này (OPEN_QUESTIONS Q-15).
- Chưa kiểm tra: CI workflow, Dockerfile và compose, chạy `go test` hay `pnpm test` thực tế, Jira hay backlog.

## 3. Kiến trúc (dựa trên stack đã có)

```mermaid
flowchart LR
  M[Mobile Expo\nSQLite + outbox] -->|HTTPS, Idempotency-Key| API
  W[Web Next.js /admin] -->|server-side, cookie httpOnly| API
  Q[Trang QR công khai /t/code] --> API
  K[Link ký hợp đồng\nĐề xuất: /k/token trên web] --> API
  API[Go API gin\nmodular monolith] --> PG[(Postgres)]
  API --> S3[(MinIO/S3: ảnh, chữ ký, PDF)]
  WK[Worker outbox\nchưa có] --> PG
  WK --> MAIL[Email SMTP]
  WK --> WX[Dịch vụ thời tiết\nchưa chọn]
```

- **Mobile**: Expo Router, offline-first, SQLite + outbox (`CLAUDE.md`). Offline bắt buộc cho FN-15, FN-16, FN-23 kèm ảnh. Mã bản ghi sinh trên máy. Khi xung đột thì giữ bản server và báo người dùng (BRD VII).
- **Web Admin**: Next.js `/admin`, gọi API từ server, token nằm trong cookie httpOnly (`docs/ARCHITECTURE.md`). Rộng 1440 px (BRD VII).
- **API**: Go modular monolith. Mỗi module có handler → service → repository (`CLAUDE.md`). Hợp đồng API khai trong `api/openapi.yaml`, sinh code Go và client TS.
- **Trang QR công khai**: `apps/web/src/app/t/[code]`. Không lộ thông tin cá nhân, giá, công nợ (BRD VII, FN-22).
- **Link ký hợp đồng**: có thời hạn, chỉ dùng cho đúng hợp đồng, gửi bằng email, ký tay kèm OTP (BRD VII, v1.7, FN-21). **Đề xuất**: đặt trên web Next.js theo dạng token một lần, giống trang QR. Cần ADR (ADR 0006 đã có về chữ ký ngón tay, chưa đọc lại kỹ ở G0).
- **Worker outbox**: email (mật khẩu tạm, OTP, link ký, bản hợp đồng). Hiện email gửi SMTP sau commit, chưa qua outbox (`docs/ARCHITECTURE.md`).
- **Tích hợp chưa chọn nhà cung cấp**: email, thời tiết, nhận dạng giọng nói, bản đồ (BRD IX.1 mục 1). Không dùng SMS, không OCR (BRD VII).

### Hai loại endpoint

- **Endpoint dữ liệu HTX**: header `X-Htx-Id` → guard 3 lớp → repository lọc `htx_id` (`docs/ARCHITECTURE.md`, `CLAUDE.md`).
- **Endpoint danh mục dùng chung (G1) và quản trị nền tảng (G2)**: không thuộc HTX nào.
  - Luật hiện tại "tham số đầu của repository là `htxID`" và "mọi truy vấn lọc `htx_id`" không áp được cho bảng danh mục.
  - **Đề xuất**: thêm guard `RequirePlatformAdmin` cho mọi request ghi, và một khu `/v1/admin/catalog/*`. Mọi người dùng đã đăng nhập được đọc danh mục, chỉ đọc mục đang hiện (BRD VI.2: HTX "R (chọn khi nhập)").
  - Viết ADR 0010 "dữ liệu dùng chung không có htx_id" trước khi code G1 (OPEN_QUESTIONS Q-01).

## 4. Mô hình dữ liệu

### 4.1 Quy ước chung

- **Trường hệ thống** cho mọi đối tượng (PL-A): `id` (UUIDv7 do server tạo, hoặc UUID mobile gửi lên), `htx_id` (bỏ với danh mục dùng chung), `created_by`, `created_at`, `updated_by`, `updated_at`.
  - Hiện các bảng chưa có `created_by` hay `updated_by` → bổ sung bằng migration mới (forward-only, `CLAUDE.md`).
- **Không xóa cứng** dữ liệu đã phát sinh nghiệp vụ. Ẩn hoặc Ngừng thay cho xóa (BRD VII; FN-02 BR-01, FN-03 BR-01, FN-04 BR-02, FN-06 BR-04, FN-12 BR-04).
- **Truy vết**: `audit_log` ghi người, thời điểm, giá trị cũ và mới cho mọi thay đổi (BRD VII, VI.1). Bảng đã có (`init.up.sql`).
  - Thêm nhật ký truy cập khi Admin xem chi tiết hoặc xuất dữ liệu (BRD VII, NĐ 13/2023). **Đề xuất**: bảng `admin_access_log` riêng.
- **Phiên bản**:
  - Quy trình canh tác: bản N+1 (FN-05 BR-01).
  - Thông số phụ phẩm: có lịch sử (FN-04 BR-01).
  - Diện tích HTX theo loại: có ngày hiệu lực (FN-12 BR-03).
  - Kế hoạch lưu bản chụp diện tích và bản quy trình (FN-14 BR-04).
  - Giống: vụ đã chốt dùng thuộc tính tại thời điểm lập kế hoạch (FN-02 BR-04).
- **Chốt vụ**: kế hoạch có trạng thái Nháp → Đang thực hiện → Đã chốt.
  - Sau khi chốt, nhật ký, sản lượng, phiếu kho và phiếu dịch vụ của kế hoạch bị khóa (FN-14 BR-06, IV.4 4a).
  - Muốn sửa phải lập phiếu điều chỉnh có lý do, giá trị cũ và mới, kèm cờ "Đã điều chỉnh sau chốt" (FN-14 BR-06, AC-04).
- **Số**: tiền dùng `int64` đồng; diện tích và khối lượng dùng `decimal`. Không dùng float (`CLAUDE.md`).
- **Địa chỉ**: lưu mã ĐVHC 2025 (tỉnh, xã), ấp gõ thêm (FN-06 BR-07, BRD VII).

### 4.2 Danh mục dùng chung (G1, không có htx_id)

| Bảng (Đề xuất tên)        | Trường                                                                                                                                                                                                                      | Nguồn                                                             |
| ------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------- |
| `season`                  | năm, loại (Theo năm / Cả năm), tên mùa (Đông Xuân / Hè Thu / Thu Đông / Cả năm), từ ngày, đến ngày, trạng thái (Sắp tới / Đang chạy / Đã đóng)                                                                              | FN-01 mô tả, B1, BR-01, BR-03                                     |
| `crop_group` hoặc enum    | Lúa, Hoa màu, Cây ăn trái, Cây công nghiệp                                                                                                                                                                                  | FN-02 B1, FN-03 B3                                                |
| `crop`                    | tên cây, nhóm cây                                                                                                                                                                                                           | FN-02 B2 "chọn cây". Danh mục cây do ai tạo → Q-05                |
| `variety`                 | cây, tên giống, loại cây (ngắn ngày / lâu năm), sinh trưởng (ngày, cho phép khoảng: từ–đến), mùa vụ phù hợp (nhiều), đơn vị sản lượng, kiểu thu hoạch (một lần / nhiều đợt), hệ số rơm (tấn/ha, chỉ lúa), ẩn                | FN-02 B2, BR-02, BR-03. Duy nhất (cây, tên) theo AC-01            |
| `material`                | tên, nhóm (phân bón, thuốc, giống, nhiên liệu, vật tư thu gom), đơn vị tính, số kg mỗi đơn vị (để báo cáo đổi giống, phân ra kg; giữ lịch sử, đổi số không tính lại nhật ký đã ghi), giá tham khảo (đồng), mức nhắc tồn, ẩn | FN-03 mô tả, B2, BR-02                                            |
| `machine_type`            | tên, khâu canh tác (6 giá trị), nhóm cây áp dụng (nhiều, có "Mọi cây"), đơn vị đo công việc (ha, giờ máy, tấn), ẩn                                                                                                          | FN-03 B3, AC-02                                                   |
| `byproduct`               | loại phụ phẩm, nhóm, đơn vị thu gom, ẩn                                                                                                                                                                                     | FN-04 B1                                                          |
| `byproduct_param_version` | phụ phẩm, cuộn chuẩn nặng từ–đến (kg), quy đổi bình quân, ngưỡng tương đương, số cuộn kiểm mẫu ít nhất, áp dụng từ ngày lưu                                                                                                 | FN-04 B2, BR-01, AC-01                                            |
| `byproduct_price`         | phụ phẩm, tỉnh (mã ĐVHC), điểm giao (tại ruộng / điểm tập kết / kho HTX), giá, ngày áp dụng, giá thị trường tham khảo từ–đến                                                                                                | FN-04 luồng phụ, FN-24                                            |
| `process`                 | mã (ví dụ QT-LUA-OM18), cây, giống (không bắt buộc), trạng thái (Đang dùng / Nháp / Đã đóng)                                                                                                                                | FN-05 B1, B2                                                      |
| `process_version`         | quy trình, số bản, ngày phát hành, bất biến sau khi phát hành                                                                                                                                                               | FN-05 BR-01, `CLAUDE.md` "không sửa process_version đã phát hành" |
| `process_stage`           | bản, thứ tự, tên giai đoạn                                                                                                                                                                                                  | FN-05 B2                                                          |
| `process_step`            | bản, giai đoạn, thứ tự, tên bước, ngày thứ (số nguyên ≥ 0, tính từ ngày bắt đầu kế hoạch), loại máy gợi ý, bắt buộc ảnh, hướng dẫn (bắt buộc)                                                                               | FN-05 B3, BR-03, BR-04, ngoại lệ                                  |
| `process_step_material`   | bước, vật tư, định mức/ha                                                                                                                                                                                                   | FN-05 B3, BR-02                                                   |
| `process_feedback`        | góp ý của HTX gửi từ ChonQuyTrinh                                                                                                                                                                                           | FN-05 luồng phụ. Trường cụ thể chưa có → Q-06                     |
| `adm_unit`                | mã, tên, cấp (tỉnh / xã), mã cha. Dữ liệu ĐVHC 2025 do Mekong Green nạp                                                                                                                                                     | FN-06 BR-07. Nguồn dữ liệu → Q-04                                 |

### 4.3 Tổ chức HTX (G2, G3, G5)

| Bảng                                            | Trường                                                                                                                                  | Nguồn                                                             |
| ----------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------- |
| `htx` (đã có, cần bổ sung)                      | tên, số ĐKKD (duy nhất), mã tỉnh, mã xã, ấp, số nhà, người đại diện, SĐT đại diện (10 số), trạng thái, ngày và bản điều khoản đã đồng ý | PL-A, FN-06 B2, BR-01, BR-02, FN-12 BR-05                         |
| `htx_module` (đã có)                            | module, bật. 3 module lõi plan, diary, inventory luôn bật                                                                               | FN-06 BR-06                                                       |
| `htx_area_version`                              | loại đất, diện tích (ha), ngày hiệu lực                                                                                                 | PL-A, FN-12 BR-01, BR-03. Danh mục loại đất → Q-07                |
| `plot` (thửa)                                   | mã thửa, tên/số thửa, ấp, loại đất, diện tích, vĩ độ, kinh độ, cán bộ phụ trách, trạng thái (ngừng thay xóa)                            | PL-A, FN-12 BR-04                                                 |
| `staff_profile` (đã có)                         | họ tên, SĐT, email, CCCD, ấp, user_id (nếu có tài khoản), trạng thái                                                                    | PL-A, FN-13                                                       |
| `team` (tổ)                                     | tên tổ, thành viên                                                                                                                      | BRD IV.2, IX.2 mục 3 "thêm màn quản lý tổ". Trường chưa có → Q-08 |
| `partner` (danh bạ đối tác)                     | mã, loại (đơn vị mua / nhà cung cấp), tên, liên hệ                                                                                      | BRD IV.2, VII. Trường chi tiết chưa có → Q-09                     |
| `user`, `membership`, `user_permission` (đã có) | 1 user thuộc 1 HTX, role manager/staff, chức vụ gợi ý quyền                                                                             | ADR 0008, FN-07, FN-08 BR-01                                      |
| `htx_view_grant`                                | user được xem HTX đã liên kết (chỉ xem)                                                                                                 | FN-07 B4, BR-03                                                   |
| `system_setting` (đã có)                        | otp_enabled, lịch sử bật/tắt kèm lý do                                                                                                  | FN-08 BR-04                                                       |

### 4.4 Nghiệp vụ (G4–G7)

| Bảng                                                                 | Trường chính                                                                                                                                                                            | Nguồn                                        |
| -------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------- |
| `plan`                                                               | mùa vụ, cây, giống, diện tích, ngày bắt đầu/kết thúc, sản lượng dự kiến, đơn vị, quy trình + bản, xen canh, trạng thái (Nháp / Đang thực hiện / Đã chốt), ngày chốt, bản chụp diện tích | PL-A, FN-14 BR-01..07                        |
| `plan_plot`                                                          | kế hoạch, thửa                                                                                                                                                                          | FN-14 BR-01, BR-03                           |
| `plan_adjustment`                                                    | kế hoạch, đối tượng bị sửa, giá trị cũ/mới, lý do, người, thời điểm                                                                                                                     | FN-14 BR-06, BR-07                           |
| `diary_step`                                                         | kế hoạch, số bước, tên, ngày dự kiến, ngày làm, diện tích đã làm, đúng/khác quy trình, ghi chú, số ảnh, người xác nhận, cờ điều chỉnh sau chốt                                          | PL-A, FN-14 BR-05, FN-15                     |
| `diary_material`                                                     | bước nhật ký, vật tư, số lượng, đơn vị (chỉ ghi nhận)                                                                                                                                   | PL-A, FN-17 BR-04                            |
| `machine_usage`                                                      | bước nhật ký hoặc đợt thu, loại máy, khâu, số máy, nguồn máy (Của HTX / Thuê ngoài / Của cán bộ), khối lượng, đơn vị                                                                    | PL-A, FN-03 BR-03                            |
| `harvest_batch`                                                      | kế hoạch, ngày thu, diện tích, sản lượng, đơn vị, độ ẩm (chỉ lúa)                                                                                                                       | PL-A, FN-16                                  |
| `warehouse`                                                          | kho của HTX                                                                                                                                                                             | PL-A "kho". Một hay nhiều kho mỗi HTX → Q-10 |
| `stock_receipt` + dòng                                               | số phiếu, kho, ngày, nguồn (Mua / Mekong Green cấp / Hỗ trợ), đối tác; dòng: vật tư, số lượng, đơn giá, số lô, hạn dùng                                                                 | PL-A, FN-18                                  |
| `stock_issue` + dòng                                                 | số phiếu, kho, ngày, mục đích, kế hoạch + số bước hoặc cán bộ, người nhận; dòng: vật tư, số lượng, giá bán                                                                              | PL-A, FN-19                                  |
| `stocktake` + dòng                                                   | số phiếu, kho, ngày; dòng: tồn hệ thống, thực tế, lệch, lý do. Đã lưu thì không sửa                                                                                                     | PL-A, FN-17 BR-03, BR-06                     |
| `stock_min_override`                                                 | mức nhắc tồn riêng của HTX                                                                                                                                                              | FN-17 BR-02                                  |
| `service_ticket`                                                     | phiếu thuê/mua dịch vụ                                                                                                                                                                  | FN-20. Trường lấy từ FN-20 khi làm G6        |
| `sales_contract`, `contract_signature`, `sign_link`                  | hợp đồng, chữ ký, link có hạn + OTP                                                                                                                                                     | FN-21, BRD VII                               |
| `qr_code`                                                            | theo hợp đồng đã ký; tạo lại thì mã cũ hết hiệu lực                                                                                                                                     | FN-22, v1.7                                  |
| `collection_ticket`, `weigh_check`, `weigh_sample`, `collection_lot` | phiếu thu gom, phiếu cân, cuộn mẫu, lô duyệt                                                                                                                                            | FN-23, FN-04 BR-01                           |
| `task`                                                               | giao việc; người nhận chỉ là Cán bộ HTX hoặc tổ                                                                                                                                         | FN-25, IX.2 mục 10                           |
| `link_request`, `link_grant`                                         | liên kết dữ liệu HTX: HTX kia đồng ý → Admin duyệt; loại dữ liệu theo danh mục chung                                                                                                    | FN-26, FN-27, IX.2 mục 9                     |
| `notification`                                                       | thông báo trong app                                                                                                                                                                     | FN-28                                        |
| `outbox`                                                             | email chờ gửi                                                                                                                                                                           | `CLAUDE.md`                                  |

Trường của các bảng G4–G7 sẽ đối chiếu đủ với mục V từng FN khi lên kế hoạch giai đoạn đó. Ở G0 chỉ chốt khung.

### 4.5 ERD khung

```mermaid
erDiagram
  season ||--o{ plan : "mùa vụ"
  crop ||--o{ variety : ""
  variety ||--o{ plan : ""
  process ||--o{ process_version : "bản N+1"
  process_version ||--o{ process_step : ""
  process_step ||--o{ process_step_material : "định mức/ha"
  material ||--o{ process_step_material : ""
  machine_type ||--o{ machine_usage : ""
  byproduct ||--o{ byproduct_param_version : ""
  byproduct ||--o{ byproduct_price : "theo tỉnh"
  adm_unit ||--o{ htx : "tỉnh, xã"
  htx ||--o{ htx_module : ""
  htx ||--o{ htx_area_version : ""
  htx ||--o{ plot : ""
  htx ||--o{ membership : ""
  user ||--|| membership : "1 user 1 HTX"
  membership ||--o{ user_permission : ""
  htx ||--o{ staff_profile : ""
  htx ||--o{ plan : ""
  process_version ||--o{ plan : "gắn bản"
  plan ||--o{ plan_plot : ""
  plot ||--o{ plan_plot : ""
  plan ||--o{ diary_step : "N bước"
  diary_step ||--o{ diary_material : ""
  diary_step ||--o{ machine_usage : ""
  plan ||--o{ harvest_batch : ""
  plan ||--o{ plan_adjustment : "sau chốt"
  htx ||--o{ warehouse : ""
  warehouse ||--o{ stock_receipt : ""
  warehouse ||--o{ stock_issue : ""
  warehouse ||--o{ stocktake : ""
  plan ||--o{ stock_issue : "Dùng cho kế hoạch"
```

## 5. Phân quyền 3 lớp ở API và UI

Nguồn: BRD VI.1, VI.2, FN-06 BR-03, FN-07 BR-01..03, `internal/platform/access`.

- **API**: giữ guard hiện có. Bổ sung 4 điểm:
  1. **Module lõi**: chặn tắt plan, diary, inventory ở API và DB (FN-06 BR-06).
     - **Đề xuất**: CHECK trong service và test. Có thể thêm trigger.
  2. **Guard Admin nền tảng** cho endpoint danh mục và quản trị (G1, G2).
     - Admin có CRUD với danh mục, HTX và tài khoản (VI.2), nhưng chỉ `view` dữ liệu HTX.
  3. **Quyền "xem HTX đã liên kết"** (FN-07 BR-03, VI.1): lớp 1 mở rộng sang HTX đã liên kết, chỉ `view`, chỉ với loại dữ liệu được chia sẻ. Làm ở G7.
  4. **Quyền đặc biệt của Quản lý HTX**: ký hợp đồng, duyệt lô, chốt vụ, phiếu điều chỉnh, đồng ý liên kết (VI.2, FN-14 BR-07).
     - **Đề xuất**: kiểm vai trò `manager` trong service, không thêm mức quyền mới.
- **UI**:
  - Mobile chỉ hiện module có `view` hoặc `edit` (FN-07 AC-01). Quyền `view` ẩn nút Thêm/Sửa/Xóa (FN-07 AC-02).
  - Màn `KhongCoQuyen` và `TrangChuGioiHan` cho trường hợp thiếu quyền (FN-28).
  - **Đề xuất**: API trả bảng quyền hiệu lực trong `/v1/auth/memberships` (đã có path), UI đọc từ đó. Không tự tính ở client.
  - Web Admin: FN-31 không có nút Thêm/Sửa/Xóa (FN-31 AC-01).
- **Test** (mỗi endpoint nghiệp vụ, `CLAUDE.md`):
  - người HTX khác không đọc/ghi được;
  - module tắt → `MODULE_DISABLED`;
  - quyền `view` không ghi được;
  - Admin không ghi dữ liệu HTX.

## 6. Bảng FN → màn → API → test (32 FN)

Tên màn lấy từ BRD V và VIII. API và test đều là **Đề xuất**, sẽ khai trong `openapi.yaml` khi vào giai đoạn tương ứng. Cột "Quyền" lấy theo VI.2.

| FN    | Màn (artboard)                                                                                                                  | API (Đề xuất)                                                                                                                             | Quyền / module                              | Test chính (từ AC)                                                                                                                             |
| ----- | ------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------- |
| FN-01 | WebMuaVu, WebThemMuaVu, WebSuaMuaVu, WebMuaVuLoi, WebMuaVuXong                                                                  | `GET/POST /v1/admin/catalog/seasons`, `POST .../seasons/year`, `PATCH .../seasons/{id}`, `POST .../{id}/close`; `GET /v1/catalog/seasons` | Admin CRUD; HTX R                           | AC-01 chặn chồng ngày; AC-02 mùa đóng không hiện khi lập kế hoạch; AC-03 có "Cả năm"; năm đã đủ mùa → chặn                                     |
| FN-02 | WebGiong, WebThemGiong, WebSuaGiong, WebGiongLoi, WebGiongXong                                                                  | `.../crops`, `.../varieties` (CRUD, ẩn)                                                                                                   | Admin CRUD; HTX R                           | AC-01 trùng tên giống trong cùng cây; ẩn → không chọn mới được (BR-01)                                                                         |
| FN-03 | WebVatTu, WebThemVatTu, WebSuaVatTu, WebVatTuLoi, WebVatTuXong                                                                  | `.../materials`, `.../machine-types`                                                                                                      | Admin CRUD; HTX R                           | thiếu đơn vị → chặn; giá âm hoặc không phải số → chặn; AC-02 lọc loại máy theo nhóm cây                                                        |
| FN-04 | WebPhuPham, WebSuaPhuPham, WebPhuPhamLoi, WebPhuPhamXong (+ màn Thêm phụ phẩm, nhập bảng giá theo tỉnh: chưa có thiết kế)       | `.../byproducts`, `.../byproducts/{id}/params` (tạo bản mới), `.../byproduct-prices`                                                      | Admin CRUD; HTX R                           | từ > đến hoặc ≤ 0 → chặn; AC-01 thông số mới chỉ áp cho phiếu cân sau ngày lưu                                                                 |
| FN-05 | WebQuyTrinh, WebThemQuyTrinh, WebSuaQuyTrinh, WebQuyTrinhLoi, WebQuyTrinhXong                                                   | `.../processes`, `.../processes/{id}/versions`; `GET /v1/catalog/processes?status=active`                                                 | Admin CRUD; HTX R bản Đang dùng             | AC-01 sửa tạo bản mới, kế hoạch cũ không đổi; AC-02 HTX chỉ thấy Đang dùng; ngày thứ âm → "Ngày thứ phải từ 0 trở lên"; thiếu hướng dẫn → chặn |
| FN-06 | WebHTX, WebThemHTX, WebSuaHTX, WebHTXLoi, WebHTXXong, WebHTXTongQuan                                                            | `/v1/admin/htx` CRUD, `/v1/admin/htx/{id}/modules`                                                                                        | Admin CRUD                                  | AC-01 tắt module → mất quyền ngay; AC-02 trùng ĐKKD; không tắt được module lõi                                                                 |
| FN-07 | WebHTXChiTiet, WebThemNguoiDung, WebSuaNguoiDung, WebNguoiDungLoi, WebNguoiDungXong                                             | `/v1/admin/htx/{id}/users`, `.../permissions`, `.../view-grants`                                                                          | Admin CRUD                                  | AC-01, AC-02; không khóa được Quản lý HTX cuối cùng (BR-01)                                                                                    |
| FN-08 | WebTaiKhoan, WebThemTaiKhoan, WebSuaTaiKhoan, WebTaiKhoanLoi, WebTaiKhoanXong (+ Tạo hàng loạt, Cấu hình OTP: chưa có thiết kế) | `/v1/admin/accounts`, `.../bulk` (Excel ≤ 500 dòng), `.../reset-password`, `PUT /v1/admin/settings/otp` (đã có)                           | Admin CRUD                                  | AC-01..04; mật khẩu chỉ hiện một lần (BR-06)                                                                                                   |
| FN-09 | Main                                                                                                                            | `/v1/auth/login` (đã có)                                                                                                                  | mọi tài khoản                               | AC-01 ≤ 3 giây; AC-02 số lần thử còn lại; AC-03 mật khẩu tạm                                                                                   |
| FN-10 | QuenMatKhau, QuenMatKhauLoi, DoiMatKhau, DoiMatKhauLoi, DoiMatKhauXong                                                          | `/v1/auth/password/*` (đã có)                                                                                                             |                                             | AC-01 email ≤ 60 giây (đo trên staging); AC-02 đăng xuất máy khác                                                                              |
| FN-11 | ChonVaiTro                                                                                                                      | `/v1/auth/memberships` (đã có)                                                                                                            |                                             | hiển thị Quản lý HTX / Cán bộ HTX (IX.2 mục 1)                                                                                                 |
| FN-12 | KhaiBaoHTX, KhaiBaoHTXLoi, KhaiBaoHTXXong, HoSoHTX                                                                              | `/v1/htx/profile`, `/v1/htx/areas`, `/v1/plots`, `/v1/htx/terms`                                                                          | Quản lý CRU; Cán bộ R                       | BR-01 tổng diện tích; BR-04 thửa có kế hoạch không xóa; BR-05 lưu bản điều khoản                                                               |
| FN-13 | HoXaVienTrong, HoXaVien, ThemHo, SuaHo, ThemHoLoi, ThemHoXong, ChiTietHo (đổi nhãn)                                             | `/v1/staff` (đã khai báo), `/v1/teams`                                                                                                    | module staff                                | chéo HTX; Cán bộ Nhập không xóa (VI.2 CRU)                                                                                                     |
| FN-14 | KeHoachNam, KHBuoc1, KHBuoc2, KHBuoc2Loi, KHBuoc3, ChonQuyTrinh, KHBuoc3Loi, KHXong, TaoVuKeHoach, SuaVuKeHoach                 | `/v1/plans`, `/v1/plans/{id}/close`, `/v1/plans/{id}/adjustments`                                                                         | module plan; chốt vụ chỉ Quản lý            | AC-01..05                                                                                                                                      |
| FN-15 | NKNam, NKCay, NKVu, NKVuLoi, NhatKyXong, NKChiTiet, SuaNhatKy                                                                   | `/v1/diary/steps/{id}/confirm` (Idempotency-Key, ảnh)                                                                                     | module diary; offline                       | bước bắt buộc ảnh (FN-05 BR-03); khóa sau chốt; đồng bộ offline không trùng                                                                    |
| FN-16 | DSSanLuong, KhaiBaoSanLuong, SuaSanLuong, SanLuongLoi, SanLuongXong                                                             | `/v1/harvests`                                                                                                                            | module diary; offline                       | độ ẩm chỉ với lúa; đơn vị theo giống (FN-02 BR-02)                                                                                             |
| FN-17 | TonVatTu, KiemKe, KiemKeXong, BCTieuThu                                                                                         | `/v1/inventory/stock`, `/v1/inventory/stocktakes`, `/v1/inventory/consumption`                                                            | module inventory                            | BR-01 công thức tồn; BR-03 mỗi dòng lệch tạo một phiếu điều chỉnh; BR-04 ba số tách riêng                                                      |
| FN-18 | DSPhieuNhap, PhieuNhap, SuaPhieuNhap, PhieuNhapLoi, PhieuNhapXong                                                               | `/v1/inventory/receipts`                                                                                                                  | module inventory                            | hủy bằng chứng từ đảo (`CLAUDE.md`)                                                                                                            |
| FN-19 | DSPhieuXuat, PhieuXuat, PhieuXuatLoi, PhieuXuatXong                                                                             | `/v1/inventory/issues`                                                                                                                    | module inventory                            | không xuất quá tồn; định mức = lượng/ha × diện tích                                                                                            |
| FN-20 | DSDichVu, PhieuDichVu, SuaDichVu, DichVuLoi, DichVuXong, BaoCaoMay                                                              | `/v1/services`                                                                                                                            | module service                              | theo AC của FN-20 (đọc kỹ ở G6)                                                                                                                |
| FN-21 | DSSanPham, TaoDonBan, SuaDonBan, DonBanLoi, DonBanXong, KyHopDong, KyHopDongXong                                                | `/v1/contracts`, `/v1/contracts/{id}/sign`, công khai `/v1/sign/{token}`                                                                  | module sales; ký phía HTX chỉ Quản lý       | link hết hạn; OTP bên mua; chỉ đúng hợp đồng                                                                                                   |
| FN-22 | DSLoQR, LoQRLoi, LoQRXong, TemQR, TruyXuatCongKhai                                                                              | `/v1/qr`, công khai `/v1/public/qr/{code}`                                                                                                | module qr                                   | chỉ hợp đồng ký đủ; tạo lại → mã cũ hết hiệu lực; trang công khai không lộ dữ liệu cá nhân                                                     |
| FN-23 | DSThuGom, PhieuThuGom, ThuGomLoi, ThuGomXong, CanMau, DuyetLo                                                                   | `/v1/collections`, `/v1/weigh-checks`, `/v1/lots/{id}/approve`                                                                            | module sales; duyệt lô chỉ Quản lý; offline | thông số phụ phẩm theo ngày (FN-04 AC-01)                                                                                                      |
| FN-24 | BangGia                                                                                                                         | `GET /v1/byproduct-prices?province=`                                                                                                      | module sales, R                             | "Sắp áp dụng" với giá có ngày trong tương lai                                                                                                  |
| FN-25 | DSGiaoViec, GiaoViec, SuaGiaoViec, GiaoViecLoi, GiaoViecXong, ChiTietViec                                                       | `/v1/tasks`                                                                                                                               | module task                                 | người nhận chỉ là Cán bộ HTX hoặc tổ (IX.2 mục 10)                                                                                             |
| FN-26 | DSLienKet, TaoLienKet, DuyetLienKet, LienKetLoi, LienKetXong, XemLienKet                                                        | `/v1/links`                                                                                                                               | module linking; gửi, đồng ý chỉ Quản lý     | chỉ xem; thu hồi có hiệu lực ngay                                                                                                              |
| FN-27 | WebLienKet, WebTaoLienKet, WebDuyetLienKet, WebLienKetLoi, WebLienKetXong                                                       | `/v1/admin/links`                                                                                                                         | Admin                                       |                                                                                                                                                |
| FN-28 | TrangChuDaiDien, TrangChuGioiHan, KhongCoQuyen, ThongBao                                                                        | `/v1/home`, `/v1/notifications`                                                                                                           | Nền tảng                                    | lưới module theo quyền                                                                                                                         |
| FN-29 | LichThoiTiet, ChiTietNgay                                                                                                       | `/v1/weather` (nhà cung cấp chưa chọn)                                                                                                    | Nền tảng                                    |                                                                                                                                                |
| FN-30 | BaoCaoMenu, DDXuongGiong, DDNhatKy, DDNangSuat, DDThuGom, BCBanHang, SoSachVu, ThongKeVu                                        | `/v1/reports/*`                                                                                                                           | module report                               | số tính từ chứng từ gốc (IV.2)                                                                                                                 |
| FN-31 | WebDLKeHoach, WebDLNhatKy, WebDLNhatKyCT, WebDLNhatKyHTX, WebDLBanHang, WebDLKho, WebDLDichVu, WebDLCongViec, WebDLNongHo       | `/v1/admin/data/*`, `.../export.csv`                                                                                                      | Admin R + yêu cầu xem lại                   | AC-01..04; che SĐT, CCCD; ghi nhật ký truy cập                                                                                                 |
| FN-32 | WebTongQuan                                                                                                                     | `/v1/admin/dashboard`                                                                                                                     | Admin R                                     | % đầy đủ dữ liệu = số mục đạt / 7 (IV.5)                                                                                                       |

## 7. Kế hoạch G1 (FN-01..05) chi tiết

Điều kiện trước:

- PR 15 đã merge vào `dev`, hoặc G1 làm tiếp trên nhánh đó (Q-02).
- Chốt ADR 0010 về dữ liệu dùng chung (Q-01).
- Có câu trả lời cho Q-03..Q-06.

Đã chốt (07/12): **một PR cho cả G1**, dựng trên nhánh của PR 15 và vào `dev` sau PR 15.

| Bước | Nội dung                                                                                                                                              | Nguồn                                             |
| ---- | ----------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------- |
| G1.0 | ADR 0010 dữ liệu dùng chung; guard Admin nền tảng; migration thêm `created_by`/`updated_by`; enum nhóm cây, khâu canh tác, đơn vị trong `shared.json` | PL-A, VI.2, `CLAUDE.md` (enum khai một lần)       |
| G1.1 | FN-01 Mùa vụ: tạo theo năm (3 mùa + Cả năm), sửa ngày, đóng mùa; chặn chồng ngày                                                                      | FN-01                                             |
| G1.2 | FN-02 Cây, giống: 4 tab nhóm cây, loại cây, sinh trưởng dạng khoảng, đơn vị sản lượng, kiểu thu hoạch, hệ số rơm tấn/ha                               | FN-02                                             |
| G1.3 | FN-03 Vật tư, loại máy                                                                                                                                | FN-03                                             |
| G1.4 | FN-04 Phụ phẩm, thông số có phiên bản, bảng giá theo tỉnh. Cần màn Thêm phụ phẩm và màn bảng giá (chưa có thiết kế) và danh mục tỉnh ĐVHC             | FN-04, IX.2 mục 11                                |
| G1.5 | FN-05 Quy trình có phiên bản: giai đoạn, bước, định mức, loại máy gợi ý, xóa bước tự dời                                                              | FN-05                                             |
| G1.6 | Web Admin: 5 nhóm màn theo 5 trạng thái (danh sách, tạo, sửa, lỗi, xong). Chữ trong `packages/shared/src/i18n/vi.ts`, màu lấy từ `@htx/ui-tokens`     | BRD VII "Thiết kế", `CLAUDE.md`                   |
| G1.7 | Seed danh mục mẫu chỉ cho môi trường demo (dữ liệu mẫu của thiết kế chỉ dùng làm seed)                                                                | `CLAUDE.md` (không dùng dữ liệu thật), `cmd/seed` |

Test G1:

- Test tích hợp Postgres cho từng BR/AC ở bảng mục 6.
- Contract test openapi.
- Test "Cán bộ HTX hay Quản lý HTX không ghi được danh mục".
- Test "HTX không thấy mục đã ẩn hay đã đóng".

Ước lượng thời gian: chưa đưa ra, vì chưa chốt Q-01..Q-06.

Trạng thái (07/12): G1.0–G1.6 đã làm trong PR G1; G1.7 (seed danh mục mẫu) chưa làm, Admin tự nhập qua màn hình. Danh mục ĐVHC 2025 đã nạp (`cmd/import-adm`, `cmd/seed`; Q-04, Q-32). Các điểm đang theo đề xuất: OPEN_QUESTIONS mục E.

## 8. Thiết kế khác BRD (ngoài danh sách BRD IX.2)

BRD v1.8 được ưu tiên hơn thiết kế. Các điểm dưới đây **chưa có** trong IX.2. Đã chốt (07/12): màn hình làm theo artifact thiết kế. Điểm nào làm theo thiết kế sẽ sai quy tắc nghiệp vụ BRD (BR/AC) thì hỏi lại trước khi làm. Câu hỏi tương ứng nằm ở OPEN_QUESTIONS mục C.

| #   | Màn                    | Thiết kế ghi                                                                                                 | BRD ghi                                                                                               | Nguồn BRD                                                      |
| --- | ---------------------- | ------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------- | -------------------------------------------------------------- |
| D1  | WebMuaVu               | Không có mùa "Cả năm", không có tab Đã đóng                                                                  | 3 mùa + Cả năm; trạng thái Sắp tới / Đang chạy / Đã đóng                                              | FN-01 B1, BR-01                                                |
| D2  | WebGiong               | Hệ số rơm tính theo %                                                                                        | Hệ số rơm tấn/ha                                                                                      | FN-02 BR-03                                                    |
| D3  | WebGiong               | Thiếu loại cây ngắn ngày/lâu năm, đơn vị sản lượng, kiểu thu hoạch; không có tab Cây công nghiệp             | Có đủ các trường; 4 tab                                                                               | FN-02 B1, B2                                                   |
| D4  | WebVatTu               | Cảnh báo "Giá quá thấp, kiểm tra lại"                                                                        | Chỉ chặn giá âm hoặc không phải số; v1.4 bỏ các ngưỡng cảnh báo                                       | FN-03 ngoại lệ, lịch sử v1.4                                   |
| D5  | WebVatTu               | Nhóm vật tư thiếu "Vật tư thu gom"                                                                           | Có nhóm vật tư thu gom                                                                                | FN-03 mô tả                                                    |
| D6  | WebQuyTrinh            | "ngày thứ … sau sạ"                                                                                          | Tính từ ngày bắt đầu kế hoạch                                                                         | FN-05 B3, BR-04                                                |
| D7  | WebQuyTrinh            | Lỗi "Ngày phải từ 0 trở lên"; không có trường loại máy gợi ý                                                 | "Ngày thứ phải từ 0 trở lên"; có loại máy gợi ý                                                       | FN-05 ngoại lệ, B3                                             |
| D8  | ChonQuyTrinh           | Hiện "Trước 10/3/2 ngày" (bước trước ngày bắt đầu)                                                           | Ngày thứ không âm                                                                                     | FN-05 BR-04                                                    |
| D9  | WebThemHTX             | Địa chỉ gõ tự do; nhãn "Nông hộ", "Hợp đồng bán hàng"; mọi module bật/tắt được; lỗi "Bật ít nhất một module" | Địa chỉ ĐVHC; 3 module lõi luôn bật (IX.2 mục 8 chỉ nói đổi tên module và lõi)                        | FN-06 B2, BR-06, BR-07                                         |
| D10 | WebThemTaiKhoan        | Chỉ 2 vai trò (HTX, Admin hệ thống); không có cột cách kích hoạt; chữ "tin nhắn"                             | 3 vai trò; có cột cách kích hoạt; email                                                               | FN-08 B1, B2                                                   |
| D11 | WebHTXChiTiet          | Không có trường vai trò, email                                                                               | Có vai trò, email                                                                                     | FN-07 B1, B2                                                   |
| D12 | WebDLKeHoach           | Tab Đang làm / Mới bắt đầu / Chậm lịch                                                                       | Nháp / Đang thực hiện / Đã chốt                                                                       | FN-14 BR-06                                                    |
| D13 | WebDLNhatKy            | Không có tab hay cờ "Đã điều chỉnh sau chốt"                                                                 | Admin thấy cờ này                                                                                     | FN-14 BR-06                                                    |
| D14 | WebDLCongViec          | Tab "Xong"                                                                                                   | (không nêu tên tab)                                                                                   | chưa đủ căn cứ, chỉ ghi nhận                                   |
| D15 | WebDLNongHo            | SĐT hiện đầy đủ với Admin; nhãn "Nông hộ"                                                                    | Che SĐT, CCCD kể cả với Admin                                                                         | BRD VII, FN-31 AC-04                                           |
| D16 | Admin web              | Không có màn dữ liệu Thu gom, Hồ sơ HTX/thửa                                                                 | FN-31 liệt kê; VI.2 ghi FN-23 Admin "— (chưa có màn)"                                                 | FN-31, VI.2                                                    |
| D17 | Canvas Admin, BangGia  | Ghi chú "Bảng giá và địa chỉ: HTX tự nhập"; BangGia tiêu đề "HTX tự nhập"                                    | Admin nhập bảng giá theo tỉnh (v1.7); địa chỉ theo ĐVHC                                               | FN-04 luồng phụ, v1.7                                          |
| D18 | KhaiBaoHTX             | "Số nông hộ", địa chỉ tự do                                                                                  | Diện tích theo loại, ĐVHC (IX.2 mục 4 có địa chỉ, chưa nói "Số nông hộ")                              | FN-12                                                          |
| D19 | KHBuoc2                | Có vật nuôi (Bò lai Sind, chuồng trại)                                                                       | Kế hoạch chăn nuôi ngoài phạm vi. **Đổi 10/12** (Diệu, ADR 0013): làm vật nuôi đủ chuỗi theo thiết kế | BRD I "Ngoài phạm vi phiên bản này" (dòng chăn nuôi, thủy sản) |
| D20 | SanLuongLoi            | Ngưỡng "Quá lớn so với 12,5 ha (thường 75 – 90 tấn)"                                                         | v1.4 bỏ các ngưỡng cảnh báo                                                                           | lịch sử v1.4                                                   |
| D21 | QuenMatKhau            | "Còn 2 lần thử"; đếm ngược 45 giây                                                                           | Không giới hạn số lần nhập OTP; gửi lại sau 60 giây                                                   | FN-10 luồng phụ, ngoại lệ                                      |
| D22 | SuaHo                  | "Số ĐKKD hộ hoặc CCCD chủ hộ"                                                                                | Hồ sơ Cán bộ HTX có CCCD, không có ĐKKD hộ                                                            | PL-A, FN-13                                                    |
| D23 | TaoDonBan              | Bên mua "Gõ tự do, không cần có sẵn trong danh mục"                                                          | Đơn vị mua lưu vào danh bạ đối tác, chọn lại lần sau                                                  | BRD VII                                                        |
| D24 | ThuGomLoi, DSThuGom    | Lỗi "Vượt dự báo của thửa … Kiểm tra lại"                                                                    | Dự báo rơm chỉ để tham khảo; v1.4 bỏ ngưỡng                                                           | FN-02 BR-03, v1.4                                              |
| D25 | DSGiaoViec             | "Nông hộ nhận việc qua tin nhắn"                                                                             | Không dùng SMS; người nhận chỉ là Cán bộ HTX hoặc tổ                                                  | VII, IX.2 mục 10 (mục 10 có nêu sửa dữ liệu mẫu)               |
| D26 | PhieuDichVu, SuaDichVu | "Hộ nhận", "Cho hộ"                                                                                          | Đối tượng là Cán bộ HTX (đổi từ hộ xã viên)                                                           | FN-13, v1.x đổi tên                                            |
| D27 | Nhiều màn              | Có email cskh@mekonggreen.vn                                                                                 | Không nêu                                                                                             | chỉ ghi nhận                                                   |

Ghi chú: IX.2 mục 3a, 3b, 6, 7 đã xử lý "tin nhắn → email", "Chụp hóa đơn để tự điền", vật tư tự trừ kho, sản lượng theo đợt. Vì vậy các điểm đó không lặp lại trong bảng.

## 9. Rủi ro chính

1. **Dữ liệu dùng chung mâu thuẫn với luật `htx_id`** (`CLAUDE.md`). Cần ADR trước G1 (Q-01).
2. **Danh mục ĐVHC 2025** là đầu vào của FN-04 (bảng giá theo tỉnh) và FN-06. Nguồn dữ liệu và định dạng chưa có (Q-04).
3. **Thiết kế lệch BRD ở chính các màn G1** (D1–D8, D17). Màn làm theo thiết kế; chỗ đụng BR/AC (ví dụ D1 mùa Cả năm, D2 đơn vị hệ số rơm, D4 ngưỡng giá, D6/D8 ngày thứ) cần hỏi lại.
4. **Mâu thuẫn trong BRD** (OPEN_QUESTIONS mục B) ảnh hưởng G2–G6: tên đăng nhập, quyền Admin ở FN-23/24, menu Admin.
5. **Offline và đồng bộ** (FN-15, 16, 23, kèm ảnh): khối lượng lớn, dễ trễ. Cần chốt cách giải quyết xung đột và dung lượng ảnh.
6. **Nhà cung cấp chưa chọn** (email, thời tiết, giọng nói, bản đồ) và chỉ tiêu sẵn sàng, sao lưu (BRD IX.1). Ảnh hưởng G3, G5, G6.
7. **PR 15 chưa merge**: G1 dựng trên nhánh chưa duyệt dễ phải rebase.
8. **Repo public**: dữ liệu mẫu của thiết kế (tên người, SĐT, ĐKKD) chỉ dùng làm seed. Cần thay bằng tên giả rõ ràng trước khi commit (`CLAUDE.md`: không đưa dữ liệu thật vào code).
