# Câu hỏi mở (G0)

Ngày lập: 07/12/2026. Câu có dấu ★ chặn G1.

## A. Cách làm, kiến trúc

| Mã     | Câu hỏi                                                                                                                                                                                                                                                                              | Vì sao hỏi                                                     | Nguồn                             |
| ------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | -------------------------------------------------------------- | --------------------------------- |
| Q-00   | Nơi đặt tài liệu. **Đã chốt 07/12**: chỉ 2 tệp này vào `docs/`; BRD và thiết kế giữ ngoài repo (repo public).                                                                                                                                                                        | `CLAUDE.md`                                                    |
| Q-01 ★ | **Đã chốt 07/12** (ADR 0010): danh mục không có `htx_id`, chỉ Admin sửa, HTX chỉ xem. Câu gốc: danh mục dùng chung (FN-01..05) không có `htx_id`. Viết ADR 0010 cho ngoại lệ này và dùng guard "Admin nền tảng" cho thao tác ghi được không?                                         | Luật repo: mọi truy vấn lọc `htx_id`, repository nhận `htxID`. | `CLAUDE.md`; BRD VI.2             |
| Q-02   | Cách chia PR. **Đã chốt 07/12**: một PR cho cả G1, dựng trên nhánh PR 15.                                                                                                                                                                                                            | —                                                              |
| Q-03   | **Đã chốt 08/12**: Admin thấy cả mục ẩn, đã đóng (lọc theo tab); HTX chỉ thấy mục đang hiện (WebGiong, WebQuyTrinh). Câu gốc: Admin có cần đọc danh mục đã ẩn và mùa đã đóng trên web (bộ lọc), còn HTX chỉ thấy mục đang hiện?                                                      | BR chỉ nói HTX không chọn mới được.                            | FN-01 BR-03, FN-02 BR-01          |
| Q-04   | **Đã xong 07/12**: Mekong Green gửi tệp Danh-muc-DVHC.xlsx (34 tỉnh, 3.321 xã, hiệu lực 01/07/2025), đã nạp bằng `cmd/import-adm` và `cmd/seed`. Câu gốc: dữ liệu ĐVHC 2025 (tỉnh, xã): Mekong Green có sẵn tệp nào (nguồn, định dạng)? G1 cần danh sách tỉnh cho bảng giá phụ phẩm. | FN-06 BR-07 ghi "Mekong Green nạp sẵn".                        | FN-04 luồng phụ, FN-06 BR-07      |
| Q-05   | **Đã chốt 08/12**: nút "+ Thêm cây trồng" trên WebGiong (tên, nhóm cây). Câu gốc: nút "+ Thêm cây trồng" trên màn Cây trồng, giống (tên, nhóm cây). Cần xác nhận. Câu gốc: danh mục **cây** (Lúa, Bắp, Xoài…) do Admin thêm ở màn nào? FN-02 chỉ có "chọn cây" khi thêm giống.       | Không có màn hay trường tạo cây.                               | FN-02 B2                          |
| Q-06   | **Đã chốt 08/12**: nội dung, người gửi, HTX, quy trình và bản, ngày; trạng thái Mới / Đã xem. Làm cùng giai đoạn HTX gửi góp ý. Câu gốc: Góp ý quy trình từ HTX (ChonQuyTrinh → FN-05 "Xem góp ý"): gồm những trường gì, có trạng thái xử lý không?                                  | BRD chỉ nêu luồng phụ.                                         | FN-05 luồng phụ                   |
| Q-07   | **Đã chốt 08/12**: Admin quản lý danh mục loại đất (master data). Câu gốc: Danh mục **loại đất** của HTX cố định (lúa, cây ăn trái, hoa màu, cây công nghiệp, chăn nuôi, thủy sản…) hay Admin quản lý?                                                                               | BRD có "…" ở cuối danh sách.                                   | BRD IV.3 dòng diện tích theo loại |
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
| Q-17 | **Đã chốt 08/12**: 3 nhóm Lúa, Hoa màu, Cây ăn trái theo WebGiong; bỏ Cây công nghiệp. Câu gốc: FN-02 B1 có tab Cây công nghiệp, nhưng phần mô tả FN-02 chỉ liệt kê Lúa, Hoa màu, Cây ăn trái. Lấy 4 nhóm?                                                                                                                      | FN-02 mô tả và B1                       |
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

