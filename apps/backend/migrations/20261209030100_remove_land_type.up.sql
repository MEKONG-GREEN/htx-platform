-- Bỏ "Loại đất" khỏi hệ thống (thay Q-07, G4-02): HTX chỉ khai một tổng diện tích canh tác; thửa và kế hoạch
-- không còn loại đất; "đất còn trống" (BR-02) tính trên tổng diện tích.

-- Tổng diện tích của mỗi phiên bản = cộng diện tích các loại đã khai (phiên bản không có dòng nào là 0).
ALTER TABLE "htx_land_version" ADD COLUMN "total_area_ha" NUMERIC(12, 3);
UPDATE "htx_land_version" v
SET "total_area_ha" = COALESCE((SELECT sum(a."area_ha") FROM "htx_land_area" a WHERE a."version_id" = v."id"), 0);
ALTER TABLE "htx_land_version" ALTER COLUMN "total_area_ha" SET NOT NULL;
ALTER TABLE "htx_land_version" ADD CONSTRAINT "htx_land_version_total_area_check" CHECK ("total_area_ha" >= 0);

DROP TABLE "htx_land_area";

ALTER TABLE "parcel" DROP COLUMN "land_type_id";

-- Kế hoạch: bỏ loại đất (index plan_htx_id_land_type_id_idx bị xóa theo cột); land_snapshot cũ giữ nguyên.
ALTER TABLE "plan" DROP COLUMN "land_type_id", DROP COLUMN "land_type_name";
CREATE INDEX "plan_htx_id_occupied_idx" ON "plan"("htx_id", "occupied_from", "occupied_to");

DROP TABLE "land_type";
