-- G5: hồ sơ Cán bộ HTX, tổ, danh bạ đối tác (BRD v1.8 FN-13) và kho vật tư (FN-17, FN-18, FN-19). Kế hoạch G5 và câu
-- G5-01..20 Diệu duyệt 08/12/2026. Mọi bảng nghiệp vụ có htx_id; truy vấn luôn lọc theo HTX. Số lượng NUMERIC(14, 3),
-- tiền BIGINT (đồng). Phiếu kho không xóa: hủy, sửa ghi dòng đảo vào stock_movement (CLAUDE.md).

-- FN-13: bổ sung hồ sơ Cán bộ HTX. Mã CB-xxxx do server cấp; SĐT duy nhất trong HTX (luồng ngoại lệ "Trùng SĐT").
ALTER TABLE "staff_profile"
    ADD COLUMN "contact_person" TEXT,
    ADD COLUMN "created_by" UUID,
    ADD COLUMN "updated_by" UUID,
    ADD CONSTRAINT "staff_profile_name_check" CHECK (btrim("full_name") <> ''),
    ADD CONSTRAINT "staff_profile_national_id_check" CHECK ("national_id" IS NULL OR "national_id" ~ '^\d{12}$'),
    ADD CONSTRAINT "staff_profile_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    ADD CONSTRAINT "staff_profile_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE;
CREATE UNIQUE INDEX "staff_profile_htx_id_phone_key" ON "staff_profile"("htx_id", "phone") WHERE "phone" IS NOT NULL;

-- FN-13 BR-06, G5-04: thửa phụ trách có lịch sử theo ngày, khoảng [from_on, to_on); to_on NULL là đang phụ trách.
-- Một thửa chỉ một cán bộ đang phụ trách.
CREATE TABLE "parcel_assignment" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "parcel_id" UUID NOT NULL,
    "staff_id" UUID NOT NULL,
    "from_on" DATE NOT NULL,
    "to_on" DATE,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "parcel_assignment_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "parcel_assignment_dates_check" CHECK ("to_on" IS NULL OR "to_on" >= "from_on"),
    CONSTRAINT "parcel_assignment_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "parcel_assignment_parcel_id_fkey" FOREIGN KEY ("parcel_id") REFERENCES "parcel"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "parcel_assignment_staff_id_fkey" FOREIGN KEY ("staff_id") REFERENCES "staff_profile"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "parcel_assignment_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "parcel_assignment_open_key" ON "parcel_assignment"("parcel_id") WHERE "to_on" IS NULL;
CREATE INDEX "parcel_assignment_htx_id_staff_id_idx" ON "parcel_assignment"("htx_id", "staff_id");

-- FN-13 luồng phụ: tổ (tên, tổ trưởng, thành viên là Cán bộ HTX; một cán bộ thuộc nhiều tổ).
CREATE TABLE "team" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "name" TEXT NOT NULL,
    "leader_id" UUID,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,
    "updated_by" UUID NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "team_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "team_name_check" CHECK (btrim("name") <> ''),
    CONSTRAINT "team_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "team_leader_id_fkey" FOREIGN KEY ("leader_id") REFERENCES "staff_profile"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "team_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "team_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "team_htx_id_name_key" ON "team"("htx_id", lower("name"));

