# Câu hỏi mở (G0)

Ngày lập: 07/12/2026. Câu có dấu ★ chặn G1.

## A. Cách làm, kiến trúc

| Mã     | Câu hỏi                                                                                                                                                                                                                                                                              | Vì sao hỏi                                                     | Nguồn                             |
| ------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | -------------------------------------------------------------- | --------------------------------- |
| Q-00   | Nơi đặt tài liệu. **Đã chốt 07/12**: chỉ 2 tệp này vào `docs/`; BRD và thiết kế giữ ngoài repo (repo public).                                                                                                                                                                        | `CLAUDE.md`                                                    |
| Q-01 ★ | **Đã chốt 07/12** (ADR 0010): danh mục không có `htx_id`, chỉ Admin sửa, HTX chỉ xem. Câu gốc: danh mục dùng chung (FN-01..05) không có `htx_id`. Viết ADR 0010 cho ngoại lệ này và dùng guard "Admin nền tảng" cho thao tác ghi được không?                                         | Luật repo: mọi truy vấn lọc `htx_id`, repository nhận `htxID`. | `CLAUDE.md`; BRD VI.2             |
| Q-02   | Cách chia PR. **Đã chốt 07/12**: một PR cho cả G1, dựng trên nhánh PR 15.                                                                                                                                                                                                            | —                                                              |
| Q-03   | Admin có cần đọc danh mục đã ẩn và mùa đã đóng trên web (bộ lọc), còn HTX chỉ thấy mục đang hiện?                                                                                                                                                                                    | BR chỉ nói HTX không chọn mới được.                            | FN-01 BR-03, FN-02 BR-01          |
| Q-04   | **Đã xong 07/12**: Mekong Green gửi tệp Danh-muc-DVHC.xlsx (34 tỉnh, 3.321 xã, hiệu lực 01/07/2025), đã nạp bằng `cmd/import-adm` và `cmd/seed`. Câu gốc: dữ liệu ĐVHC 2025 (tỉnh, xã): Mekong Green có sẵn tệp nào (nguồn, định dạng)? G1 cần danh sách tỉnh cho bảng giá phụ phẩm. | FN-06 BR-07 ghi "Mekong Green nạp sẵn".                        | FN-04 luồng phụ, FN-06 BR-07      |
| Q-05   | **Tạm làm (G1, đề xuất)**: nút "+ Thêm cây trồng" trên màn Cây trồng, giống (tên, nhóm cây). Cần xác nhận. Câu gốc: danh mục **cây** (Lúa, Bắp, Xoài…) do Admin thêm ở màn nào? FN-02 chỉ có "chọn cây" khi thêm giống.                                                              | Không có màn hay trường tạo cây.                               | FN-02 B2                          |
| Q-06   | Góp ý quy trình từ HTX (ChonQuyTrinh → FN-05 "Xem góp ý"): gồm những trường gì, có trạng thái xử lý không?                                                                                                                                                                           | BRD chỉ nêu luồng phụ.                                         | FN-05 luồng phụ                   |
| Q-07   | Danh mục **loại đất** của HTX cố định (lúa, cây ăn trái, hoa màu, cây công nghiệp, chăn nuôi, thủy sản…) hay Admin quản lý?                                                                                                                                                          | BRD có "…" ở cuối danh sách.                                   | BRD IV.3 dòng diện tích theo loại |
| Q-08   | Tổ (team): trường gì, ai tạo, một cán bộ thuộc mấy tổ?                                                                                                                                                                                                                               | IX.2 mục 3 yêu cầu thêm màn quản lý tổ, nhưng không có đặc tả. | BRD IV.2, IX.2                    |
| Q-09   | Danh bạ đối tác: trường nào (mã, tên, MST, SĐT, email, địa chỉ)?                                                                                                                                                                                                                     | Chỉ nêu "có mã, chọn lại".                                     | BRD VII                           |
| Q-10   | Mỗi HTX một kho hay nhiều kho?                                                                                                                                                                                                                                                       | Thiết kế có "Kho Ấp 3"; PL-A có trường "kho".                  | PL-A, TonVatTu                    |
| Q-11   | Ước lượng và nơi chạy test dài, CI: dùng GitHub Actions hiện có?                                                                                                                                                                                                                     | Chưa kiểm tra CI ở G0.                                         | —                                 |

## B. Mâu thuẫn trong BRD v1.8

