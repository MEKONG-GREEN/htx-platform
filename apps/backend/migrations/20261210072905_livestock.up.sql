-- Vật nuôi trong danh mục (Diệu chốt 10/12, thay D19 / Q-20 "chăn nuôi ngoài phạm vi"): bảng riêng, chỉ 2 cấp
-- Vật nuôi → Giống, không có nhóm. Giống chỉ có thời gian nuôi (ngày) và đơn vị xuất chuồng (tấn hoặc kg); không có
-- hệ số rơm, không có mùa vụ phù hợp.
CREATE TABLE "livestock" (
    "id" UUID NOT NULL,
    "name" TEXT NOT NULL,
    "hidden" BOOLEAN NOT NULL DEFAULT false,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updated_by" UUID NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT "livestock_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "livestock_name_check" CHECK (btrim("name") <> ''),
    CONSTRAINT "livestock_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "livestock_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
-- Tên vật nuôi so không phân biệt hoa thường, bỏ khoảng trắng (như tên cây).
CREATE UNIQUE INDEX "livestock_name_key" ON "livestock"(lower(regexp_replace("name", '\s', '', 'g')));

CREATE TABLE "livestock_breed" (
    "id" UUID NOT NULL,
    "livestock_id" UUID NOT NULL,
    "name" TEXT NOT NULL,
    "raising_days_min" INTEGER,
    "raising_days_max" INTEGER,
    "yield_unit" TEXT NOT NULL,
    "hidden" BOOLEAN NOT NULL DEFAULT false,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updated_by" UUID NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT "livestock_breed_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "livestock_breed_name_check" CHECK (btrim("name") <> ''),
    CONSTRAINT "livestock_breed_yield_unit_check" CHECK ("yield_unit" IN ('ton', 'kg')),
    CONSTRAINT "livestock_breed_raising_check" CHECK (
        ("raising_days_min" IS NULL AND "raising_days_max" IS NULL)
        OR ("raising_days_min" > 0 AND "raising_days_max" >= "raising_days_min")
    ),
    CONSTRAINT "livestock_breed_livestock_id_fkey" FOREIGN KEY ("livestock_id") REFERENCES "livestock"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "livestock_breed_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "livestock_breed_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
-- Không trùng tên giống trong cùng vật nuôi ("Lai Sind" trùng "LaiSind").
CREATE UNIQUE INDEX "livestock_breed_livestock_name_key" ON "livestock_breed"("livestock_id", lower(regexp_replace("name", '\s', '', 'g')));

-- Lĩnh vực của loại máy: Trồng trọt (crop) hoặc Chăn nuôi (livestock). Loại máy đã có là Trồng trọt. Máy Trồng trọt
-- giữ "Mọi cây" hoặc ít nhất một nhóm cây; máy Chăn nuôi không chọn nhóm cây.
ALTER TABLE "machine_type"
    ADD COLUMN "domain" TEXT NOT NULL DEFAULT 'crop',
    ADD CONSTRAINT "machine_type_domain_check" CHECK ("domain" IN ('crop', 'livestock'));
ALTER TABLE "machine_type" DROP CONSTRAINT "machine_type_crop_groups_check";
ALTER TABLE "machine_type" ADD CONSTRAINT "machine_type_crop_groups_check" CHECK (
    ("domain" = 'crop' AND ("all_crops" OR cardinality("crop_groups") > 0))
    OR ("domain" = 'livestock' AND NOT "all_crops" AND cardinality("crop_groups") = 0)
);

-- Quy trình thuộc đúng một: cây trồng (giống cây tùy chọn) hoặc vật nuôi (giống vật nuôi tùy chọn).
ALTER TABLE "process"
    ADD COLUMN "livestock_id" UUID,
    ADD COLUMN "livestock_breed_id" UUID,
    ALTER COLUMN "crop_id" DROP NOT NULL,
    ADD CONSTRAINT "process_subject_check" CHECK (("crop_id" IS NULL) <> ("livestock_id" IS NULL)),
    ADD CONSTRAINT "process_variety_check" CHECK ("variety_id" IS NULL OR "crop_id" IS NOT NULL),
    ADD CONSTRAINT "process_livestock_breed_check" CHECK ("livestock_breed_id" IS NULL OR "livestock_id" IS NOT NULL),
    ADD CONSTRAINT "process_livestock_id_fkey" FOREIGN KEY ("livestock_id") REFERENCES "livestock"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    ADD CONSTRAINT "process_livestock_breed_id_fkey" FOREIGN KEY ("livestock_breed_id") REFERENCES "livestock_breed"("id") ON DELETE RESTRICT ON UPDATE CASCADE;
CREATE INDEX "process_livestock_id_idx" ON "process"("livestock_id");