| Mã   | Nội dung                                                                                                                                                                                                                                                                       | Nguồn                        |
| ---- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ---------------------------- |
| Q-28 | **Đã chốt 08/12**: 3 mùa theo WebThemMuaVu; mùa Cả năm mặc định 01/11 – 31/10 năm sau. Câu gốc: Khung ngày mặc định khi tạo năm: ĐX 15/11–15/03, HT 01/04–31/07, TĐ 15/08–30/11 (lấy theo thiết kế WebMuaVu). Mùa Cả năm mặc định từ ngày đầu ĐX đến ngày cuối TĐ. Đúng không? | FN-01, thiết kế WebThemMuaVu |
| Q-29 | **Đã chốt 08/12**: tấn, kg, trái, bó (đổi "buồng" thành "bó"). Câu gốc: Đơn vị sản lượng của giống: tấn, kg, trái, buồng. Đủ chưa?                                                                                                                                             | FN-02, FN-15                 |
| Q-30 | **Đã chốt 08/12**: mỗi vật tư một giá tham khảo chung. Câu gốc: Thiết kế WebVatTu có giá "Toàn quốc", BRD chỉ nói giá tham khảo. Đang làm một giá tham khảo cho mỗi vật tư, không theo tỉnh.                                                                                   | FN-03, thiết kế WebVatTu     |
| Q-31 | Cột "HTX đang dùng" trên các màn danh mục (thiết kế) cần dữ liệu kế hoạch, kho của G2 trở đi; G1 chưa hiện cột này.                                                                                                                                                            | thiết kế Web\*               |
| Q-32 | **Đã xong 07/12**: danh sách tỉnh nạp từ tệp ĐVHC 2025 (Q-04). Câu gốc: danh sách tỉnh cho bảng giá phụ phẩm đang trống tới khi có tệp ĐVHC 2025.                                                                                                                              | FN-04, FN-06 BR-07           |

## F. G2: HTX, Cán bộ HTX, tài khoản (08/12)

Kế hoạch G2 và các đề xuất dưới đây đã được chủ dự án duyệt 08/12/2026.

| Mã   | Nội dung                                                                                       | Đã chốt                                                                                            | Nguồn                         |
| ---- | ---------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------- | ----------------------------- |
| O-01 | Người đại diện và SĐT đại diện có bắt buộc không? (B2 liệt kê, ngoại lệ chỉ nói thiếu địa chỉ) | Bắt buộc cả hai                                                                                    | FN-06 B2, BR-02               |
| O-02 | Đổi tài khoản Admin thành Quản lý HTX / Cán bộ HTX và ngược lại                                | Không cho; tạo tài khoản mới                                                                       | FN-08 luồng phụ "Sửa vai trò" |
| O-03 | Câu báo lỗi khi khóa hoặc hạ vai trò Quản lý HTX cuối cùng (BRD không có câu)                  | "HTX cần ít nhất một Quản lý HTX đang hoạt động"                                                   | FN-07 BR-01                   |
| O-04 | Thư viện Go đọc, ghi Excel cho tạo hàng loạt                                                   | Thêm `github.com/xuri/excelize/v2`                                                                 | FN-08 B4, B5                  |
| O-05 | Nhật ký truy cập khi Admin xem chi tiết hoặc xuất file                                         | Dùng `audit_log` (`access.view`, `access.export`), không thêm bảng                                 | NĐ 13/2023                    |
| O-06 | Thêm người dùng vào HTX đang Ngừng hoạt động                                                   | Không cho                                                                                          | FN-06 luồng phụ               |
| O-07 | Gửi email mật khẩu tạm khi chưa có worker/outbox                                               | Gửi ngay sau khi lưu; lỗi thì ghi lỗi, Admin gửi lại                                               | FN-07 ngoại lệ                |
| O-08 | "Được xem dữ liệu của HTX" (HTX đã liên kết)                                                   | Dời sang G7 cùng liên kết HTX                                                                      | FN-07 B4, BR-03               |
| O-09 | Cột "Mã HTX" trong file Excel tạo hàng loạt: HTX chưa có mã riêng                              | **Đã chốt 08/12**: dùng số ĐKKD (duy nhất, BR-01), không phân biệt hoa thường                      | FN-08 B4                      |
| O-10 | Menu Admin theo thiết kế (Q-14) không có chỗ cho Cấu hình OTP và Tạo hàng loạt                 | **Đã chốt 08/12**: Cấu hình OTP là mục trong nhóm Tổ chức; Tạo hàng loạt là nút trên màn Tài khoản | Q-14, FN-08                   |

