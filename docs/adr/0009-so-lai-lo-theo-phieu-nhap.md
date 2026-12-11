# 0009. Sổ lãi lỗ vụ tính chi vật tư theo phiếu nhập, không tính giá vốn

- Trạng thái: Chấp nhận
- Ngày: 07/12/2026
- Người quyết định: chủ sản phẩm Mekong Green

## Bối cảnh

[ADR 0003](0003-so-lai-lo.md) (đề xuất) tính chi vật tư từ phiếu xuất kho cho kế hoạch theo giá vốn. BRD từ v1.5 bỏ tính giá vốn xuất kho, và v1.8 quy định cách tính sổ sách lỗ lãi vụ (FN-18 BR-02, FN-19 BR-02, FN-30 BR-02, AC-02). Chủ sản phẩm chốt làm theo BRD. Câu hỏi còn mở của ADR 0003 (HTX bán lúa của mình hay bán hộ) được BRD trả lời: doanh thu là hợp đồng bán của HTX.

## Quyết định

- **Không tính giá vốn xuất kho.** Phiếu xuất chỉ ghi số lượng. Phiếu xuất bán cho Cán bộ HTX ghi giá bán, thành tiền = số lượng × giá bán.
- **Lãi vụ = Thu − Chi**, chỉ tổng hợp từ chứng từ, không nhập tay số tổng:
  - Thu = thành tiền hợp đồng bán chưa hủy + tiền dịch vụ (gồm bán vật tư cho Cán bộ HTX).
  - Chi = tiền vật tư theo phiếu nhập trong vụ + chi dịch vụ (máy, ngày công).
  - Phiếu nhập nguồn "Mekong Green cấp" hoặc "Hỗ trợ" vẫn ghi đơn giá để tính giá trị tồn kho, nhưng không cộng vào chi.
- Lãi/ha = lãi vụ / diện tích HTX trong vụ. Ô "giá bán" chỉnh tay trên màn báo cáo chỉ để mô phỏng, không lưu.
- Vụ đã chốt dùng số liệu tại thời điểm chốt cộng các phiếu điều chỉnh.

## Hệ quả

- Được: không cần tính giá vốn (bình quân, FIFO) khi xuất kho; phiếu xuất và tồn kho đơn giản hơn; tổng chi vật tư đối chiếu thẳng với hóa đơn nhập.
- Mất: chi vật tư của vụ là tiền mua trong vụ, không phải giá trị vật tư đã dùng; vật tư mua vụ này dùng vụ sau vẫn tính vào vụ mua.
- Phiếu nhập cần trường nguồn (`purchase`, `mekong_green`, `support`) và cách gắn phiếu vào vụ. Cách gắn (theo ngày phiếu nằm trong khung vụ, hay chọn vụ trên phiếu) chờ BA xác nhận trước khi làm báo cáo.
- Thay [ADR 0003](0003-so-lai-lo.md).
