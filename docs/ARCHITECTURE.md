# Kiến trúc HTX Platform

Bản đầy đủ (sơ đồ, lộ trình, câu hỏi cần chốt) nằm trong tài liệu kiến trúc của dự án. File này tóm tắt phần dev cần nhớ khi làm việc trong repo.

## Tổng thể

```
App mobile (Expo) ─┐
Web Admin (Next.js) ┼─ HTTPS/REST ─► API (Go) ─► PostgreSQL + PostGIS
Trang QR /t/[code] ─┘                  │            │ bảng outbox
                                       │            └─► Worker (Go): email, push, báo cáo
                                       └─► S3/MinIO (ảnh, file; link ký sẵn)
```

- **Modular monolith** ([ADR 0001](adr/0001-modular-monolith.md)): một API, chia module theo nghiệp vụ (auth, staff, plan, diary, inventory…). Tách service khi có lý do đo được.
- **Backend Go** ([ADR 0007](adr/0007-backend-go.md)): backend chỉ dùng Go: API và worker trong `apps/backend` (gin, pgx, golang-migrate). Job nền đi qua bảng outbox trong Postgres, không dùng Redis hay hàng đợi riêng.
- **Offline-first trên mobile**: dữ liệu đọc cache trong SQLite; thao tác ghi xếp vào outbox, gửi lại khi có mạng với `Idempotency-Key` để không tạo trùng.
- **Một nguồn cho hợp đồng API**: `apps/backend/api/openapi.yaml`. Code Go sinh bằng oapi-codegen, client TypeScript cho web/mobile sinh bằng Orval (`packages/api-client`). Enum, ma trận quyền, mã lỗi khai báo một lần trong tệp dữ liệu dùng chung, sinh code cho cả hai phía.

## Phân quyền 3 lớp

Mỗi request nghiệp vụ gửi header `X-Htx-Id`. Middleware phân quyền kiểm:

1. Người dùng có membership đang hoạt động ở HTX đó.
2. HTX đã bật module của endpoint (`htx_module.enabled`). Tắt module thì mọi người dùng HTX mất quyền ngay.
3. Quyền của người dùng trên module đủ mức (`view` hoặc `edit`; `edit` bao gồm `view`). Quản lý HTX (`manager`) có `edit` mọi module đã bật; Cán bộ HTX theo `user_permission`; Admin nền tảng chỉ có `view` ở mọi HTX (ADR 0008).

Trạng thái tài khoản, HTX, module và quyền đọc từ DB ở mỗi request (không tin token), nên khóa tài khoản hay bỏ quyền có hiệu lực ngay.

Sau guard, repository lọc mọi truy vấn theo `htx_id`. Mỗi endpoint có test e2e thử đọc/ghi chéo HTX. Giai đoạn sau bật Row-Level Security của PostgreSQL làm lớp phòng thủ thứ hai.

## Đăng nhập

SĐT + mật khẩu (Argon2id, FN-09). Access token JWT 15 phút; refresh token ngẫu nhiên, DB chỉ lưu hash, xoay vòng theo máy. Gửi lại refresh token đã bị thay (quá 15 giây sau khi xoay) thì coi là lộ token, thu hồi mọi phiên của máy đó; token bị thu hồi vì đăng xuất, đổi mật khẩu chỉ bị từ chối. Sai mật khẩu 5 lần thì khóa 15 phút. Web giữ token trong cookie httpOnly và gọi API từ phía server Next.js.

- Mật khẩu tạm (`user.must_change_password`): access token mang cờ `pwc`, chỉ gọi được đổi mật khẩu và đăng xuất; endpoint khác trả `PASSWORD_CHANGE_REQUIRED`.
- Quên mật khẩu (FN-10): OTP 6 số gửi email, hiệu lực 5 phút, gửi lại sau 60 giây, tối đa 5 mã mỗi giờ, sai 5 lần thì mã hết dùng; DB chỉ lưu HMAC của OTP. OTP đúng đổi được mã đặt lại mật khẩu dùng một lần (10 phút). Không trả lời khác nhau theo việc tài khoản có tồn tại hay không.
- Đổi hoặc đặt lại mật khẩu thu hồi mọi refresh token của tài khoản (máy khác phải đăng nhập lại) và ghi `audit_log`.
- Công tắc "Gửi OTP và email kích hoạt" (`system_setting.otp_enabled`, FN-08) chỉ Admin đổi, ghi `audit_log` kèm lý do; Tắt thì quên mật khẩu trả `OTP_DISABLED`.
- Email gửi bằng SMTP sau khi transaction commit. Khi có worker outbox (ADR 0007 bước 4) thì chuyển sang job email.

## Dữ liệu

- Mọi bảng nghiệp vụ có `htx_id`. Ngoại lệ: danh mục dùng chung (mùa vụ, cây trồng, giống, vật tư, loại máy, phụ phẩm, quy trình) không thuộc HTX nào, chỉ Admin hệ thống sửa (ADR 0010). Số tổng (tồn kho, tiến độ, lãi lỗ) tính từ chứng từ gốc, không lưu tay.
- Tiền: số nguyên đồng (`int64`), truyền qua API dạng chuỗi. Diện tích, khối lượng: `decimal.Decimal`, truyền qua API dạng chuỗi.
- Không xóa cứng dữ liệu nghiệp vụ; chứng từ hủy bằng chứng từ đảo. `audit_log` ghi ai sửa gì, vì sao.
- Quyết định nghiệp vụ: [docs/adr](adr/).

## Môi trường

| Môi trường | Ở đâu                                           | Triển khai                                                                       |
| ---------- | ----------------------------------------------- | -------------------------------------------------------------------------------- |
| Local      | Docker Compose (`infra/compose`) + `pnpm dev`   | Dev tự chạy                                                                      |
| Staging    | Máy chủ cloud VN, Docker Compose sau nginx      | Bằng tay theo tag của `dev` (infra/deploy/demo), https://demo-htx.mekonggreen.vn |
| Production | Máy chủ cloud VN, Postgres có sao lưu hằng ngày | Merge `dev` vào `main`, tạo tag `v*`, duyệt tay                                  |

Image Docker: `infra/docker/*.Dockerfile`. Migration chạy trong bước deploy, trước khi bật image mới: image `backend` chứa cả `api` và `migrate`; dịch vụ `migrate` chạy xong thì `api` mới khởi động. Cách dựng máy demo: [infra/deploy/demo/README.md](../infra/deploy/demo/README.md); deploy tự động lên VPS riêng: [deploy-staging.md](deploy-staging.md).
