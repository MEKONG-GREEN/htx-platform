# 0004. Phiếu kho nhiều dòng, hủy bằng phiếu đảo

- Trạng thái: Đề xuất

## Quyết định

- Phiếu nhập/xuất kho luôn có nhiều dòng (mỗi dòng một vật tư, số lượng, đơn giá).
- Tồn kho là sổ cái (ledger): tính bằng tổng các dòng phiếu, không lưu cột tồn sửa tay.
- Không xóa, không sửa phiếu đã ghi sổ; muốn hủy thì tạo phiếu đảo tham chiếu phiếu gốc, kèm lý do trong audit_log.

## Hệ quả

Lịch sử kho truy vết được; báo cáo tồn tại một ngày bất kỳ tính lại được.
