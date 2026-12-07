# 0008. Tài khoản, vai trò và module Cán bộ HTX theo BRD v1.8

- Trạng thái: Chấp nhận
- Ngày: 07/12/2026
- Người quyết định: chủ sản phẩm Mekong Green

## Bối cảnh

Schema đầu tiên (chụp từ bản NestJS) và dữ liệu dùng chung được làm trước khi có BRD. BRD v1.8 (07/12/2026) lệch với repo ở 4 điểm về tài khoản và người của HTX:

| Điểm              | Repo trước ADR này                                                                                                                   | BRD v1.8                                                                                                                                                                                                       |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| HTX của tài khoản | `membership` cho một user thuộc nhiều HTX; app có bước chọn HTX                                                                      | Tài khoản Quản lý HTX, Cán bộ HTX thuộc đúng một HTX; xem HTX khác qua liên kết, chỉ xem (FN-08 BR-01, FN-07 BR-03)                                                                                            |
| Vai trò           | 5 chức vụ `director`, `technician`, `accountant`, `storekeeper`, `member` quyết định quyền mặc định; Admin là cờ `is_platform_admin` | 3 vai trò: Admin (web), Quản lý HTX (Giám đốc, mobile), Cán bộ HTX (mobile). Quản lý HTX tự có quyền Nhập mọi module đã bật. Chức vụ của Cán bộ HTX chỉ để gợi ý quyền mặc định (Mục III, FN-07, FN-11)        |
| Kênh xác thực     | Định làm job SMS; bảng `user` không có email                                                                                         | Bỏ SMS. Mật khẩu tạm, OTP 6 số (5 phút, gửi lại sau 60 giây), link ký và bản hợp đồng gửi qua email; tài khoản có trường email; Admin có công tắc "Gửi OTP và email kích hoạt" (FN-08, FN-10)                  |
| Người của HTX     | Module `household` (nông hộ: mã hộ, chủ hộ, diện tích đất)                                                                           | Module Cán bộ HTX (FN-13): hồ sơ CB-xxxx, họ tên, SĐT, CCCD, ấp, thửa và diện tích phụ trách, ngày vào HTX, tổ, công nợ; hồ sơ khác tài khoản đăng nhập. Module "Hợp đồng bán hàng" đổi tên thành "Kinh doanh" |

Chủ sản phẩm chốt: mọi điểm lệch làm theo BRD. Backend Go mới có khung, chưa cài đăng nhập và nông hộ, chưa có dữ liệu thật, nên đổi bây giờ rẻ nhất.

## Quyết định

1. **Một tài khoản một HTX.** Bảng `membership` giữ lại (một dòng nối user với HTX của mình) nhưng có ràng buộc duy nhất theo `user_id`. Admin không có `membership`. Quyền xem HTX khác làm trong module Liên kết HTX (bảng riêng, chỉ đọc, có thời hạn), không thêm `membership`. API đăng nhập vẫn trả mảng `memberships` (tối đa một phần tử) để client không phải đổi hình dạng response; app bỏ bước chọn HTX, thay bằng màn Chọn vai trò (FN-11).
2. **Vai trò (`role`) tách khỏi chức vụ (`position`).**
   - Vai trò trong HTX lưu ở `membership.role`: `manager` (Quản lý HTX) hoặc `staff` (Cán bộ HTX). Admin vẫn là `user.is_platform_admin`, không thuộc HTX nào.
   - `manager` có quyền `edit` trên mọi module HTX đã bật, tính trong code, không lưu `user_permission`. Mỗi HTX luôn có ít nhất một `manager` đang hoạt động (FN-07 BR-01).
   - `staff` có quyền theo `user_permission` do Admin cấp. Chức vụ (`position`, không bắt buộc) chỉ dùng để gợi ý quyền khi tạo tài khoản. Danh sách chức vụ theo BRD: `accountant` (kế toán), `storekeeper` (thủ kho), `technician` (tổ kỹ thuật), `machine_operator` (tổ máy), `other` (khác, không gợi ý quyền). Bỏ `director` (thành vai trò `manager`) và `member` (BRD không còn xã viên đăng nhập).
3. **Email thay SMS.** Bảng `user` thêm `email` (không bắt buộc, duy nhất không phân biệt hoa thường khi có) và `must_change_password`. Mật khẩu tạm, OTP và thông báo cho bên mua gửi bằng email qua outbox; worker có job email thay cho job SMS ở bước 4 của [ADR 0007](0007-backend-go.md). Gửi email dùng SMTP (`net/smtp` của Go, local dùng Mailpit); nhà cung cấp email do Dev Lead chọn (BRD Mục IX). Công tắc OTP là cấu hình toàn hệ thống, mặc định Bật, mỗi lần đổi ghi `audit_log` kèm lý do; bảng cấu hình và bảng OTP làm trong ticket đăng nhập.
4. **Module `household` đổi thành module `staff` (Cán bộ HTX).** Bảng `household` đổi thành `staff_profile` theo FN-13: `code` (CB-xxxx), `full_name`, `phone`, `national_id` (CCCD, duy nhất trong HTX), `hamlet` (ấp), `crop_area_ha`, `livestock_area_ha` (không bắt buộc, cán bộ văn phòng không có), `joined_on`, `user_id` (tài khoản đăng nhập liên kết, có thể trống). Thửa phụ trách và tổ làm bảng riêng khi có module thửa và giao việc. API `/v1/households` đổi thành `/v1/staff`. Module `sales` giữ khóa, đổi tên hiển thị thành "Kinh doanh" (gồm hợp đồng bán hàng, thu gom rơm, bảng giá phụ phẩm).

## Hệ quả

- Được: code, dữ liệu dùng chung và tài liệu khớp BRD trước khi team làm ticket đăng nhập và module đầu tiên; quyền Quản lý HTX không phải cấp tay từng module.
- Mất: bỏ khả năng một người làm cho nhiều HTX bằng một tài khoản (người đó cần tài khoản khác với SĐT khác, hoặc xem qua liên kết). Ticket "households" thành ticket "Cán bộ HTX".
- Mã lỗi `AREA_EXCEEDS_LAND` (diện tích vượt đất của hộ) đổi thành `AREA_EXCEEDS_HTX_LAND`: trần diện tích theo BRD là diện tích HTX theo loại đất, dùng khi lập kế hoạch.
- Việc làm cùng ADR này: `packages/shared/data/shared.json` (module, vai trò, chức vụ, quyền gợi ý), `api/openapi.yaml`, migration đổi schema, `docs/glossary.md`, chữ hiển thị trong `vi.ts`.
- Ticket sau:
  - Đăng nhập: đăng nhập bằng SĐT, đổi mật khẩu lần đầu, quên mật khẩu bằng OTP email, công tắc OTP, tạo tài khoản hàng loạt từ Excel (FN-08 đến FN-11); thêm mã lỗi OTP lúc làm endpoint.
  - Worker: job email thay job SMS.
  - Mobile: bỏ màn chọn HTX, thêm màn Chọn vai trò.
- Còn chờ BA xác nhận (không chặn ticket trên): một người có thể vừa là Quản lý HTX vừa là Cán bộ HTX không (FN-11 nói "các vai trò được gán"); FN-09 nói đăng nhập bằng "tên đăng nhập hoặc SĐT" nhưng không có trường tên đăng nhập; quyền gợi ý cho từng chức vụ.