| Mã   | Mâu thuẫn                                                                                                                                                                                                                                                                                                                       | Nguồn                                   |
| ---- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------- |
| Q-12 | FN-09 ghi "tên đăng nhập hoặc SĐT", nhưng BR-01 ghi "tên đăng nhập mặc định là SĐT 10 số". FN-07, FN-08 không có trường tên đăng nhập riêng. Có cần trường username khác SĐT không? (đã hỏi BA trước đây, chưa có trả lời)                                                                                                      | FN-09 B1, BR-01; FN-07 B2               |
| Q-13 | FN-18 mô tả và UR-HTX-11 còn ghi "chụp hóa đơn để tự điền" hoặc "nhập nhanh bằng ảnh", trong khi VII và IX.2 mục 3b bỏ OCR. Xác nhận: chỉ đính kèm ảnh hóa đơn?                                                                                                                                                                 | FN-18, III UR-HTX-11, VII, IX.2 3b      |
| Q-14 | Quyền Admin với FN-23 ("— chưa có màn") và FN-24 ("Cần xác nhận") mâu thuẫn với FN-04 (Admin nhập bảng giá theo tỉnh) và FN-31 (Admin xem Thu gom). Menu Admin (VI.3) cũng không có Thu gom và Hồ sơ HTX, dù FN-31 có.                                                                                                          | VI.2, VI.3, FN-04, FN-31                |
| Q-15 | Giới hạn OTP: BRD FN-10 không giới hạn số lần nhập sai hay số mã mỗi giờ. Repo (`docs/ARCHITECTURE.md`, PR 15) đang chặn "5 mã mỗi giờ, sai 5 lần thì mã hết dùng"; thiết kế QuenMatKhau ghi "Còn 2 lần thử", đếm ngược 45 giây (BRD 60 giây). Giữ giới hạn bảo mật của repo không? Theo quyết định "làm theo BRD" thì phải bỏ. | FN-10, VII "khóa tạm khi sai nhiều lần" |
| Q-16 | FN-13 "gọi, nhắn tin": nhắn tin là mở ứng dụng SMS của điện thoại (không phải hệ thống gửi SMS)?                                                                                                                                                                                                                                | FN-13, VII "Không dùng SMS"             |
| Q-17 | FN-02 B1 có tab Cây công nghiệp, nhưng phần mô tả FN-02 chỉ liệt kê Lúa, Hoa màu, Cây ăn trái. Lấy 4 nhóm?                                                                                                                                                                                                                      | FN-02 mô tả và B1                       |
| Q-18 | Hình 1–4 (BPMN) là ảnh, chưa đọc được. Có bản vẽ gốc (draw.io, BPMN) không?                                                                                                                                                                                                                                                     | BRD II                                  |

## C. Thiết kế khác BRD, ngoài IX.2 (cần quyết trước khi làm màn đó)

Chi tiết ở IMPLEMENTATION_PLAN mục 8 (D1–D27). Câu hỏi chung:

| Mã   | Câu hỏi                                                                                                                                                                                                                                                                  |
| ---- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Q-19 | **Đã chốt 07/12**: màn làm theo artifact thiết kế; chỗ làm theo thiết kế sẽ sai BR/AC thì hỏi lại. Câu gốc: với các màn G1 (D1–D8, D17): làm UI theo BRD dựa trên khung thiết kế hiện có (thêm trường, đổi chữ, bỏ ngưỡng cảnh báo), hay chờ designer cập nhật artboard? |
| Q-20 | D19 (KHBuoc2 có vật nuôi), D20, D24 (ngưỡng cảnh báo sản lượng, thu gom), D21 (giới hạn OTP), D23 (bên mua gõ tự do): xác nhận làm theo BRD, bỏ các phần này?                                                                                                            |
| Q-21 | D15: che SĐT trên WebDLNongHo với Admin. Có cần nút "xem đầy đủ" kèm ghi nhật ký truy cập không, hay luôn che?                                                                                                                                                           |
| Q-22 | D9: lỗi "Bật ít nhất một module" còn ý nghĩa khi 3 module lõi luôn bật?                                                                                                                                                                                                  |
| Q-23 | Email cskh@mekonggreen.vn trong thiết kế (D27) là kênh liên hệ Admin thật cho "Chưa có tài khoản? Liên hệ quản trị viên" (FN-09)?                                                                                                                                        |

## D. Chưa có số liệu (không tự đặt)

