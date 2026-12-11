# 0013. Vật nuôi dùng bảng riêng, kế hoạch có loại cây trồng hoặc vật nuôi

- Trạng thái: Chấp nhận
- Ngày: 10/12/2026
- Người quyết định: Diệu (chủ sản phẩm)

## Bối cảnh

Trước đây D19 / Q-20 ghi kế hoạch chăn nuôi ngoài phạm vi, theo BRD I "Ngoài phạm vi phiên bản này". Thiết kế KHBuoc2 lại có tab Vật nuôi (Bò lai Sind, chuồng trại).

Ngày 10/12/2026 Diệu chốt làm vật nuôi đủ chuỗi, gồm:

- danh mục;
- quy trình chăn nuôi;
- kế hoạch, nhật ký, xuất chuồng;
- bán hàng, QR, báo cáo, dữ liệu Admin.

Chi tiết ở `.claude/plans/vat-nuoi.md`.

Danh mục cây trồng có 3 cấp: Nhóm cây → Cây trồng → Giống. Giống cây có nhiều trường chỉ đúng với cây: hệ số rơm, mùa vụ phù hợp, kiểu thu hoạch. Nhiều chỗ trong code dựa vào nhóm cây:

- luật rơm, độ ẩm của lúa;
- lọc loại máy theo nhóm cây;
- kiểm đất còn trống theo diện tích.

Kế hoạch (`plan`) và mọi bảng đi sau nó lưu sẵn tên cây, tên giống vào cột chụp lại (`crop_name`, `variety_name`). Các bảng đi sau là nhật ký, kho, công việc, lô QR, báo cáo.

## Quyết định

1. **Vật nuôi dùng bảng riêng, chỉ 2 cấp.** Có hai bảng: `livestock` (Vật nuôi, ví dụ Bò) và `livestock_breed` (Giống, ví dụ Bò lai Sind). Không có nhóm vật nuôi.
   - Giống vật nuôi chỉ có thời gian nuôi (`raising_days_min/max`, ngày) và đơn vị xuất chuồng (`yield_unit`: `ton` | `kg`). Không có hệ số rơm, không có mùa vụ phù hợp.
   - Phương án đã cân nhắc: dùng chung 3 cấp của cây trồng, thêm cờ loại (cây trồng / vật nuôi) ở nhóm cây và giống. Diệu không chọn: giống cây sẽ có nhiều cột vô nghĩa với vật nuôi, và mọi chỗ đọc danh mục cây phải lọc thêm cờ, quên lọc là lẫn vật nuôi vào chỗ của cây.
   - Danh mục vật nuôi theo ADR 0010: không có `htx_id`, Admin sửa, HTX chỉ xem, ẩn thay cho xóa.
2. **Quy trình** (`process`) thuộc đúng một: cây trồng (`crop_id`, giống cây tùy chọn) hoặc vật nuôi (`livestock_id`, giống vật nuôi tùy chọn). CHECK trong DB giữ luật này. Trình soạn bước giữ nguyên.
3. **Kế hoạch có loại** `plan.kind`: `crop` | `livestock`.
   - Kế hoạch vật nuôi có `livestock_id`, `livestock_breed_id`, `head_count`; mỗi thành viên nhập số con (`plan_member.head_count`), không giới hạn.
   - Kế hoạch vật nuôi ghi tên vật nuôi, tên giống vào hai cột có sẵn `crop_name`, `variety_name`. Lý do: mọi chỗ đang hiện tên cây và giống hiện đúng mà không phải sửa. Các chỗ này gồm nhật ký, kho, công việc, QR, báo cáo, dữ liệu Admin.
   - `area_ha` = 0: kế hoạch vật nuôi không chiếm đất, đất còn trống không đổi. `crop_group` để rỗng, nên luật rơm, độ ẩm của lúa và lọc máy theo nhóm cây không áp dụng.
   - CHECK `plan_subject_check` buộc đúng bộ cột theo `kind`.
   - Hồ sơ HTX không khai diện tích chuồng trại. Khi lập kế hoạch, ô số con có dòng gợi ý: tổng `livestock_area_ha` trong hồ sơ của các thành viên đã chọn. Gợi ý chỉ để tham khảo, không chặn.
4. **Xuất chuồng** là đợt sản lượng (`harvest_batch`) của kế hoạch vật nuôi, có thêm số con (`head_count`, bắt buộc với vật nuôi, kiểm ở nghiệp vụ). Không có độ ẩm, diện tích.
5. **Lĩnh vực của loại máy** `machine_type.domain`: `crop` (Trồng trọt) | `livestock` (Chăn nuôi), bắt buộc.
   - Loại máy đã có trước đó là Trồng trọt.
   - Máy Trồng trọt giữ "Mọi cây" hoặc ít nhất một nhóm cây. Máy Chăn nuôi không chọn nhóm cây (CHECK `machine_type_crop_groups_check`).
   - Nhật ký, xuất chuồng của kế hoạch vật nuôi chỉ hiện máy Chăn nuôi. Kế hoạch cây trồng chỉ hiện máy Trồng trọt, lọc theo nhóm cây như cũ.
   - Enum `machineDomain` khai trong `packages/shared/data/shared.json`.

Migration: `20261210072905_livestock`, `20261210074622_livestock_plan`.

## Hệ quả

- Thay quyết định D19 / Q-20 ("chăn nuôi ngoài phạm vi"), lệch với BRD I. Tài liệu BRD cần cập nhật theo.
- Cột `crop_name`, `variety_name`, `crop_id`, `variety_id` của `plan` mang nghĩa "đối tượng sản xuất". Code mới đọc `plan.kind` trước khi dùng `crop_id`, `variety_id`, `crop_group`, `area_ha`.
- Mọi chỗ cộng diện tích kế hoạch (báo cáo, đất còn trống) vẫn đúng vì kế hoạch vật nuôi có diện tích 0. Báo cáo sản lượng cộng theo đơn vị (tấn, kg).
- Bán hàng chỉ có sản phẩm chính cho vật nuôi; rơm vẫn chỉ dành cho lúa.
- Endpoint mới cho vật nuôi theo ADR 0010 (danh mục) hoặc luật `htx_id` (kế hoạch, nhật ký) và có test "HTX khác không đọc/ghi được".
- Seed (`internal/seed`) có danh mục vật nuôi mẫu và loại máy Chăn nuôi mẫu.
