-- Danh mục dùng chung do Admin soạn (BRD v1.8 FN-01..FN-05, ADR 0010): không có htx_id, không xóa cứng (ẩn/đóng).
-- Giá trị enum khai trong packages/shared/data/shared.json (mục enums); cột kiểu TEXT kèm CHECK để thêm giá trị
-- chỉ cần một migration đổi CHECK. Mọi bảng có trường hệ thống created_by/at, updated_by/at (BRD Phụ lục A).

-- Đơn vị hành chính sau sắp xếp 2025 (FN-06 BR-07): Mekong Green cung cấp, nạp bằng lệnh riêng, không có màn sửa.
CREATE TABLE "adm_unit" (
    "code" TEXT NOT NULL,
    "name" TEXT NOT NULL,
    "level" TEXT NOT NULL,
    "parent_code" TEXT,
    "effective_from" DATE NOT NULL,
    "expired_on" DATE,
    "replaced_by" TEXT,
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "adm_unit_pkey" PRIMARY KEY ("code"),
    CONSTRAINT "adm_unit_level_check" CHECK ("level" IN ('province', 'commune')),
    CONSTRAINT "adm_unit_parent_check" CHECK (("level" = 'province') = ("parent_code" IS NULL)),
    CONSTRAINT "adm_unit_parent_code_fkey" FOREIGN KEY ("parent_code") REFERENCES "adm_unit"("code") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE INDEX "adm_unit_parent_code_idx" ON "adm_unit"("parent_code");

-- FN-01: mùa vụ. year là năm bắt đầu của năm sản xuất (2026 = "2026 – 2027"); mỗi năm 3 mùa theo năm và 1 mùa
-- "Cả năm" (BR-01). 3 mùa theo năm không chồng ngày nhau kiểm trong service (cùng transaction, khóa theo năm).
-- closed_at: đã đóng, HTX không lập kế hoạch mới cho mùa này (BR-03).
CREATE TABLE "season" (
    "id" UUID NOT NULL,
    "year" INTEGER NOT NULL,
    "kind" TEXT NOT NULL,
    "starts_on" DATE NOT NULL,
    "ends_on" DATE NOT NULL,
    "closed_at" TIMESTAMPTZ(3),
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updated_by" UUID NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT "season_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "season_kind_check" CHECK ("kind" IN ('winter_spring', 'summer_autumn', 'autumn_winter', 'whole_year')),
    CONSTRAINT "season_year_check" CHECK ("year" BETWEEN 2000 AND 2100),
    CONSTRAINT "season_dates_check" CHECK ("ends_on" > "starts_on"),
    CONSTRAINT "season_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "season_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "season_year_kind_key" ON "season"("year", "kind");

-- FN-02: cây trồng theo nhóm (Lúa, Hoa màu, Cây ăn trái, Cây công nghiệp) và giống.
CREATE TABLE "crop" (
    "id" UUID NOT NULL,
    "name" TEXT NOT NULL,
    "crop_group" TEXT NOT NULL,
    "hidden" BOOLEAN NOT NULL DEFAULT false,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updated_by" UUID NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT "crop_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "crop_name_check" CHECK (btrim("name") <> ''),
    CONSTRAINT "crop_group_check" CHECK ("crop_group" IN ('rice', 'vegetable', 'fruit', 'industrial')),
    CONSTRAINT "crop_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "crop_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
-- Tên cây so không phân biệt hoa thường, bỏ khoảng trắng.
CREATE UNIQUE INDEX "crop_name_key" ON "crop"(lower(regexp_replace("name", '\s', '', 'g')));

-- Giống: sinh trưởng cho phép khoảng (min–max ngày); đơn vị sản lượng và kiểu thu hoạch quyết định màn ghi sản lượng
-- (BR-02); hệ số rơm tấn/ha chỉ với lúa (BR-03, kiểm trong service vì phụ thuộc nhóm cây).
CREATE TABLE "variety" (
    "id" UUID NOT NULL,
    "crop_id" UUID NOT NULL,
    "name" TEXT NOT NULL,
    "lifecycle" TEXT NOT NULL,
    "growth_days_min" INTEGER,
    "growth_days_max" INTEGER,
    "season_kinds" TEXT[] NOT NULL DEFAULT '{}',
    "yield_unit" TEXT NOT NULL,
    "harvest_mode" TEXT NOT NULL,
    "straw_t_per_ha" NUMERIC(8, 3),
    "hidden" BOOLEAN NOT NULL DEFAULT false,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updated_by" UUID NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT "variety_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "variety_name_check" CHECK (btrim("name") <> ''),
    CONSTRAINT "variety_lifecycle_check" CHECK ("lifecycle" IN ('short', 'perennial')),
    CONSTRAINT "variety_yield_unit_check" CHECK ("yield_unit" IN ('ton', 'kg', 'fruit', 'bunch')),
    CONSTRAINT "variety_harvest_mode_check" CHECK ("harvest_mode" IN ('single', 'multiple')),
    CONSTRAINT "variety_season_kinds_check" CHECK ("season_kinds" <@ ARRAY['winter_spring', 'summer_autumn', 'autumn_winter', 'whole_year']::TEXT[]),
    CONSTRAINT "variety_growth_check" CHECK (
        ("growth_days_min" IS NULL AND "growth_days_max" IS NULL)
        OR ("growth_days_min" > 0 AND "growth_days_max" >= "growth_days_min")
    ),
    CONSTRAINT "variety_straw_check" CHECK ("straw_t_per_ha" IS NULL OR "straw_t_per_ha" > 0),
    CONSTRAINT "variety_crop_id_fkey" FOREIGN KEY ("crop_id") REFERENCES "crop"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "variety_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "variety_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
-- FN-02 AC-01: không trùng tên giống trong cùng cây ("OM 18" trùng "OM18").
CREATE UNIQUE INDEX "variety_crop_name_key" ON "variety"("crop_id", lower(regexp_replace("name", '\s', '', 'g')));

-- FN-03: vật tư dùng chung cho kho mọi HTX. Giá tham khảo: số nguyên đồng.
CREATE TABLE "material" (
    "id" UUID NOT NULL,
    "name" TEXT NOT NULL,
    "material_group" TEXT NOT NULL,
    "unit" TEXT NOT NULL,
    "reference_price" BIGINT,
    "min_stock" NUMERIC(14, 3),
    "hidden" BOOLEAN NOT NULL DEFAULT false,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updated_by" UUID NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT "material_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "material_name_check" CHECK (btrim("name") <> ''),
    CONSTRAINT "material_unit_check" CHECK (btrim("unit") <> ''),
    CONSTRAINT "material_group_check" CHECK ("material_group" IN ('fertilizer', 'pesticide', 'seed', 'fuel', 'collection')),
    CONSTRAINT "material_price_check" CHECK ("reference_price" IS NULL OR "reference_price" >= 0),
    CONSTRAINT "material_min_stock_check" CHECK ("min_stock" IS NULL OR "min_stock" >= 0),
    CONSTRAINT "material_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "material_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

-- FN-03: loại máy. all_crops = "Mọi cây"; ngược lại crop_groups có ít nhất một nhóm.
CREATE TABLE "machine_type" (
    "id" UUID NOT NULL,
    "name" TEXT NOT NULL,
    "farming_stage" TEXT NOT NULL,
    "all_crops" BOOLEAN NOT NULL DEFAULT false,
    "crop_groups" TEXT[] NOT NULL DEFAULT '{}',
    "work_unit" TEXT NOT NULL,
    "hidden" BOOLEAN NOT NULL DEFAULT false,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updated_by" UUID NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT "machine_type_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "machine_type_name_check" CHECK (btrim("name") <> ''),
    CONSTRAINT "machine_type_stage_check" CHECK ("farming_stage" IN ('land_prep', 'planting', 'care_spraying', 'irrigation', 'harvest', 'post_harvest')),
    CONSTRAINT "machine_type_work_unit_check" CHECK ("work_unit" IN ('ha', 'machine_hour', 'ton')),
    CONSTRAINT "machine_type_crop_groups_check" CHECK (
        "crop_groups" <@ ARRAY['rice', 'vegetable', 'fruit', 'industrial']::TEXT[]
        AND ("all_crops" OR cardinality("crop_groups") > 0)
    ),
    CONSTRAINT "machine_type_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "machine_type_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

-- FN-04: loại phụ phẩm thu gom.
CREATE TABLE "byproduct" (
    "id" UUID NOT NULL,
    "name" TEXT NOT NULL,
    "source_group" TEXT NOT NULL,
    "unit" TEXT NOT NULL,
    "hidden" BOOLEAN NOT NULL DEFAULT false,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updated_by" UUID NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT "byproduct_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "byproduct_name_check" CHECK (btrim("name") <> ''),
    CONSTRAINT "byproduct_source_group_check" CHECK (btrim("source_group") <> ''),
    CONSTRAINT "byproduct_unit_check" CHECK (btrim("unit") <> ''),
    CONSTRAINT "byproduct_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "byproduct_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "byproduct_name_key" ON "byproduct"(lower(regexp_replace("name", '\s', '', 'g')));

-- FN-04 BR-01: thông số kiểm mẫu có lịch sử, mỗi lần lưu một dòng; phiếu cân dùng dòng mới nhất có
-- effective_from <= thời điểm lập phiếu. Dòng đã lưu không sửa.
CREATE TABLE "byproduct_param" (
    "id" UUID NOT NULL,
    "byproduct_id" UUID NOT NULL,
    "unit_weight_min_kg" NUMERIC(10, 3) NOT NULL,
    "unit_weight_max_kg" NUMERIC(10, 3) NOT NULL,
    "avg_kg_per_unit" NUMERIC(10, 3),
    "equivalence_pct" NUMERIC(6, 2),
    "min_samples" INTEGER,
    "effective_from" TIMESTAMPTZ(3) NOT NULL,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT "byproduct_param_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "byproduct_param_weight_check" CHECK ("unit_weight_min_kg" > 0 AND "unit_weight_max_kg" > "unit_weight_min_kg"),
    CONSTRAINT "byproduct_param_avg_check" CHECK ("avg_kg_per_unit" IS NULL OR "avg_kg_per_unit" > 0),
    CONSTRAINT "byproduct_param_pct_check" CHECK ("equivalence_pct" IS NULL OR "equivalence_pct" BETWEEN 0 AND 100),
    CONSTRAINT "byproduct_param_samples_check" CHECK ("min_samples" IS NULL OR "min_samples" > 0),
    CONSTRAINT "byproduct_param_byproduct_id_fkey" FOREIGN KEY ("byproduct_id") REFERENCES "byproduct"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "byproduct_param_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE INDEX "byproduct_param_byproduct_id_effective_from_idx" ON "byproduct_param"("byproduct_id", "effective_from" DESC);

-- FN-04 luồng phụ, FN-24: bảng giá phụ phẩm theo tỉnh, điểm giao, ngày áp dụng. Giá: số nguyên đồng mỗi đơn vị
-- thu gom. Mỗi lần đổi giá là một dòng mới (giá có ngày áp dụng trong tương lai là "Sắp áp dụng").
CREATE TABLE "byproduct_price" (
    "id" UUID NOT NULL,
    "byproduct_id" UUID NOT NULL,
    "province_code" TEXT NOT NULL,
    "delivery_point" TEXT NOT NULL,
    "price" BIGINT NOT NULL,
    "effective_on" DATE NOT NULL,
    "market_min" BIGINT,
    "market_max" BIGINT,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT "byproduct_price_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "byproduct_price_delivery_point_check" CHECK ("delivery_point" IN ('field', 'collection_point', 'htx_warehouse')),
    CONSTRAINT "byproduct_price_price_check" CHECK ("price" >= 0),
    CONSTRAINT "byproduct_price_market_check" CHECK (
        ("market_min" IS NULL OR "market_min" >= 0)
        AND ("market_max" IS NULL OR "market_max" >= 0)
        AND ("market_min" IS NULL OR "market_max" IS NULL OR "market_max" >= "market_min")
    ),
    CONSTRAINT "byproduct_price_byproduct_id_fkey" FOREIGN KEY ("byproduct_id") REFERENCES "byproduct"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "byproduct_price_province_code_fkey" FOREIGN KEY ("province_code") REFERENCES "adm_unit"("code") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "byproduct_price_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "byproduct_price_key" ON "byproduct_price"("byproduct_id", "province_code", "delivery_point", "effective_on");

-- FN-05: quy trình canh tác cho một cây, có thể cho một giống. status: draft (Nháp), active (Đang dùng, HTX thấy),
-- closed (Đã đóng).
CREATE TABLE "process" (
    "id" UUID NOT NULL,
    "code" TEXT NOT NULL,
    "crop_id" UUID NOT NULL,
    "variety_id" UUID,
    "status" TEXT NOT NULL,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updated_by" UUID NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT "process_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "process_code_check" CHECK (btrim("code") <> ''),
    CONSTRAINT "process_status_check" CHECK ("status" IN ('draft', 'active', 'closed')),
    CONSTRAINT "process_crop_id_fkey" FOREIGN KEY ("crop_id") REFERENCES "crop"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "process_variety_id_fkey" FOREIGN KEY ("variety_id") REFERENCES "variety"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "process_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "process_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "process_code_key" ON "process"(upper("code"));

-- Bản của quy trình (BR-01). published_at có giá trị là bản đã phát hành: không sửa, không xóa (trigger dưới);
-- sửa là tạo bản N+1. Mỗi quy trình có tối đa một bản chưa phát hành (bản nháp).
CREATE TABLE "process_version" (
    "id" UUID NOT NULL,
    "process_id" UUID NOT NULL,
    "version" INTEGER NOT NULL,
    "published_at" TIMESTAMPTZ(3),
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT "process_version_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "process_version_version_check" CHECK ("version" > 0),
    CONSTRAINT "process_version_process_id_fkey" FOREIGN KEY ("process_id") REFERENCES "process"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "process_version_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "process_version_process_id_version_key" ON "process_version"("process_id", "version");
CREATE UNIQUE INDEX "process_version_one_draft_key" ON "process_version"("process_id") WHERE "published_at" IS NULL;

CREATE TABLE "process_stage" (
    "id" UUID NOT NULL,
    "version_id" UUID NOT NULL,
    "position" INTEGER NOT NULL,
    "name" TEXT NOT NULL,

    CONSTRAINT "process_stage_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "process_stage_name_check" CHECK (btrim("name") <> ''),
    CONSTRAINT "process_stage_version_id_fkey" FOREIGN KEY ("version_id") REFERENCES "process_version"("id") ON DELETE CASCADE ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "process_stage_version_id_position_key" ON "process_stage"("version_id", "position");

-- Bước: làm vào ngày thứ (số nguyên >= 0, tính từ ngày bắt đầu kế hoạch, BR-04); hướng dẫn bắt buộc.
CREATE TABLE "process_step" (
    "id" UUID NOT NULL,
    "version_id" UUID NOT NULL,
    "stage_id" UUID NOT NULL,
    "position" INTEGER NOT NULL,
    "name" TEXT NOT NULL,
    "day_offset" INTEGER NOT NULL,
    "machine_type_id" UUID,
    "photo_required" BOOLEAN NOT NULL DEFAULT false,
    "guide" TEXT NOT NULL,

    CONSTRAINT "process_step_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "process_step_name_check" CHECK (btrim("name") <> ''),
    CONSTRAINT "process_step_guide_check" CHECK (btrim("guide") <> ''),
    CONSTRAINT "process_step_day_offset_check" CHECK ("day_offset" >= 0),
    CONSTRAINT "process_step_version_id_fkey" FOREIGN KEY ("version_id") REFERENCES "process_version"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "process_step_stage_id_fkey" FOREIGN KEY ("stage_id") REFERENCES "process_stage"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "process_step_machine_type_id_fkey" FOREIGN KEY ("machine_type_id") REFERENCES "machine_type"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "process_step_version_id_position_key" ON "process_step"("version_id", "position");

-- Vật tư gợi ý của bước: định mức lượng/ha (BR-02).
CREATE TABLE "process_step_material" (
    "step_id" UUID NOT NULL,
    "material_id" UUID NOT NULL,
    "qty_per_ha" NUMERIC(14, 3) NOT NULL,

    CONSTRAINT "process_step_material_pkey" PRIMARY KEY ("step_id", "material_id"),
    CONSTRAINT "process_step_material_qty_check" CHECK ("qty_per_ha" > 0),
    CONSTRAINT "process_step_material_step_id_fkey" FOREIGN KEY ("step_id") REFERENCES "process_step"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "process_step_material_material_id_fkey" FOREIGN KEY ("material_id") REFERENCES "material"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

-- Không sửa bản quy trình đã phát hành (CLAUDE.md, FN-05 BR-01): chặn ở DB cho cả bản và nội dung của bản.
CREATE FUNCTION "process_version_published_guard"() RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    v_id UUID;
BEGIN
    IF TG_TABLE_NAME = 'process_version' THEN
        IF OLD."published_at" IS NOT NULL THEN
            RAISE EXCEPTION 'process_version % đã phát hành, không sửa được', OLD."id" USING ERRCODE = 'check_violation';
        END IF;
        RETURN CASE WHEN TG_OP = 'DELETE' THEN OLD ELSE NEW END;
    END IF;
    IF TG_TABLE_NAME = 'process_step_material' THEN
        SELECT s."version_id" INTO v_id FROM "process_step" s
        WHERE s."id" = CASE WHEN TG_OP = 'DELETE' THEN OLD."step_id" ELSE NEW."step_id" END;
    ELSE
        v_id := CASE WHEN TG_OP = 'DELETE' THEN OLD."version_id" ELSE NEW."version_id" END;
    END IF;
    IF EXISTS (SELECT 1 FROM "process_version" v WHERE v."id" = v_id AND v."published_at" IS NOT NULL) THEN
        RAISE EXCEPTION 'process_version % đã phát hành, không sửa được', v_id USING ERRCODE = 'check_violation';
    END IF;
    RETURN CASE WHEN TG_OP = 'DELETE' THEN OLD ELSE NEW END;
END;
$$;

CREATE TRIGGER "process_version_published_guard" BEFORE UPDATE OR DELETE ON "process_version"
    FOR EACH ROW EXECUTE FUNCTION "process_version_published_guard"();
CREATE TRIGGER "process_stage_published_guard" BEFORE INSERT OR UPDATE OR DELETE ON "process_stage"
    FOR EACH ROW EXECUTE FUNCTION "process_version_published_guard"();
CREATE TRIGGER "process_step_published_guard" BEFORE INSERT OR UPDATE OR DELETE ON "process_step"
    FOR EACH ROW EXECUTE FUNCTION "process_version_published_guard"();
CREATE TRIGGER "process_step_material_published_guard" BEFORE INSERT OR UPDATE OR DELETE ON "process_step_material"
    FOR EACH ROW EXECUTE FUNCTION "process_version_published_guard"();
