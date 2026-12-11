# 0010. Danh mục dùng chung không thuộc HTX nào

- Trạng thái: Chấp nhận
- Ngày: 07/12/2026
- Người quyết định: chủ sản phẩm Mekong Green

## Bối cảnh

BRD v1.8 có 5 danh mục dùng chung do Admin soạn, mọi HTX chọn khi nhập liệu:

- mùa vụ (FN-01)
- cây trồng, giống (FN-02)
- vật tư, loại máy (FN-03)
- phụ phẩm, thông số quy đổi, bảng giá theo tỉnh (FN-04)
- quy trình canh tác có phiên bản (FN-05)

Ma trận quyền (BRD VI.2) ghi: Admin có CRUD; Quản lý HTX và Cán bộ HTX chỉ R, tức chỉ chọn khi nhập.

Luật hiện có của repo ([CLAUDE.md](../../CLAUDE.md), [conventions](../conventions.md)) viết cho dữ liệu nghiệp vụ của HTX:

- mọi truy vấn lọc `htx_id`;
- tham số đầu sau `ctx` của repository là `htxID`;
- route nghiệp vụ đi qua guard 3 lớp với header `X-Htx-Id`.

Danh mục dùng chung không thuộc HTX nào nên không theo được các luật này.

## Quyết định

1. **Bảng danh mục không có `htx_id`.** Mỗi bảng vẫn có trường hệ thống `created_by`, `created_at`, `updated_by`, `updated_at` (BRD Phụ lục A).
   - Không xóa cứng. Ẩn hoặc đóng thay cho xóa (FN-01 BR-03, FN-02 BR-01, FN-03 BR-01, FN-04 BR-02).
   - Mỗi lần tạo hoặc sửa ghi `audit_log`, kèm giá trị cũ và mới, `htx_id` để trống (BRD VII "Khả năng truy vết").
2. **Module `catalog`** (`internal/modules/catalog`) giữ mọi danh mục. Repository của module này là ngoại lệ được phép không nhận `htxID`. Module khác đọc danh mục qua interface `Service` của nó, không truy vấn thẳng bảng.
3. **Hai nhóm route:**
   - `/v1/admin/catalog/...`: đọc và ghi, chỉ cho Admin nền tảng.
     - Guard mới là `access.RequirePlatformAdmin`. Guard đọc `user.is_platform_admin` và trạng thái tài khoản từ DB ở mỗi request, không tin token, giống guard 3 lớp.
     - Admin thấy cả mục đã ẩn hoặc đã đóng.
   - `/v1/catalog/...`: chỉ đọc, cho mọi tài khoản đã đăng nhập. Không cần `X-Htx-Id`, không đi qua guard 3 lớp vì không có dữ liệu HTX.
     - Chỉ trả mục đang dùng: mùa vụ chưa đóng, giống, vật tư, loại máy, phụ phẩm chưa ẩn, quy trình trạng thái Đang dùng với bản mới nhất đã phát hành (FN-05 AC-02, FN-01 AC-02).
4. **Phiên bản:**
   - Quy trình có bản 1, 2, 3… (`process_version`). Bản đã phát hành không sửa, không xóa; sửa là tạo bản N+1 (FN-05 BR-01). Quy trình nháp sửa thẳng trên bản chưa phát hành.
   - Thông số phụ phẩm lưu mỗi lần một dòng mới, kèm thời điểm bắt đầu áp dụng (FN-04 BR-01).
5. **Enum của danh mục** (nhóm cây, loại mùa vụ, nhóm vật tư, khâu canh tác…) khai một lần trong `packages/shared/data/shared.json`, mục `enums`, rồi sinh code cho Go và TypeScript. `api/contract_test.go` kiểm enum trong `openapi.yaml` khớp với tệp này.

## Hệ quả

- Repository của module `catalog` được miễn luật `htxID`. Reviewer kiểm route ghi có `RequirePlatformAdmin`, và route đọc công khai chỉ trả mục đang dùng.
- Mỗi route ghi có test: người dùng HTX (Quản lý, Cán bộ) gọi thì nhận `FORBIDDEN`; tài khoản Admin bị khóa cũng nhận `FORBIDDEN`.
- Danh mục ĐVHC (`adm_unit`) cũng là dữ liệu dùng chung. Dữ liệu do Mekong Green cung cấp và nạp bằng lệnh riêng, không có màn sửa.