### G3 (FN-09..12, FN-28, FN-29)

Diệu duyệt 08/12 kế hoạch G3 và G3-01..06. Các điểm còn lại làm theo quy tắc "thiết kế trước, rồi BRD"; điểm đánh dấu
**cần xác nhận** là chỗ cả hai nguồn chưa nói rõ.

| Mã    | Nội dung                                          | Cách làm                                                                                                                                                     | Nguồn                     |
| ----- | ------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------- |
| G3-01 | "Số cán bộ" (BRD) hay "Số nông hộ" (thiết kế)     | **Đã chốt 08/12**: Số nông hộ                                                                                                                                | FN-12 B2, KhaiBaoHTX, D18 |
| G3-02 | Vị trí trụ sở cho thời tiết                       | **Đã chốt 08/12**: GPS trên máy (expo-location) và sửa tay vĩ độ, kinh độ; không bản đồ                                                                      | FN-29 điều kiện           |
| G3-03 | Cán bộ phụ trách thửa                             | **Đã chốt 08/12**: làm ở G5 cùng hồ sơ cán bộ                                                                                                                | FN-12 B4                  |
| G3-04 | Thư viện bản đồ                                   | **Đã chốt 08/12**: chưa dùng ở G3                                                                                                                            | FN-12 B4                  |
| G3-05 | Văn bản điều khoản                                | **Đã chốt 08/12**: lưu DB theo phiên bản; hiện là văn bản giữ chỗ `0-giu-cho`, chờ văn bản chính thức                                                        | FN-12 B1, BR-05           |
| G3-06 | Nhà cung cấp thời tiết                            | **Đã chốt 08/12**: interface `weather.Provider` + mock (`WEATHER_PROVIDER=mock`, cấm ở production); bản lưu gần nhất ở `weather_snapshot`, lấy lại sau 1 giờ | FN-29 BR-01, IX.1         |
| G3-07 | Loại đất ban đầu                                  | Lúa, Cây ăn trái, Hoa màu (theo KhaiBaoHTX); BRD B3 có thêm Cây công nghiệp, Admin thêm được ở màn Loại đất                                                  | FN-12 B3, Q-07            |
| G3-08 | Mã thửa tự sinh                                   | `T001`, `T002`… theo HTX. **Cần xác nhận** nếu có quy ước mã khác                                                                                            | FN-12 B4                  |
| G3-09 | Thanh dưới trang chủ                              | Theo thiết kế: Trang chủ, Nông hộ, Công việc, Bán hàng, Báo cáo (BRD B5: Trang chủ, Vụ mùa, Thu gom, Kho & máy, HTX)                                         | FN-28 B5, TrangChuDaiDien |
| G3-10 | Mở màn Thông báo từ đâu                           | Thiết kế không có nút chuông; thêm nút chuông kèm số chưa đọc ở đầu trang chủ. **Cần xác nhận**                                                              | FN-28 luồng phụ, ThongBao |
| G3-11 | Module chưa có màn (G4–G7) bấm từ lưới            | Hiện "Chức năng này có ở bản cập nhật sau." tới khi có màn                                                                                                   | FN-28 B4                  |
| G3-12 | Quên mật khẩu: thiết kế ghi SMS                   | Theo BRD FN-10 và quy tắc dự án: OTP qua email; câu "Nếu tài khoản tồn tại, mã đã được gửi tới email"                                                        | FN-10 B1, ngoại lệ        |
| G3-13 | Màn điều khoản, danh sách thửa, lịch sử diện tích | Thiết kế chưa có artboard; dựng theo khung form chung (DieuKhoan, ThuaDat, mục lịch sử trong HoSoHTX)                                                        | FN-12 B1, B4, luồng phụ   |

### G4 (FN-14..16)

Diệu duyệt 08/12 (11:09) kế hoạch G4 và đề xuất G4-01..14; G4-15..17 phát sinh khi code, Diệu chốt chiều 08/12. Quy tắc
"thiết kế trước, rồi BRD"; điểm đánh dấu **cần xác nhận** là chỗ cả hai nguồn chưa nói rõ.

