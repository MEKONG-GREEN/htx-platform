-- Lịch sử số kg mỗi đơn vị của vật tư: đổi số ở danh mục không tính lại báo cáo của nhật ký đã ghi trước đó.
-- kg_per_unit trống: từ lúc đó đơn vị này không còn khai số kg.
CREATE TABLE "material_kg_history" (
    "id" UUID NOT NULL,
    "material_id" UUID NOT NULL,
    "unit" TEXT NOT NULL,
    "kg_per_unit" NUMERIC(14, 3),
    "effective_from" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "material_kg_history_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "material_kg_history_kg_per_unit_check" CHECK ("kg_per_unit" > 0),
    CONSTRAINT "material_kg_history_material_id_fkey" FOREIGN KEY ("material_id") REFERENCES "material"("id") ON DELETE CASCADE ON UPDATE CASCADE
);

CREATE INDEX "material_kg_history_material_id_effective_from_idx" ON "material_kg_history" ("material_id", "effective_from");

-- Số đang khai là mốc đầu; nhật ký ghi trước mốc đầu cũng dùng số này.
INSERT INTO "material_kg_history" ("id", "material_id", "unit", "kg_per_unit", "effective_from")
SELECT gen_random_uuid(), "id", "unit", "kg_per_unit", now() FROM "material" WHERE "kg_per_unit" IS NOT NULL;
