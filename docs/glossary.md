# Từ điển thuật ngữ (Việt - Anh)

Tên trong code (biến, bảng, endpoint) dùng tiếng Anh theo bảng này; chữ hiển thị dùng tiếng Việt trong `packages/shared/src/i18n/vi.ts`.
Thêm thuật ngữ mới vào đây trước khi đặt tên trong code.

| Tiếng Việt                      | Trong code                       | Ghi chú                                                                                |
| ------------------------------- | -------------------------------- | -------------------------------------------------------------------------------------- |
| Hợp tác xã (HTX)                | `htx`                            | Giữ nguyên `htx`, không dịch thành cooperative                                         |
| Module (của HTX)                | `module` / `ModuleKey`           | 10 module, bật/tắt theo HTX                                                            |
| Người dùng, tài khoản           | `user`                           | Đăng nhập bằng SĐT; có email nhận mật khẩu tạm, OTP (ADR 0008)                         |
| Admin                           | `isPlatformAdmin`                | Nhân sự Mekong Green, dùng web, không thuộc HTX nào                                    |
| Thành viên HTX (user thuộc HTX) | `membership`                     | Mỗi tài khoản thuộc đúng một HTX; xem HTX khác qua liên kết                            |
| Vai trò                         | `role`                           | `manager`, `staff` (vai trò trong HTX)                                                 |
| Quản lý HTX                     | `manager`                        | Giám đốc HTX; quyền Nhập mọi module HTX đã bật                                         |
| Cán bộ HTX (vai trò)            | `staff`                          | Quyền theo từng module do Admin cấp                                                    |
| Chức vụ                         | `position`                       | Chỉ gợi ý quyền mặc định: accountant, storekeeper, technician, machine_operator, other |
| Quyền Không / Xem / Nhập        | `none` / `view` / `edit`         | `PermissionLevel`                                                                      |
| Kế toán                         | `accountant`                     |                                                                                        |
| Thủ kho                         | `storekeeper`                    |                                                                                        |
| Tổ kỹ thuật                     | `technician`                     |                                                                                        |
| Tổ máy                          | `machine_operator`               |                                                                                        |
| Mã OTP                          | `otp`                            | 6 số, gửi qua email, hiệu lực 5 phút                                                   |
| Hồ sơ Cán bộ HTX                | `staffProfile`                   | Mã CB-xxxx; module `staff`; khác tài khoản đăng nhập                                   |
| CCCD                            | `nationalId`                     | Duy nhất trong HTX; che trong danh sách                                                |
| Ấp                              | `hamlet`                         |                                                                                        |
| Diện tích phụ trách             | `cropAreaHa` / `livestockAreaHa` | Trồng trọt / chăn nuôi, không bắt buộc                                                 |
| Tổ (tổ kỹ thuật, tổ máy…)       | `team`                           | Thành viên là Cán bộ HTX; dùng để giao việc                                            |
| Công nợ cán bộ                  | `staffDebt`                      | Dịch vụ, phiếu xuất bán ghi nợ trừ số đã thu                                           |
| Thửa đất                        | `parcel`                         | Có GPS (PostGIS)                                                                       |
| Mùa vụ, vụ                      | `season`                         | Ví dụ vụ Đông Xuân                                                                     |
| Cây trồng                       | `crop`                           |                                                                                        |
| Giống                           | `variety`                        |                                                                                        |
| Kế hoạch sản xuất               | `plan`                           |                                                                                        |
| Quy trình canh tác              | `process`                        |                                                                                        |
| Phiên bản quy trình             | `processVersion`                 | Không sửa sau khi phát hành                                                            |
| Bước quy trình                  | `processStep`                    |                                                                                        |
| Nhật ký sản xuất                | `diary` / `diaryEntry`           |                                                                                        |
| Sản lượng                       | `yield`                          |                                                                                        |
| Vật tư                          | `material`                       |                                                                                        |
| Phụ phẩm (rơm, trấu)            | `byproduct`                      |                                                                                        |
| Kho vật tư                      | `inventory`                      |                                                                                        |
| Phiếu kho                       | `stockDoc`                       | type: `in` (nhập), `out` (xuất); không tính giá vốn (ADR 0009)                         |
| Nguồn nhập                      | `source`                         | `purchase` (mua), `mekong_green` (Mekong Green cấp), `support` (hỗ trợ)                |
| Dòng phiếu                      | `stockDocLine`                   |                                                                                        |
| Phiếu đảo                       | `reversal`                       | Hủy chứng từ                                                                           |
| Thu gom                         | `collection`                     |                                                                                        |
| Phiếu cân                       | `weighTicket`                    |                                                                                        |
| Dịch vụ (thuê, mua)             | `service` / `serviceOrder`       |                                                                                        |
| Module Kinh doanh               | `sales`                          | Hợp đồng bán hàng, thu gom phụ phẩm, bảng giá phụ phẩm                                 |
| Hợp đồng bán hàng               | `salesContract`                  |                                                                                        |
| Bên mua                         | `buyer`                          | Không có tài khoản; ký qua link gửi email                                              |
| Đơn bán                         | `salesOrder`                     |                                                                                        |
| Bảng giá                        | `priceList`                      |                                                                                        |
| Lô giao hàng                    | `lot`                            | Mỗi lô một mã QR                                                                       |
| Xác thực QR, truy xuất          | `trace`                          | Trang công khai `/t/[code]`                                                            |
| Công việc, giao việc            | `task` / `taskAssignment`        |                                                                                        |
| Liên kết HTX                    | `linking` / `dataShare`          | Chia sẻ dữ liệu có thời hạn, chỉ đọc                                                   |
| Báo cáo                         | `report`                         |                                                                                        |
| Sổ sách lỗ lãi vụ               | `seasonProfit`                   | Thu − Chi theo chứng từ (ADR 0009)                                                     |
| Nhật ký thay đổi                | `auditLog`                       |                                                                                        |