| Mã    | Nội dung                           | Cách làm                                                                                                                                                      | Nguồn                      |
| ----- | ---------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------- |
| G4-01 | Chọn thửa ở Bước 2                 | **Đã chốt 08/12**: thêm "Thửa trồng" (chọn nhiều, diện tích tự cộng, sửa được) và "Xen canh" vào KHBuoc2                                                      | FN-14 B3, BR-01, 03, AC-05 |
| G4-02 | Loại đất của kế hoạch              | **Đã chốt 08/12**: lấy từ thửa đã chọn; các thửa trong một kế hoạch cùng loại                                                                                 | FN-14 BR-02                |
| G4-03 | Ngày bắt đầu kế hoạch              | **Đã chốt 08/12**: Bước 1 là khung vụ HTX (trong khung chuẩn Admin); ngày dự kiến nhật ký = ngày đầu "Lịch gieo trồng" + ngày thứ; ChonQuyTrinh hiện "Ngày N" | FN-14 B2, BR-05            |
| G4-04 | Vật tư trừ kho                     | **Đã chốt 08/12**: không trừ kho; bỏ dòng "tự trừ kho" ở NhatKyXong                                                                                           | FN-15 BR-03, AC-03         |
| G4-05 | Máy móc sử dụng                    | **Đã chốt 08/12**: thêm ở xác nhận bước, SuaNhatKy, KhaiBaoSanLuong                                                                                           | FN-15 BR-04, FN-16 B2      |
| G4-06 | Nhãn trạng thái mùa vụ             | **Đã chốt 08/12**: Chưa lập / Nháp / Đã lập / Đang làm / Đã chốt                                                                                              | FN-14 B1                   |
| G4-07 | Chốt vụ, phiếu điều chỉnh          | **Đã chốt 08/12**: nút "Chốt vụ" trên thẻ kế hoạch ở TaoVuKeHoach (chỉ Quản lý HTX); sửa sau chốt dùng SuaNhatKy / SuaSanLuong kèm "Lý do điều chỉnh"         | FN-14 BR-06, 07, AC-04     |
| G4-08 | Cảnh báo sản lượng quá lớn         | **Đã chốt 08/12**: theo D20, không cảnh báo ngưỡng                                                                                                            | SanLuongLoi, D20           |
| G4-09 | Độ ẩm với lúa                      | **Đã chốt 08/12**: không bắt buộc (theo thiết kế)                                                                                                             | FN-16 BR-05                |
| G4-10 | "Kết thúc thu hoạch"               | **Đã chốt 08/12**: nút ở DSSanLuong khi đã có đợt thu; áp dụng cả cây thu một lần (xem G4-16)                                                                 | FN-16 AC-03                |
| G4-11 | Kho ảnh, thư viện mới              | **Đã chốt 08/12**: MinIO/S3 (`minio-go/v7`); mobile `expo-image-picker`, `expo-image-manipulator`, `expo-file-system`                                         | FN-15 BR-06                |
| G4-12 | Màn Admin xem góp ý quy trình      | **Đã chốt 08/12**: G4 làm API và nút "Gửi góp ý"; màn Admin ở G8                                                                                              | ChonQuyTrinh               |
| G4-13 | Chép từ cùng vụ năm trước          | **Đã chốt 08/12**: chọn một kế hoạch năm trước để chép (cây, giống, thửa, diện tích), ngày dời sang năm nay                                                   | FN-14 luồng phụ            |
| G4-14 | Chữ nhỏ                            | **Đã chốt 08/12**: "3. Xác nhận việc"; NKCay lọc theo nhóm cây; "Sản lượng lúa tươi" chỉ cho lúa                                                              | NKNam, NKCay, FN-16        |
| G4-15 | Kế hoạch Xen canh và đất còn trống | **Đã chốt 08/12**: kế hoạch Xen canh không cộng vào đất đã dùng                                                                                               | FN-14 BR-02, 03            |
| G4-16 | Bước Thu hoạch                     | **Đã chốt 08/12**: bước cuối, không xác nhận tay; cây thu một lần ghi đủ diện tích thì tự xong; mất mùa một phần vẫn đóng được bằng "Kết thúc thu hoạch"      | FN-16 AC-02, 03            |
| G4-17 | Ghi sản lượng trước ngày Thu hoạch | **Đã chốt 08/12**: chỉ ghi khi ngày dự kiến bước Thu hoạch ≤ hôm nay hoặc đã có đợt thu; câu lỗi "Kế hoạch chưa tới bước Thu hoạch (dự kiến dd/MM/yyyy)"      | FN-16 điều kiện            |
| G4-18 | Mở nhật ký, sản lượng khi mất mạng | Bản đọc gần nhất (NKNam, NKCay, NKVu, NKChiTiet, DSSanLuong) lưu trong SQLite, chỉ dùng khi không gọi được máy chủ                                            | Kế hoạch G4 mục 5          |

