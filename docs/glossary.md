# Từ điển thuật ngữ (Việt - Anh)

Tên trong code (biến, bảng, endpoint) dùng tiếng Anh theo bảng này; chữ hiển thị dùng tiếng Việt trong `packages/shared/src/i18n/vi.ts`.
Thêm thuật ngữ mới vào đây trước khi đặt tên trong code.

| Tiếng Việt                      | Trong code                 | Ghi chú                                               |
| ------------------------------- | -------------------------- | ----------------------------------------------------- |
| Hợp tác xã (HTX)                | `htx`                      | Giữ nguyên `htx`, không dịch thành cooperative        |
| Module (của HTX)                | `module` / `ModuleKey`     | 10 module, bật/tắt theo HTX                           |
| Người dùng                      | `user`                     |                                                       |
| Thành viên HTX (user thuộc HTX) | `membership`               | Một user có thể thuộc nhiều HTX                       |
| Chức vụ                         | `position`                 | director, technician, accountant, storekeeper, member |
| Quyền Xem / Nhập                | `view` / `edit`            | `PermissionLevel`                                     |
| Giám đốc                        | `director`                 |                                                       |
| Tổ kỹ thuật                     | `technician`               |                                                       |
| Kế toán                         | `accountant`               |                                                       |
| Thủ kho                         | `storekeeper`              |                                                       |
| Xã viên                         | `member`                   |                                                       |
| Nông hộ, hộ xã viên             | `household`                |                                                       |
| Chủ hộ                          | `headName`                 |                                                       |
| Thửa đất                        | `parcel`                   | Có GPS (PostGIS)                                      |
| Mùa vụ, vụ                      | `season`                   | Ví dụ vụ Đông Xuân                                    |
| Cây trồng                       | `crop`                     |                                                       |
| Giống                           | `variety`                  |                                                       |
| Kế hoạch sản xuất               | `plan`                     |                                                       |
| Quy trình canh tác              | `process`                  |                                                       |
| Phiên bản quy trình             | `processVersion`           | Không sửa sau khi phát hành                           |
| Bước quy trình                  | `processStep`              |                                                       |
| Nhật ký sản xuất                | `diary` / `diaryEntry`     |                                                       |
| Sản lượng                       | `yield`                    |                                                       |
| Vật tư                          | `material`                 |                                                       |
| Phụ phẩm (rơm, trấu)            | `byproduct`                |                                                       |
| Kho vật tư                      | `inventory`                |                                                       |
| Phiếu kho                       | `stockDoc`                 | type: `in` (nhập), `out` (xuất)                       |
| Dòng phiếu                      | `stockDocLine`             |                                                       |
| Phiếu đảo                       | `reversal`                 | Hủy chứng từ                                          |
| Thu gom                         | `collection`               |                                                       |
| Phiếu cân                       | `weighTicket`              |                                                       |
| Dịch vụ (thuê, mua)             | `service` / `serviceOrder` |                                                       |
| Hợp đồng bán hàng               | `salesContract`            |                                                       |
| Đơn bán                         | `salesOrder`               |                                                       |
| Bảng giá                        | `priceList`                |                                                       |
| Lô giao hàng                    | `lot`                      | Mỗi lô một mã QR                                      |
| Xác thực QR, truy xuất          | `trace`                    | Trang công khai `/t/[code]`                           |
| Công việc, giao việc            | `task` / `taskAssignment`  |                                                       |
| Liên kết HTX                    | `linking` / `dataShare`    | Chia sẻ dữ liệu có thời hạn, chỉ đọc                  |
| Báo cáo                         | `report`                   |                                                       |
| Nhật ký thay đổi                | `auditLog`                 |                                                       |
