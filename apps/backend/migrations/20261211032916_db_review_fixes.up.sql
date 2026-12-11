-- Rà soát DB 11/12.

-- Danh mục cây kiểm "cây đã dùng ở diện tích HTX" theo crop_id (catalog/crop.go): khóa chính (version_id, crop_id)
-- không phủ crop_id đứng đầu.
CREATE INDEX "htx_land_use_crop_id_idx" ON "htx_land_use"("crop_id");

-- Dòng diện tích theo cây phải cùng HTX với phiên bản diện tích của nó: khóa ngoại kép (version_id, htx_id).
-- Dữ liệu đang có lệch HTX thì migration dừng ở bước thêm khóa ngoại (không tự sửa dữ liệu).
ALTER TABLE "htx_land_version"
    ADD CONSTRAINT "htx_land_version_id_htx_id_key" UNIQUE ("id", "htx_id");
ALTER TABLE "htx_land_use"
    ADD CONSTRAINT "htx_land_use_version_htx_fkey" FOREIGN KEY ("version_id", "htx_id")
        REFERENCES "htx_land_version"("id", "htx_id") ON DELETE RESTRICT ON UPDATE CASCADE;

-- Tách plan_subject_check thành hai ràng buộc theo loại kế hoạch để lỗi chỉ rõ loại nào sai.
-- Cùng plan_kind_check ('crop' | 'livestock'), hai ràng buộc dưới tương đương ràng buộc cũ.
ALTER TABLE "plan"
    DROP CONSTRAINT "plan_subject_check",
    ADD CONSTRAINT "plan_crop_shape_check" CHECK (
        "kind" <> 'crop' OR ("crop_id" IS NOT NULL AND "variety_id" IS NOT NULL AND "area_ha" > 0
            AND "livestock_id" IS NULL AND "livestock_breed_id" IS NULL AND "head_count" IS NULL)
    ),
    ADD CONSTRAINT "plan_livestock_shape_check" CHECK (
        "kind" <> 'livestock' OR ("livestock_id" IS NOT NULL AND "livestock_breed_id" IS NOT NULL
            AND "head_count" > 0 AND "area_ha" = 0 AND "crop_group" = ''
            AND "crop_id" IS NULL AND "variety_id" IS NULL AND "yield_unit" IN ('ton', 'kg'))
    );
