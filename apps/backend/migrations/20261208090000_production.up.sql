-- G4: kế hoạch sản xuất, nhật ký sản xuất, sản lượng thu hoạch (BRD v1.8 FN-14, FN-15, FN-16; kế hoạch G4 và
-- câu G4-01..14 Diệu duyệt 08/12/2026). Mọi bảng nghiệp vụ có htx_id; truy vấn luôn lọc theo HTX.

-- FN-14 B2 (G4-03): khung vụ của HTX chọn ở Bước 1 trong khung chuẩn Admin; dùng chung cho các kế hoạch của vụ.
CREATE TABLE "htx_season" (
    "htx_id" UUID NOT NULL,
    "season_id" UUID NOT NULL,
    "starts_on" DATE NOT NULL,
    "ends_on" DATE NOT NULL,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,
    "updated_by" UUID NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "htx_season_pkey" PRIMARY KEY ("htx_id", "season_id"),
    CONSTRAINT "htx_season_dates_check" CHECK ("ends_on" > "starts_on"),
    CONSTRAINT "htx_season_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "htx_season_season_id_fkey" FOREIGN KEY ("season_id") REFERENCES "season"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "htx_season_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "htx_season_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

-- FN-14 BR-01..07: một kế hoạch = 1 cây + 1 giống + 1 bản quy trình + danh sách thửa. Loại mùa, năm sản xuất, tên
-- cây, giống, loại đất, mã quy trình, đơn vị sản lượng, nhóm cây, kiểu thu hoạch chụp lại lúc lưu (BR-04) để Admin
-- đổi danh mục không đổi kế hoạch cũ.
-- occupied_from/to là khoảng chiếm đất: lịch gieo trồng, riêng mùa "Cả năm" là cả khung vụ (BR-02).
CREATE TABLE "plan" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "season_id" UUID NOT NULL,
    "season_kind" TEXT NOT NULL,
    "season_year" INTEGER NOT NULL,
    "crop_id" UUID NOT NULL,
    "crop_name" TEXT NOT NULL,
    "crop_group" TEXT NOT NULL,
    "variety_id" UUID NOT NULL,
    "variety_name" TEXT NOT NULL,
    "yield_unit" TEXT NOT NULL,
    "harvest_mode" TEXT NOT NULL,
    "process_id" UUID NOT NULL,
    "process_version" INTEGER NOT NULL,
    "process_code" TEXT NOT NULL,
    "land_type_id" UUID NOT NULL,
    "land_type_name" TEXT NOT NULL,
    "area_ha" NUMERIC(12, 3) NOT NULL,
    "starts_on" DATE NOT NULL,
    "ends_on" DATE NOT NULL,
    "occupied_from" DATE NOT NULL,
    "occupied_to" DATE NOT NULL,
    "expected_yield" NUMERIC(14, 3) NOT NULL,
    "intercrop" BOOLEAN NOT NULL DEFAULT false,
    "status" TEXT NOT NULL DEFAULT 'draft',
    "land_snapshot" JSONB NOT NULL,
    "copied_from_id" UUID,
    "closed_at" TIMESTAMPTZ(3),
    "closed_by" UUID,
    "skipped_steps" INTEGER,
    "harvest_finished_at" TIMESTAMPTZ(3),
    -- Bấm "Kết thúc thu hoạch" (G4-16): cây thu một lần thu thiếu diện tích vẫn giữ trạng thái đã kết thúc.
    "harvest_finished_manual" BOOLEAN NOT NULL DEFAULT false,
    "adjusted_after_close" BOOLEAN NOT NULL DEFAULT false,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,
    "updated_by" UUID NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "plan_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "plan_area_check" CHECK ("area_ha" > 0),
    CONSTRAINT "plan_dates_check" CHECK ("ends_on" > "starts_on" AND "occupied_to" >= "occupied_from"),
    CONSTRAINT "plan_expected_yield_check" CHECK ("expected_yield" > 0),
    CONSTRAINT "plan_season_kind_check" CHECK ("season_kind" IN ('winter_spring', 'summer_autumn', 'autumn_winter', 'whole_year')),
    CONSTRAINT "plan_status_check" CHECK ("status" IN ('draft', 'in_progress', 'closed')),
    CONSTRAINT "plan_closed_check" CHECK (("status" = 'closed') = ("closed_at" IS NOT NULL)),
    CONSTRAINT "plan_crop_group_check" CHECK ("crop_group" IN ('rice', 'vegetable', 'fruit', 'industrial')),
    CONSTRAINT "plan_yield_unit_check" CHECK ("yield_unit" IN ('ton', 'kg', 'fruit', 'bunch')),
    CONSTRAINT "plan_harvest_mode_check" CHECK ("harvest_mode" IN ('single', 'multiple')),
    CONSTRAINT "plan_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "plan_season_id_fkey" FOREIGN KEY ("season_id") REFERENCES "season"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "plan_crop_id_fkey" FOREIGN KEY ("crop_id") REFERENCES "crop"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "plan_variety_id_fkey" FOREIGN KEY ("variety_id") REFERENCES "variety"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "plan_process_version_fkey" FOREIGN KEY ("process_id", "process_version") REFERENCES "process_version"("process_id", "version") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "plan_land_type_id_fkey" FOREIGN KEY ("land_type_id") REFERENCES "land_type"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "plan_copied_from_id_fkey" FOREIGN KEY ("copied_from_id") REFERENCES "plan"("id") ON DELETE SET NULL ON UPDATE CASCADE,
    CONSTRAINT "plan_closed_by_fkey" FOREIGN KEY ("closed_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "plan_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "plan_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE INDEX "plan_htx_id_season_id_idx" ON "plan"("htx_id", "season_id");
CREATE INDEX "plan_htx_id_land_type_id_idx" ON "plan"("htx_id", "land_type_id", "occupied_from", "occupied_to");

-- FN-14 B3, BR-03 (G4-01): thửa của kế hoạch, diện tích trồng trên thửa (sửa được khi trồng một phần thửa).
CREATE TABLE "plan_parcel" (
    "plan_id" UUID NOT NULL,
    "parcel_id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "area_ha" NUMERIC(12, 3) NOT NULL,

    CONSTRAINT "plan_parcel_pkey" PRIMARY KEY ("plan_id", "parcel_id"),
    CONSTRAINT "plan_parcel_area_check" CHECK ("area_ha" > 0),
    CONSTRAINT "plan_parcel_plan_id_fkey" FOREIGN KEY ("plan_id") REFERENCES "plan"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "plan_parcel_parcel_id_fkey" FOREIGN KEY ("parcel_id") REFERENCES "parcel"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "plan_parcel_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE INDEX "plan_parcel_parcel_id_idx" ON "plan_parcel"("htx_id", "parcel_id");

-- FN-14 BR-05, FN-15: bước nhật ký sinh từ bản quy trình khi lưu kế hoạch; nội dung bước chụp lại từ quy trình.
-- is_harvest: bước cuối của quy trình là bước Thu hoạch (FN-16 BR-02).
CREATE TABLE "diary_step" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "plan_id" UUID NOT NULL,
    "position" INTEGER NOT NULL,
    "stage_name" TEXT NOT NULL,
    "name" TEXT NOT NULL,
    "guide" TEXT NOT NULL,
    "day_offset" INTEGER NOT NULL,
    "due_on" DATE NOT NULL,
    "photo_required" BOOLEAN NOT NULL,
    "machine_type_id" UUID,
    "machine_type_name" TEXT,
    "suggested_materials" JSONB NOT NULL DEFAULT '[]',
    "is_harvest" BOOLEAN NOT NULL DEFAULT false,
    "status" TEXT NOT NULL DEFAULT 'pending',
    "done_on" DATE,
    "area_ha" NUMERIC(12, 3),
    "deviation" BOOLEAN NOT NULL DEFAULT false,
    "note" TEXT,
    "confirmed_by" UUID,
    "confirmed_at" TIMESTAMPTZ(3),
    "adjusted_after_close" BOOLEAN NOT NULL DEFAULT false,
    "updated_by" UUID,
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "diary_step_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "diary_step_status_check" CHECK ("status" IN ('pending', 'confirmed')),
    CONSTRAINT "diary_step_confirmed_check" CHECK (
        ("status" = 'pending' AND "done_on" IS NULL AND "confirmed_at" IS NULL)
        OR ("status" = 'confirmed' AND "done_on" IS NOT NULL AND "confirmed_at" IS NOT NULL)
    ),
    CONSTRAINT "diary_step_area_check" CHECK ("area_ha" IS NULL OR "area_ha" > 0),
    CONSTRAINT "diary_step_deviation_note_check" CHECK (NOT "deviation" OR btrim(COALESCE("note", '')) <> ''),
    CONSTRAINT "diary_step_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "diary_step_plan_id_fkey" FOREIGN KEY ("plan_id") REFERENCES "plan"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "diary_step_machine_type_id_fkey" FOREIGN KEY ("machine_type_id") REFERENCES "machine_type"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "diary_step_confirmed_by_fkey" FOREIGN KEY ("confirmed_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "diary_step_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "diary_step_plan_id_position_key" ON "diary_step"("plan_id", "position");
CREATE INDEX "diary_step_htx_id_due_on_idx" ON "diary_step"("htx_id", "due_on");

-- FN-15 BR-03: vật tư sử dụng chỉ ghi nhận, không liên kết phiếu xuất, không đổi tồn kho.
CREATE TABLE "diary_material" (
    "step_id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "material_id" UUID NOT NULL,
    "material_name" TEXT NOT NULL,
    "unit" TEXT NOT NULL,
    "qty" NUMERIC(14, 3) NOT NULL,

    CONSTRAINT "diary_material_pkey" PRIMARY KEY ("step_id", "material_id"),
    CONSTRAINT "diary_material_qty_check" CHECK ("qty" > 0),
    CONSTRAINT "diary_material_step_id_fkey" FOREIGN KEY ("step_id") REFERENCES "diary_step"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "diary_material_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "diary_material_material_id_fkey" FOREIGN KEY ("material_id") REFERENCES "material"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

-- FN-16: đợt thu hoạch. Xóa đợt (chỉ khi ghi nhầm) là xóa mềm để còn lịch sử.
CREATE TABLE "harvest_batch" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "plan_id" UUID NOT NULL,
    "harvested_on" DATE NOT NULL,
    "area_ha" NUMERIC(12, 3),
    "quantity" NUMERIC(14, 3) NOT NULL,
    "unit" TEXT NOT NULL,
    "moisture_pct" NUMERIC(5, 2),
    "note" TEXT,
    "adjusted_after_close" BOOLEAN NOT NULL DEFAULT false,
    "deleted_at" TIMESTAMPTZ(3),
    "deleted_by" UUID,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,
    "updated_by" UUID NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "harvest_batch_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "harvest_batch_area_check" CHECK ("area_ha" IS NULL OR "area_ha" > 0),
    CONSTRAINT "harvest_batch_quantity_check" CHECK ("quantity" > 0),
    CONSTRAINT "harvest_batch_moisture_check" CHECK ("moisture_pct" IS NULL OR "moisture_pct" BETWEEN 0 AND 100),
    CONSTRAINT "harvest_batch_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "harvest_batch_plan_id_fkey" FOREIGN KEY ("plan_id") REFERENCES "plan"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "harvest_batch_deleted_by_fkey" FOREIGN KEY ("deleted_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "harvest_batch_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "harvest_batch_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE INDEX "harvest_batch_htx_id_plan_id_idx" ON "harvest_batch"("htx_id", "plan_id");

-- FN-15 B4c, BR-04; FN-16 B2 (G4-05): máy móc sử dụng của một bước nhật ký hoặc một đợt thu.
CREATE TABLE "machine_usage" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "diary_step_id" UUID,
    "harvest_batch_id" UUID,
    "machine_type_id" UUID NOT NULL,
    "machine_type_name" TEXT NOT NULL,
    "work_unit" TEXT NOT NULL,
    "machine_count" INTEGER NOT NULL,
    "source" TEXT NOT NULL,
    "workload" NUMERIC(14, 3) NOT NULL,

    CONSTRAINT "machine_usage_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "machine_usage_parent_check" CHECK (("diary_step_id" IS NULL) <> ("harvest_batch_id" IS NULL)),
    CONSTRAINT "machine_usage_count_check" CHECK ("machine_count" > 0),
    CONSTRAINT "machine_usage_workload_check" CHECK ("workload" > 0),
    CONSTRAINT "machine_usage_source_check" CHECK ("source" IN ('own', 'rented', 'staff')),
    CONSTRAINT "machine_usage_work_unit_check" CHECK ("work_unit" IN ('ha', 'machine_hour', 'ton')),
    CONSTRAINT "machine_usage_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "machine_usage_diary_step_id_fkey" FOREIGN KEY ("diary_step_id") REFERENCES "diary_step"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "machine_usage_harvest_batch_id_fkey" FOREIGN KEY ("harvest_batch_id") REFERENCES "harvest_batch"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "machine_usage_machine_type_id_fkey" FOREIGN KEY ("machine_type_id") REFERENCES "machine_type"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE INDEX "machine_usage_diary_step_id_idx" ON "machine_usage"("diary_step_id");
CREATE INDEX "machine_usage_harvest_batch_id_idx" ON "machine_usage"("harvest_batch_id");

-- FN-15 BR-06: ảnh của bước nhật ký (tối đa 5, quyết định 08/12). id do máy tạo; tệp nằm ở kho ảnh S3/MinIO,
-- uploaded_at có giá trị khi tệp đã lên kho. Ảnh khai báo trước khi lên kho vẫn tính cho bước bắt buộc ảnh để
-- xác nhận offline không bị chặn (FN-15 AC-05).
CREATE TABLE "diary_photo" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "step_id" UUID NOT NULL,
    "object_key" TEXT NOT NULL,
    "taken_at" TIMESTAMPTZ(3),
    "lat" NUMERIC(9, 6),
    "lng" NUMERIC(9, 6),
    "uploaded_at" TIMESTAMPTZ(3),
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "diary_photo_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "diary_photo_gps_check" CHECK (
        ("lat" IS NULL AND "lng" IS NULL) OR ("lat" BETWEEN -90 AND 90 AND "lng" BETWEEN -180 AND 180)
    ),
    CONSTRAINT "diary_photo_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "diary_photo_step_id_fkey" FOREIGN KEY ("step_id") REFERENCES "diary_step"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "diary_photo_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "diary_photo_object_key_key" ON "diary_photo"("object_key");
CREATE INDEX "diary_photo_step_id_idx" ON "diary_photo"("step_id");

-- FN-14 BR-06, BR-07 (G4-07): phiếu điều chỉnh sau chốt vụ do Quản lý HTX lập: giá trị cũ – mới và lý do.
CREATE TABLE "plan_adjustment" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "plan_id" UUID NOT NULL,
    "entity" TEXT NOT NULL,
    "entity_id" UUID NOT NULL,
    "before" JSONB,
    "after" JSONB,
    "reason" TEXT NOT NULL,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "plan_adjustment_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "plan_adjustment_reason_check" CHECK (btrim("reason") <> ''),
    CONSTRAINT "plan_adjustment_entity_check" CHECK ("entity" IN ('diary_step', 'harvest_batch')),
    CONSTRAINT "plan_adjustment_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "plan_adjustment_plan_id_fkey" FOREIGN KEY ("plan_id") REFERENCES "plan"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "plan_adjustment_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE INDEX "plan_adjustment_htx_id_plan_id_idx" ON "plan_adjustment"("htx_id", "plan_id");

-- FN-14 luồng phụ "Gửi góp ý quy trình cho Admin" (ChonQuyTrinh); trường chốt 08/12. Màn Admin làm ở G8 (G4-12).
CREATE TABLE "process_feedback" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "process_id" UUID NOT NULL,
    "process_version" INTEGER NOT NULL,
    "content" TEXT NOT NULL,
    "status" TEXT NOT NULL DEFAULT 'new',
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "process_feedback_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "process_feedback_content_check" CHECK (btrim("content") <> ''),
    CONSTRAINT "process_feedback_status_check" CHECK ("status" IN ('new', 'seen')),
    CONSTRAINT "process_feedback_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "process_feedback_process_version_fkey" FOREIGN KEY ("process_id", "process_version") REFERENCES "process_version"("process_id", "version") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "process_feedback_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
