# Architecture Decision Records

Mỗi quyết định kiến trúc hoặc nghiệp vụ có ảnh hưởng lâu dài ghi thành một file `NNNN-ten-ngan.md` theo mẫu [template.md](template.md).
Không sửa ADR đã chấp nhận; đổi ý thì viết ADR mới và đánh dấu ADR cũ là "Bị thay bởi NNNN".

| Số                                         | Quyết định                                            | Trạng thái                                   |
| ------------------------------------------ | ----------------------------------------------------- | -------------------------------------------- |
| [0001](0001-modular-monolith.md)           | Modular monolith TypeScript                           | Bị thay một phần bởi 0007                    |
| [0002](0002-nhat-ky-theo-ke-hoach.md)      | Nhật ký và sản lượng ghi theo kế hoạch                | Đề xuất                                      |
| [0003](0003-so-lai-lo.md)                  | Cách tính sổ lãi lỗ                                   | Bị thay bởi 0009                             |
| [0004](0004-phieu-kho-nhieu-dong.md)       | Phiếu kho nhiều dòng, hủy bằng phiếu đảo              | Đề xuất                                      |
| [0005](0005-qr-theo-lo-giao-hang.md)       | QR theo lô giao hàng                                  | Đề xuất                                      |
| [0006](0006-chu-ky-ngon-tay.md)            | Chữ ký ngón tay chỉ là xác nhận nội bộ                | Đề xuất                                      |
| [0007](0007-backend-go.md)                 | Backend viết bằng Go                                  | Chấp nhận (job SMS thay bởi email, xem 0008) |
| [0008](0008-tai-khoan-vai-tro-theo-brd.md) | Tài khoản, vai trò, module Cán bộ HTX theo BRD v1.8   | Chấp nhận                                    |
| [0009](0009-so-lai-lo-theo-phieu-nhap.md)  | Sổ lãi lỗ theo phiếu nhập, không giá vốn              | Chấp nhận                                    |
| [0010](0010-danh-muc-dung-chung.md)        | Danh mục dùng chung không thuộc HTX nào               | Chấp nhận                                    |
| [0011](0011-quan-tri-htx-va-tai-khoan.md)  | Admin quản lý HTX và tài khoản                        | Đề xuất                                      |
| [0012](0012-job-nhac-viec-trong-api.md)    | Job nhắc hạn việc chạy trong tiến trình API           | Chấp nhận                                    |
| [0013](0013-vat-nuoi-bang-rieng.md)        | Vật nuôi bảng riêng, kế hoạch cây trồng hoặc vật nuôi | Chấp nhận                                    |
| [0014](0014-e2e-web-playwright.md)         | E2E trình duyệt cho web Admin bằng Playwright         | Chấp nhận                                    |