### G5 (FN-13, FN-17..19)

Diệu duyệt 08/12 (13:37) kế hoạch G5 và đề xuất G5-01..20 (chi tiết ở doc kế hoạch G5). G5-21..30 là cách làm chọn khi
code cho chỗ thiết kế và BRD chưa nói rõ; điểm đánh dấu **cần xác nhận** là chỗ cả hai nguồn không có.

| Mã    | Nội dung                      | Cách làm                                                                                                                                 | Nguồn                    |
| ----- | ----------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------- | ------------------------ |
| G5-01 | Tên gọi                       | **Đã chốt 08/12**: "Cán bộ HTX", mã CB-0001, tab Tất cả / Đang làm việc / Ngừng; ô Cán bộ HTX trên trang chủ đổi theo                    | FN-13, BRD v1.3          |
| G5-03 | Thêm bằng giọng nói           | **Đã chốt 08/12**: `expo-speech-recognition` (nhận dạng tiếng Việt có sẵn của máy), tách thông tin trên máy, người dùng soát lại         | FN-13 B3, BR-05          |
| G5-08 | Tiền ở phiếu xuất, báo cáo    | **Đã chốt 08/12**: theo BRD, không giá vốn; BCTieuThu chỉ 3 số lượng tách riêng                                                          | FN-17 BR-04, FN-19 BR-02 |
| G5-16 | Kiểm kê trước khi chốt vụ     | **Đã chốt 08/12**: "Chốt vụ" cần một phiếu kiểm kê Đã lưu có ngày trong khung vụ (khung HTX, không có thì khung chuẩn Admin) tới hôm nay | FN-17 BR-05              |
| G5-21 | Mã đối tác                    | DT-0001 (đếm riêng theo HTX), dùng chung cho nhà cung cấp và đơn vị mua                                                                  | FN-18 B2                 |
| G5-22 | Đổi tên kho                   | Tên kho mặc định "Kho " + tên HTX; chưa làm màn đổi tên. **Cần xác nhận** có cần không                                                   | FN-17                    |
| G5-23 | Thửa đã có người phụ trách    | Lưu bị chặn và hỏi "Chuyển thửa sang cán bộ này?"; đồng ý thì đóng phụ trách cũ từ hôm nay, mở cho người mới                             | FN-13 BR-06, G5-04       |
| G5-24 | Người nhận ở phiếu xuất       | Chọn trong hồ sơ Cán bộ HTX đang làm việc (cả mục đích Khác)                                                                             | FN-19 B4                 |
| G5-25 | Hủy phiếu bán đã thu một phần | Hủy phiếu thì phiếu ra khỏi công nợ; khoản đã thu giữ trong lịch sử, không tự hoàn. **Cần xác nhận**                                     | FN-13 BR-03              |
| G5-26 | Phiếu kiểm kê nháp            | Mỗi HTX một phiếu nháp một lúc; dòng không nhập số thực tế thì bỏ qua, không điều chỉnh                                                  | FN-17 B2                 |
| G5-27 | Trùng SĐT                     | Câu lỗi như CCCD: "Số này đã đăng ký ở cán bộ X. Mỗi cán bộ chỉ một số."                                                                 | FN-13 ngoại lệ           |
| G5-28 | Xem, hủy phiếu xuất           | Thiết kế chưa có màn chi tiết phiếu xuất; thêm ChiTietPhieuXuat (nội dung phiếu, "Hủy phiếu" kèm lý do)                                  | FN-19                    |
| G5-29 | Màn tổ                        | DSTo (danh sách) và SuaTo (thêm, sửa) theo khung form chung; mở từ nút "Tổ" trên HoXaVien                                                | G5-05                    |
| G5-30 | Ảnh hóa đơn khi lập phiếu mới | Chụp trên form, gửi sau khi phiếu lưu xong; tệp tải lên kho qua hàng đợi ảnh như nhật ký                                                 | G5-13                    |
