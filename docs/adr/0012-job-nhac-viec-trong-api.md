# 0012. Job nhắc hạn việc chạy trong tiến trình API

- Trạng thái: Chấp nhận
- Ngày: 08/12/2026
- Người quyết định: Diệu (duyệt kế hoạch G7, câu G7-10 theo đề xuất)

## Bối cảnh

FN-25 cần nhắc người nhận trước hạn 1 ngày và báo quá hạn cho người nhận và người giao. Kiến trúc (ADR 0001, 0007) có
worker đọc outbox, nhưng worker chưa được dựng. Thông báo trong app chỉ là một dòng trong bảng `notification`, không gọi
mạng ra ngoài.

## Quyết định

- `task.RunReminders` chạy như một goroutine trong `cmd/api`, 15 phút một lần.
- Nhắc trước hạn: từ 07:00 giờ Việt Nam, các việc còn mở có hạn là ngày mai.
- Báo quá hạn: các việc còn mở có hạn trước hôm nay.
- Không gửi trùng: mỗi việc được đánh dấu bằng `UPDATE ... SET due_reminded_at / overdue_notified_at ... RETURNING`
  trước khi tạo thông báo. Nhiều bản API chạy song song cũng chỉ một bản lấy được việc. Đổi hạn thì xóa dấu để nhắc lại.

## Hệ quả

- Không cần dựng worker chỉ để nhắc việc; lỗi của job ghi log, không làm dừng API.
- Khi worker outbox có, chuyển `RunReminders` sang worker mà không đổi nghiệp vụ.
- Nếu đánh dấu xong mà tạo thông báo lỗi thì lần đó không gửi lại (chấp nhận được với thông báo trong app).