CREATE TABLE "team_member" (
    "team_id" UUID NOT NULL,
    "staff_id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,

    CONSTRAINT "team_member_pkey" PRIMARY KEY ("team_id", "staff_id"),
    CONSTRAINT "team_member_team_id_fkey" FOREIGN KEY ("team_id") REFERENCES "team"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "team_member_staff_id_fkey" FOREIGN KEY ("staff_id") REFERENCES "staff_profile"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "team_member_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE INDEX "team_member_htx_id_staff_id_idx" ON "team_member"("htx_id", "staff_id");

-- Danh bạ đối tác của HTX (quyết định 08/12: mã, loại, tên, SĐT, email, địa chỉ). FN-18 B2: nhà cung cấp chọn từ danh
-- bạ hoặc gõ mới rồi lưu vào danh bạ.
CREATE TABLE "partner" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "code" TEXT NOT NULL,
    "kind" TEXT NOT NULL,
    "name" TEXT NOT NULL,
    "phone" TEXT,
    "email" TEXT,
    "address" TEXT,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,
    "updated_by" UUID NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "partner_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "partner_name_check" CHECK (btrim("name") <> ''),
    CONSTRAINT "partner_kind_check" CHECK ("kind" IN ('supplier', 'buyer')),
    CONSTRAINT "partner_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "partner_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "partner_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "partner_htx_id_code_key" ON "partner"("htx_id", "code");
CREATE UNIQUE INDEX "partner_htx_id_kind_name_key" ON "partner"("htx_id", "kind", lower("name"));

-- Số chứng từ theo HTX, loại, năm: CB (không theo năm, year = 0), DT, PN-yyyy-xxxx, PX-yyyy-xxxx, KK-yyyy-xxxx.
CREATE TABLE "doc_counter" (
    "htx_id" UUID NOT NULL,
    "kind" TEXT NOT NULL,
    "year" INTEGER NOT NULL,
    "last" INTEGER NOT NULL,

    CONSTRAINT "doc_counter_pkey" PRIMARY KEY ("htx_id", "kind", "year"),
    CONSTRAINT "doc_counter_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
-- Mã CB đã có (seed) tiếp tục từ số lớn nhất.
INSERT INTO "doc_counter" ("htx_id", "kind", "year", "last")
SELECT "htx_id", 'CB', 0, max(substring("code" FROM '^CB-(\d+)$')::int)
FROM "staff_profile" WHERE "code" ~ '^CB-\d+$' GROUP BY "htx_id";

-- FN-17: một kho mỗi HTX, có tên (quyết định 08/12). Tạo khi mở kho lần đầu với tên "Kho " + tên HTX.
CREATE TABLE "warehouse" (
    "htx_id" UUID NOT NULL,
    "name" TEXT NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "warehouse_pkey" PRIMARY KEY ("htx_id"),
    CONSTRAINT "warehouse_name_check" CHECK (btrim("name") <> ''),
    CONSTRAINT "warehouse_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

-- FN-17 BR-02, G5-15: mức tối thiểu riêng của HTX; không có dòng thì dùng mức của danh mục (material.min_stock).
CREATE TABLE "stock_min_override" (
    "htx_id" UUID NOT NULL,
    "material_id" UUID NOT NULL,
    "min_qty" NUMERIC(14, 3) NOT NULL,
    "updated_by" UUID NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "stock_min_override_pkey" PRIMARY KEY ("htx_id", "material_id"),
    CONSTRAINT "stock_min_override_qty_check" CHECK ("min_qty" >= 0),
    CONSTRAINT "stock_min_override_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "stock_min_override_material_id_fkey" FOREIGN KEY ("material_id") REFERENCES "material"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "stock_min_override_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

-- FN-18: phiếu nhập. id do máy tạo. Nguồn Mua / Mekong Green cấp / Hỗ trợ (BR-02). Hủy không xóa (cancelled_at).
CREATE TABLE "stock_receipt" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "code" TEXT NOT NULL,
    "received_on" DATE NOT NULL,
    "source" TEXT NOT NULL,
    "supplier_id" UUID,
    "supplier_name" TEXT,
    "total" BIGINT NOT NULL,
    "note" TEXT,
    "cancelled_at" TIMESTAMPTZ(3),
    "cancelled_by" UUID,
    "cancel_reason" TEXT,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,
    "updated_by" UUID NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "stock_receipt_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "stock_receipt_source_check" CHECK ("source" IN ('purchase', 'supplied', 'support')),
    CONSTRAINT "stock_receipt_total_check" CHECK ("total" >= 0),
    CONSTRAINT "stock_receipt_cancel_check" CHECK (("cancelled_at" IS NULL) = ("cancel_reason" IS NULL)),
    CONSTRAINT "stock_receipt_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "stock_receipt_supplier_id_fkey" FOREIGN KEY ("supplier_id") REFERENCES "partner"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "stock_receipt_cancelled_by_fkey" FOREIGN KEY ("cancelled_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "stock_receipt_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "stock_receipt_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "stock_receipt_htx_id_code_key" ON "stock_receipt"("htx_id", "code");
CREATE INDEX "stock_receipt_htx_id_received_on_idx" ON "stock_receipt"("htx_id", "received_on");

-- Dòng phiếu nhập (G5-10 nhiều dòng). amount = qty × unit_price làm tròn đồng (BR-01). HSD là tháng (ngày 1, G5-12).
CREATE TABLE "stock_receipt_line" (
    "id" UUID NOT NULL,
    "receipt_id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "position" INTEGER NOT NULL,
    "material_id" UUID NOT NULL,
    "material_name" TEXT NOT NULL,
    "unit" TEXT NOT NULL,
    "qty" NUMERIC(14, 3) NOT NULL,
    "unit_price" BIGINT NOT NULL,
    "amount" BIGINT NOT NULL,
    "lot_no" TEXT,
    "expiry_month" DATE,

    CONSTRAINT "stock_receipt_line_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "stock_receipt_line_qty_check" CHECK ("qty" > 0),
    CONSTRAINT "stock_receipt_line_price_check" CHECK ("unit_price" >= 0 AND "amount" >= 0),
    CONSTRAINT "stock_receipt_line_expiry_check" CHECK ("expiry_month" IS NULL OR extract(day FROM "expiry_month") = 1),
    CONSTRAINT "stock_receipt_line_receipt_id_fkey" FOREIGN KEY ("receipt_id") REFERENCES "stock_receipt"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "stock_receipt_line_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "stock_receipt_line_material_id_fkey" FOREIGN KEY ("material_id") REFERENCES "material"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE INDEX "stock_receipt_line_receipt_id_idx" ON "stock_receipt_line"("receipt_id", "position");

-- G5-13: ảnh hóa đơn (tối đa 5), cùng kho ảnh với nhật ký.
CREATE TABLE "stock_receipt_photo" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "receipt_id" UUID NOT NULL,
    "object_key" TEXT NOT NULL,
    "uploaded_at" TIMESTAMPTZ(3),
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "stock_receipt_photo_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "stock_receipt_photo_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "stock_receipt_photo_receipt_id_fkey" FOREIGN KEY ("receipt_id") REFERENCES "stock_receipt"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "stock_receipt_photo_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "stock_receipt_photo_object_key_key" ON "stock_receipt_photo"("object_key");
CREATE INDEX "stock_receipt_photo_receipt_id_idx" ON "stock_receipt_photo"("receipt_id");

-- FN-19: phiếu xuất. Mục đích: cho kế hoạch (kế hoạch + bước), bán cho Cán bộ HTX (Đã thu / Ghi nợ), khác (lý do).
-- Người nhận là Cán bộ HTX; bán thì người nhận là cán bộ mua. Không tính giá vốn (BR-02); total chỉ với phiếu bán.
CREATE TABLE "stock_issue" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "code" TEXT NOT NULL,
    "issued_on" DATE NOT NULL,
    "purpose" TEXT NOT NULL,
    "plan_id" UUID,
    "plan_name" TEXT,
    "diary_step_id" UUID,
    "step_name" TEXT,
    "staff_id" UUID NOT NULL,
    "staff_name" TEXT NOT NULL,
    "reason" TEXT,
    "payment" TEXT,
    "total" BIGINT,
    "note" TEXT,
    "cancelled_at" TIMESTAMPTZ(3),
    "cancelled_by" UUID,
    "cancel_reason" TEXT,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "stock_issue_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "stock_issue_purpose_check" CHECK (
        ("purpose" = 'plan' AND "plan_id" IS NOT NULL AND "payment" IS NULL AND "total" IS NULL)
        OR ("purpose" = 'sale' AND "plan_id" IS NULL AND "payment" IN ('paid', 'debt') AND "total" >= 0)
        OR ("purpose" = 'other' AND "plan_id" IS NULL AND "payment" IS NULL AND "total" IS NULL AND btrim(COALESCE("reason", '')) <> '')
    ),
    CONSTRAINT "stock_issue_cancel_check" CHECK (("cancelled_at" IS NULL) = ("cancel_reason" IS NULL)),
    CONSTRAINT "stock_issue_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "stock_issue_plan_id_fkey" FOREIGN KEY ("plan_id") REFERENCES "plan"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "stock_issue_diary_step_id_fkey" FOREIGN KEY ("diary_step_id") REFERENCES "diary_step"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "stock_issue_staff_id_fkey" FOREIGN KEY ("staff_id") REFERENCES "staff_profile"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "stock_issue_cancelled_by_fkey" FOREIGN KEY ("cancelled_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "stock_issue_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "stock_issue_htx_id_code_key" ON "stock_issue"("htx_id", "code");
CREATE INDEX "stock_issue_htx_id_issued_on_idx" ON "stock_issue"("htx_id", "issued_on");
CREATE INDEX "stock_issue_htx_id_plan_id_idx" ON "stock_issue"("htx_id", "plan_id");
CREATE INDEX "stock_issue_htx_id_staff_id_idx" ON "stock_issue"("htx_id", "staff_id");

CREATE TABLE "stock_issue_line" (
    "id" UUID NOT NULL,
    "issue_id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "position" INTEGER NOT NULL,
    "material_id" UUID NOT NULL,
    "material_name" TEXT NOT NULL,
    "unit" TEXT NOT NULL,
    "qty" NUMERIC(14, 3) NOT NULL,
    "unit_price" BIGINT,
    "amount" BIGINT,

    CONSTRAINT "stock_issue_line_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "stock_issue_line_qty_check" CHECK ("qty" > 0),
    CONSTRAINT "stock_issue_line_price_check" CHECK (("unit_price" IS NULL) = ("amount" IS NULL) AND COALESCE("unit_price", 0) >= 0),
    CONSTRAINT "stock_issue_line_issue_id_fkey" FOREIGN KEY ("issue_id") REFERENCES "stock_issue"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "stock_issue_line_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "stock_issue_line_material_id_fkey" FOREIGN KEY ("material_id") REFERENCES "material"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE INDEX "stock_issue_line_issue_id_idx" ON "stock_issue_line"("issue_id", "position");

-- FN-13 BR-03, G5-06: "Ghi đã thu" cho phiếu bán Ghi nợ (thu đủ hoặc một phần).
CREATE TABLE "debt_payment" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "issue_id" UUID NOT NULL,
    "amount" BIGINT NOT NULL,
    "paid_on" DATE NOT NULL,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "debt_payment_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "debt_payment_amount_check" CHECK ("amount" > 0),
    CONSTRAINT "debt_payment_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "debt_payment_issue_id_fkey" FOREIGN KEY ("issue_id") REFERENCES "stock_issue"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "debt_payment_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE INDEX "debt_payment_issue_id_idx" ON "debt_payment"("htx_id", "issue_id");

-- FN-17 B2: phiếu kiểm kê Nháp → Đã lưu (BR-06: đã lưu không sửa).
CREATE TABLE "stocktake" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "code" TEXT NOT NULL,
    "counted_on" DATE NOT NULL,
    "status" TEXT NOT NULL DEFAULT 'draft',
    "saved_at" TIMESTAMPTZ(3),
    "saved_by" UUID,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,
    "updated_by" UUID NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "stocktake_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "stocktake_status_check" CHECK ("status" IN ('draft', 'saved')),
    CONSTRAINT "stocktake_saved_check" CHECK (("status" = 'saved') = ("saved_at" IS NOT NULL)),
    CONSTRAINT "stocktake_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "stocktake_saved_by_fkey" FOREIGN KEY ("saved_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "stocktake_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "stocktake_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "stocktake_htx_id_code_key" ON "stocktake"("htx_id", "code");
CREATE INDEX "stocktake_htx_id_counted_on_idx" ON "stocktake"("htx_id", "status", "counted_on");

-- Dòng kiểm kê: tồn hệ thống chụp lúc lưu; lệch = thực tế − hệ thống (BR-03); dòng lệch phải có lý do (AC-02).
CREATE TABLE "stocktake_line" (
    "stocktake_id" UUID NOT NULL,
    "material_id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "material_name" TEXT NOT NULL,
    "unit" TEXT NOT NULL,
    "system_qty" NUMERIC(14, 3) NOT NULL,
    "actual_qty" NUMERIC(14, 3),
    "reason" TEXT,
    "note" TEXT,

    CONSTRAINT "stocktake_line_pkey" PRIMARY KEY ("stocktake_id", "material_id"),
    CONSTRAINT "stocktake_line_actual_check" CHECK ("actual_qty" IS NULL OR "actual_qty" >= 0),
    CONSTRAINT "stocktake_line_reason_check" CHECK ("reason" IS NULL OR "reason" IN ('natural_loss', 'rain_damage', 'miscount', 'other')),
    CONSTRAINT "stocktake_line_stocktake_id_fkey" FOREIGN KEY ("stocktake_id") REFERENCES "stocktake"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "stocktake_line_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "stocktake_line_material_id_fkey" FOREIGN KEY ("material_id") REFERENCES "material"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

-- FN-17 BR-01: sổ biến động kho. Tồn = tổng qty theo vật tư. Nhập +, xuất −, điều chỉnh kiểm kê ±; hủy, sửa phiếu ghi
-- dòng đảo (reverses_id), không xóa, không sửa.
CREATE TABLE "stock_movement" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "material_id" UUID NOT NULL,
    "qty" NUMERIC(14, 3) NOT NULL,
    "kind" TEXT NOT NULL,
    "doc_id" UUID NOT NULL,
    "moved_on" DATE NOT NULL,
    "reverses_id" UUID,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "stock_movement_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "stock_movement_qty_check" CHECK ("qty" <> 0),
    CONSTRAINT "stock_movement_kind_check" CHECK ("kind" IN ('receipt', 'issue', 'adjustment')),
    CONSTRAINT "stock_movement_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "stock_movement_material_id_fkey" FOREIGN KEY ("material_id") REFERENCES "material"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "stock_movement_reverses_id_fkey" FOREIGN KEY ("reverses_id") REFERENCES "stock_movement"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "stock_movement_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE INDEX "stock_movement_htx_id_material_id_idx" ON "stock_movement"("htx_id", "material_id");
CREATE INDEX "stock_movement_doc_id_idx" ON "stock_movement"("htx_id", "doc_id");
CREATE UNIQUE INDEX "stock_movement_reverses_id_key" ON "stock_movement"("reverses_id");
