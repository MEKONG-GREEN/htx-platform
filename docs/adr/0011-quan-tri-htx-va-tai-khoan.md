# 0011. Admin quản lý HTX và tài khoản

- Trạng thái: Đề xuất
- Ngày: 08/12/2026
- Người quyết định: chờ chủ sản phẩm Mekong Green duyệt

## Bối cảnh

BRD v1.8 FN-06, FN-07, FN-08 cho Admin (nhân sự Mekong Green, web) tạo, sửa, ngừng HTX, bật/tắt module, thêm người
dùng cho HTX, cấp quyền module, khóa tài khoản, đặt lại mật khẩu và đổi công tắc "Gửi OTP và email kích hoạt".

Luật hiện có viết cho dữ liệu nghiệp vụ của một HTX: route đi qua guard 3 lớp với header `X-Htx-Id`, repository
nhận `htxID` ở đầu. Thao tác của Admin ở đây đi ngang mọi HTX (danh sách HTX, danh sách mọi tài khoản), có tài khoản
không thuộc HTX nào (Admin), và Admin chỉ được xem, không sửa dữ liệu nghiệp vụ của HTX (BRD VI.1).

## Quyết định

1. **Hai module mới**, chỉ cho Admin nền tảng, cùng guard `access.RequirePlatformAdmin` của [ADR 0010](0010-danh-muc-dung-chung.md) (đọc cờ Admin và trạng thái từ DB mỗi request):
   - `internal/modules/htx`: `/v1/admin/htx` (FN-06).
   - `internal/modules/account`: `/v1/admin/accounts` (FN-07, FN-08) và `/v1/admin/settings/otp/history`. Module này đọc HTX qua interface `htx.Service`.
2. **Repository được miễn luật `htxID` ở đầu**: HTX đang thao tác lấy từ path (`/v1/admin/htx/{id}`) hoặc từ membership của tài khoản; danh sách tài khoản lọc HTX bằng tham số tùy chọn `htxId`. Hai module này không đọc, không ghi bảng nghiệp vụ của HTX (kế hoạch, kho...).
3. **Một danh sách tài khoản cho cả FN-07 và FN-08.** Tab Người dùng của HTX là `/v1/admin/accounts?htxId=...`, nên tài khoản tạo ở màn nào cũng hiện ở màn kia (FN-08 AC-01). Vai trò trên API là `admin | manager | staff`; trong DB vẫn là `user.is_platform_admin` và `membership.role` theo [ADR 0008](0008-tai-khoan-vai-tro-theo-brd.md).
4. **Module lõi** (`coreModules` trong `packages/shared/data/shared.json`: plan, diary, inventory) luôn bật: service tự thêm khi lưu, DB có CHECK `htx_module_core_check` (FN-06 BR-06).
5. **Ít nhất một Quản lý HTX đang hoạt động** (FN-07 BR-01): khóa hoặc hạ vai trò Quản lý HTX cuối cùng trả `LAST_MANAGER`. Thao tác đổi người của một HTX khóa dòng `htx` (`FOR UPDATE`) để hai Admin không cùng lúc hạ hai Quản lý cuối.
6. **Mật khẩu**:
   - Công tắc OTP Bật: hệ thống sinh mật khẩu tạm, gửi email, `must_change_password = true`, `activation = email`.
   - Tắt: mật khẩu Admin nhập hoặc hệ thống sinh, trả một lần trong response, `activation = admin_set` (FN-08 BR-05, BR-06).
   - Khóa tài khoản và đặt lại mật khẩu thu hồi mọi refresh token. `audit_log` không bao giờ chứa mật khẩu hay hash.
7. **Email gửi đồng bộ sau commit**, chưa qua outbox vì worker chưa có ([ADR 0007](0007-backend-go.md) bước 4). Kết quả gửi lưu ở `user.activation_email_failed_at` để Admin gửi lại (FN-07 ngoại lệ). Khi có worker, chuyển sang job outbox.

## Hệ quả

- Được: màn Admin của FN-06..08 có API đủ; mọi thay đổi ghi `audit_log` kèm giá trị cũ và mới.
- Mất: hai module ngoại lệ luật `htxID`. Reviewer kiểm route có `RequirePlatformAdmin` và module không chạm bảng nghiệp vụ.
- Đặt lại mật khẩu 500 tài khoản khi công tắc Bật gửi 500 email trong một request; chấp nhận được tới khi có outbox.
- Chưa làm: tạo hàng loạt từ Excel (FN-08 B4, B5) cần thư viện đọc/ghi xlsx, làm ở PR riêng; "Được xem dữ liệu của HTX" (FN-07 B4) cần module Liên kết HTX (G7).
