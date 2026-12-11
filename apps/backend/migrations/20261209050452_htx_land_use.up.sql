-- Diện tích sản xuất theo cây trồng (KhaiBaoHTX, quyết định 09/12 thay Q-07): mỗi phiên bản diện tích của HTX có
-- các dòng theo cây trong danh mục cây trồng (FN-02); tổng diện tích của phiên bản (total_area_ha) là tổng các dòng.
-- Phiên bản cũ chỉ có tổng, không có dòng nào.
CREATE TABLE "htx_land_use" (
    "version_id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "crop_id" UUID NOT NULL,
    "area_ha" NUMERIC(12, 3) NOT NULL,

    CONSTRAINT "htx_land_use_pkey" PRIMARY KEY ("version_id", "crop_id"),
    CONSTRAINT "htx_land_use_version_id_fkey" FOREIGN KEY ("version_id") REFERENCES "htx_land_version"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "htx_land_use_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "htx_land_use_crop_id_fkey" FOREIGN KEY ("crop_id") REFERENCES "crop"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "htx_land_use_area_ha_check" CHECK ("area_ha" > 0)
);
CREATE INDEX "htx_land_use_htx_id_idx" ON "htx_land_use"("htx_id");