| Mã   | Nội dung                                                                                                                     | Nguồn                             |
| ---- | ---------------------------------------------------------------------------------------------------------------------------- | --------------------------------- |
| Q-24 | Chỉ tiêu tính sẵn sàng (uptime), RPO/RTO, tần suất sao lưu, nơi lưu bản sao. BRD giao Dev Lead đề xuất theo hạ tầng thực tế. | BRD VII, IX.1 mục 2               |
| Q-25 | Nhà cung cấp email (hiện SMTP), dịch vụ thời tiết, nhận dạng giọng nói tiếng Việt, bản đồ/GPS, và ngân sách vận hành.        | BRD IX.1 mục 1                    |
| Q-26 | Thời hạn link ký hợp đồng; hiệu lực OTP bên mua.                                                                             | BRD VII "link có thời hạn", FN-21 |
| Q-27 | Dung lượng và số ảnh tối đa mỗi bước nhật ký, phiếu cân; thời gian giữ ảnh.                                                  | VII offline kèm ảnh               |

## E. Phát sinh khi làm G1 (07/12)

Các điểm dưới đây đang chạy theo đề xuất ghi trong code (chữ "Đề xuất"), chờ xác nhận.

| Mã   | Nội dung                                                                                                                                                                       | Nguồn                        |
| ---- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ---------------------------- |
| Q-28 | Khung ngày mặc định khi tạo năm: ĐX 15/11–15/03, HT 01/04–31/07, TĐ 15/08–30/11 (lấy theo thiết kế WebMuaVu). Mùa Cả năm mặc định từ ngày đầu ĐX đến ngày cuối TĐ. Đúng không? | FN-01, thiết kế WebThemMuaVu |
| Q-29 | Đơn vị sản lượng của giống: tấn, kg, trái, buồng. Đủ chưa?                                                                                                                     | FN-02, FN-15                 |
| Q-30 | Thiết kế WebVatTu có giá "Toàn quốc", BRD chỉ nói giá tham khảo. Đang làm một giá tham khảo cho mỗi vật tư, không theo tỉnh.                                                   | FN-03, thiết kế WebVatTu     |
| Q-31 | Cột "HTX đang dùng" trên các màn danh mục (thiết kế) cần dữ liệu kế hoạch, kho của G2 trở đi; G1 chưa hiện cột này.                                                            | thiết kế Web\*               |
| Q-32 | **Đã xong 07/12**: danh sách tỉnh nạp từ tệp ĐVHC 2025 (Q-04). Câu gốc: danh sách tỉnh cho bảng giá phụ phẩm đang trống tới khi có tệp ĐVHC 2025.                              | FN-04, FN-06 BR-07           |

## F. G2: HTX, Cán bộ HTX, tài khoản (08/12)

Kế hoạch G2 và các đề xuất dưới đây đã được chủ dự án duyệt 08/12/2026.

| Mã   | Nội dung                                                                                       | Đã chốt                                                            | Nguồn                         |
| ---- | ---------------------------------------------------------------------------------------------- | ------------------------------------------------------------------ | ----------------------------- |
| O-01 | Người đại diện và SĐT đại diện có bắt buộc không? (B2 liệt kê, ngoại lệ chỉ nói thiếu địa chỉ) | Bắt buộc cả hai                                                    | FN-06 B2, BR-02               |
| O-02 | Đổi tài khoản Admin thành Quản lý HTX / Cán bộ HTX và ngược lại                                | Không cho; tạo tài khoản mới                                       | FN-08 luồng phụ "Sửa vai trò" |
| O-03 | Câu báo lỗi khi khóa hoặc hạ vai trò Quản lý HTX cuối cùng (BRD không có câu)                  | "HTX cần ít nhất một Quản lý HTX đang hoạt động"                   | FN-07 BR-01                   |
| O-04 | Thư viện Go đọc, ghi Excel cho tạo hàng loạt                                                   | Thêm `github.com/xuri/excelize/v2`                                 | FN-08 B4, B5                  |
| O-05 | Nhật ký truy cập khi Admin xem chi tiết hoặc xuất file                                         | Dùng `audit_log` (`access.view`, `access.export`), không thêm bảng | NĐ 13/2023                    |
| O-06 | Thêm người dùng vào HTX đang Ngừng hoạt động                                                   | Không cho                                                          | FN-06 luồng phụ               |
| O-07 | Gửi email mật khẩu tạm khi chưa có worker/outbox                                               | Gửi ngay sau khi lưu; lỗi thì ghi lỗi, Admin gửi lại               | FN-07 ngoại lệ                |
| O-08 | "Được xem dữ liệu của HTX" (HTX đã liên kết)                                                   | Dời sang G7 cùng liên kết HTX                                      | FN-07 B4, BR-03               |
