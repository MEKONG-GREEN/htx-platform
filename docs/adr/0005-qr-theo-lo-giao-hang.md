# 0005. QR theo lô giao hàng

- Trạng thái: Đề xuất

## Quyết định

Mỗi mã QR gắn một lô giao hàng, chỉ sinh khi lô đã có dữ liệu thu hoạch thật. Trang `/t/[code]` chỉ hiện trường được đánh dấu công khai (không SĐT, không CCCD) và có giới hạn tần suất truy cập.

## Hệ quả

Không có QR "trống"; người mua luôn thấy dữ liệu thật của đúng lô.
