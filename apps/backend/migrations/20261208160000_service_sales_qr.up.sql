-- G6: dịch vụ và lịch máy (BRD v1.8 FN-20), hợp đồng bán và ký hai bên (FN-21), mã QR truy xuất (FN-22), thu gom rơm,
-- phiếu cân và duyệt lô (FN-23). Kế hoạch G6 và câu G6-01..21 Diệu duyệt 08/12/2026. Mọi bảng nghiệp vụ có htx_id;
-- tiền BIGINT (đồng), số lượng NUMERIC. Phiếu không xóa: hủy ghi người, lúc, lý do (CLAUDE.md).

-- FN-20: phiếu dịch vụ. kind: material (Bán vật tư), plow (Thuê máy cày), pump (Thuê máy bơm), harvest (Gặt lúa),
-- custom (loại tự tạo, custom_name). Người nhận là một Cán bộ HTX hoặc một tổ (G6-03; tổ chỉ Đã thu).
-- Bán vật tư tạo phiếu xuất "Bán cho cán bộ" (G6-05): issue_id; công nợ của dịch vụ đó tính ở phiếu xuất.
CREATE TABLE "service_ticket" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "code" TEXT NOT NULL,
    "kind" TEXT NOT NULL,
    "custom_name" TEXT,
    "staff_id" UUID,
    "team_id" UUID,
    "recipient_name" TEXT NOT NULL,
    "work_on" DATE NOT NULL,
    "work_days" NUMERIC(10, 1),
    "machine_type_id" UUID,
    "machine_type_name" TEXT,
    "machine_source" TEXT,
    "material_id" UUID,
    "material_name" TEXT,
    "material_unit" TEXT,
    "qty" NUMERIC(14, 3),
    "unit_price" BIGINT NOT NULL,
    "amount" BIGINT NOT NULL,
    "payment" TEXT NOT NULL,
    "issue_id" UUID,
    "note" TEXT,
    "cancelled_at" TIMESTAMPTZ(3),
    "cancelled_by" UUID,
    "cancel_reason" TEXT,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,
    "updated_by" UUID NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "service_ticket_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "service_ticket_kind_check" CHECK ("kind" IN ('material', 'plow', 'pump', 'harvest', 'custom')),
    CONSTRAINT "service_ticket_custom_check" CHECK (("kind" = 'custom') = ("custom_name" IS NOT NULL AND btrim("custom_name") <> '')),
    CONSTRAINT "service_ticket_recipient_check" CHECK (("staff_id" IS NULL) <> ("team_id" IS NULL)),
    CONSTRAINT "service_ticket_team_paid_check" CHECK ("team_id" IS NULL OR "payment" = 'paid'),
    CONSTRAINT "service_ticket_payment_check" CHECK ("payment" IN ('paid', 'debt')),
    CONSTRAINT "service_ticket_source_check" CHECK ("machine_source" IS NULL OR "machine_source" IN ('own', 'rented')),
    CONSTRAINT "service_ticket_machine_check" CHECK (("machine_type_id" IS NULL) = ("machine_source" IS NULL)),
    CONSTRAINT "service_ticket_material_check" CHECK (
        ("kind" = 'material' AND "material_id" IS NOT NULL AND "qty" > 0 AND "work_days" IS NULL)
        OR ("kind" <> 'material' AND "material_id" IS NULL AND "qty" IS NULL AND "work_days" > 0)
    ),
    CONSTRAINT "service_ticket_money_check" CHECK ("unit_price" >= 0 AND "amount" >= 0),
    CONSTRAINT "service_ticket_cancel_check" CHECK (("cancelled_at" IS NULL) = ("cancel_reason" IS NULL)),
    CONSTRAINT "service_ticket_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "service_ticket_staff_id_fkey" FOREIGN KEY ("staff_id") REFERENCES "staff_profile"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "service_ticket_team_id_fkey" FOREIGN KEY ("team_id") REFERENCES "team"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "service_ticket_machine_type_id_fkey" FOREIGN KEY ("machine_type_id") REFERENCES "machine_type"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "service_ticket_material_id_fkey" FOREIGN KEY ("material_id") REFERENCES "material"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "service_ticket_issue_id_fkey" FOREIGN KEY ("issue_id") REFERENCES "stock_issue"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "service_ticket_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "service_ticket_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "service_ticket_cancelled_by_fkey" FOREIGN KEY ("cancelled_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "service_ticket_htx_id_code_key" ON "service_ticket"("htx_id", "code");
CREATE INDEX "service_ticket_htx_id_work_on_idx" ON "service_ticket"("htx_id", "work_on" DESC);
-- FN-20 BR-02, AC-01, G6-02: máy của HTX (theo loại máy) chỉ một lịch mỗi ngày; máy thuê ngoài không kiểm; hủy thì trả lịch.
CREATE UNIQUE INDEX "service_ticket_machine_day_key" ON "service_ticket"("htx_id", "machine_type_id", "work_on")
    WHERE "machine_source" = 'own' AND "cancelled_at" IS NULL;

-- "Ghi đã thu" cho dịch vụ Ghi nợ (FN-20 BR-03, FN-13 BR-03).
CREATE TABLE "service_payment" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "service_id" UUID NOT NULL,
    "amount" BIGINT NOT NULL,
    "paid_on" DATE NOT NULL,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "service_payment_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "service_payment_amount_check" CHECK ("amount" > 0),
    CONSTRAINT "service_payment_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "service_payment_service_id_fkey" FOREIGN KEY ("service_id") REFERENCES "service_ticket"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "service_payment_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE INDEX "service_payment_htx_id_service_id_idx" ON "service_payment"("htx_id", "service_id");

-- FN-21 BR-05: đơn vị phân phối cũng lưu vào danh bạ đối tác (loại distributor).
ALTER TABLE "partner" DROP CONSTRAINT "partner_kind_check";
ALTER TABLE "partner" ADD CONSTRAINT "partner_kind_check" CHECK ("kind" IN ('supplier', 'buyer', 'distributor'));

-- FN-21: hợp đồng bán. product: main (sản phẩm chính của kế hoạch, giá đ/kg) hoặc straw (rơm cuộn, giá đ/cuộn; G6-10).
-- status: pending (Chờ ký), signed (Đã ký), completed (Hoàn thành), cancelled (Đã hủy). Chữ ký lưu dạng nét vẽ
-- (JSON, tọa độ 0..1), sửa hợp đồng đã ký xóa hai chữ ký (BR-03).
CREATE TABLE "sales_contract" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "code" TEXT NOT NULL,
    "buyer_partner_id" UUID NOT NULL,
    "buyer_name" TEXT NOT NULL,
    "buyer_contact" TEXT,
    "buyer_email" TEXT NOT NULL,
    "distributor_partner_id" UUID,
    "distributor_name" TEXT,
    "plan_id" UUID NOT NULL,
    "product" TEXT NOT NULL,
    "product_name" TEXT NOT NULL,
    "unit" TEXT NOT NULL,
    "qty" NUMERIC(14, 3) NOT NULL,
    "price" BIGINT NOT NULL,
    "amount" BIGINT NOT NULL,
    "deliver_from" DATE NOT NULL,
    "deliver_to" DATE NOT NULL,
    "status" TEXT NOT NULL,
    "seller_signature" JSONB,
    "seller_signer_id" UUID,
    "seller_signer_name" TEXT,
    "seller_signed_at" TIMESTAMPTZ(3),
    "buyer_signature" JSONB,
    "buyer_signer_name" TEXT,
    "buyer_signed_at" TIMESTAMPTZ(3),
    "effective_on" DATE,
    "cancel_requested_at" TIMESTAMPTZ(3),
    "cancel_reason" TEXT,
    "cancelled_at" TIMESTAMPTZ(3),
    "cancelled_by" UUID,
    "completed_at" TIMESTAMPTZ(3),
    "completed_by" UUID,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,
    "updated_by" UUID NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "sales_contract_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "sales_contract_product_check" CHECK ("product" IN ('main', 'straw')),
    CONSTRAINT "sales_contract_status_check" CHECK ("status" IN ('pending', 'signed', 'completed', 'cancelled')),
    CONSTRAINT "sales_contract_qty_check" CHECK ("qty" > 0 AND "price" >= 0 AND "amount" >= 0),
    CONSTRAINT "sales_contract_dates_check" CHECK ("deliver_to" >= "deliver_from"),
    CONSTRAINT "sales_contract_signed_check" CHECK (
        "status" NOT IN ('signed', 'completed') OR ("seller_signed_at" IS NOT NULL AND "buyer_signed_at" IS NOT NULL AND "effective_on" IS NOT NULL)
    ),
    CONSTRAINT "sales_contract_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "sales_contract_buyer_fkey" FOREIGN KEY ("buyer_partner_id") REFERENCES "partner"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "sales_contract_distributor_fkey" FOREIGN KEY ("distributor_partner_id") REFERENCES "partner"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "sales_contract_plan_id_fkey" FOREIGN KEY ("plan_id") REFERENCES "plan"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "sales_contract_seller_signer_id_fkey" FOREIGN KEY ("seller_signer_id") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "sales_contract_cancelled_by_fkey" FOREIGN KEY ("cancelled_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "sales_contract_completed_by_fkey" FOREIGN KEY ("completed_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "sales_contract_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "sales_contract_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "sales_contract_htx_id_code_key" ON "sales_contract"("htx_id", "code");
CREATE INDEX "sales_contract_htx_id_plan_id_idx" ON "sales_contract"("htx_id", "plan_id");

-- Link gửi bên mua qua email (quyết định 08/12: 7 ngày, gửi lại hoặc sửa HĐ thì link cũ hết hạn; OTP 6 số, 5 phút,
-- một lần). purpose: sign (ký), cancel (xác nhận hủy HĐ đã ký, G6-09). Chỉ lưu HMAC của mã link và OTP.
CREATE TABLE "contract_link" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "contract_id" UUID NOT NULL,
    "purpose" TEXT NOT NULL,
    "token_hash" TEXT NOT NULL,
    "expires_at" TIMESTAMPTZ(3) NOT NULL,
    "revoked_at" TIMESTAMPTZ(3),
    "used_at" TIMESTAMPTZ(3),
    "otp_hash" TEXT,
    "otp_expires_at" TIMESTAMPTZ(3),
    "otp_attempts" INTEGER NOT NULL DEFAULT 0,
    "otp_sent_count" INTEGER NOT NULL DEFAULT 0,
    "otp_last_sent_at" TIMESTAMPTZ(3),
    "otp_verified_at" TIMESTAMPTZ(3),
    "created_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "contract_link_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "contract_link_purpose_check" CHECK ("purpose" IN ('sign', 'cancel')),
    CONSTRAINT "contract_link_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "contract_link_contract_id_fkey" FOREIGN KEY ("contract_id") REFERENCES "sales_contract"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "contract_link_token_hash_key" ON "contract_link"("token_hash");
CREATE INDEX "contract_link_contract_id_idx" ON "contract_link"("contract_id");

-- FN-22: mã QR theo hợp đồng. Một hợp đồng một mã đang hiệu lực (BR-01): "Tạo lại QR" ghi revoked_at cho mã cũ.
-- Mã duy nhất toàn hệ thống vì trang công khai /t/<mã> không biết HTX (G6-12).
CREATE TABLE "qr_code" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "contract_id" UUID NOT NULL,
    "code" TEXT NOT NULL,
    "scan_count" BIGINT NOT NULL DEFAULT 0,
    "revoked_at" TIMESTAMPTZ(3),
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "qr_code_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "qr_code_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "qr_code_contract_id_fkey" FOREIGN KEY ("contract_id") REFERENCES "sales_contract"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "qr_code_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "qr_code_code_key" ON "qr_code"("code");
CREATE UNIQUE INDEX "qr_code_active_key" ON "qr_code"("contract_id") WHERE "revoked_at" IS NULL;

-- FN-23: phiếu thu gom rơm theo thửa. status: waiting_weigh (Chờ cân), waiting_review (Chờ duyệt), done (Đã xong),
-- ended (Kết thúc – không nhập kho). vehicle: htx (Xe HTX), rented (Thuê ngoài).
CREATE TABLE "collection_ticket" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "code" TEXT NOT NULL,
    "plan_id" UUID NOT NULL,
    "parcel_id" UUID NOT NULL,
    "parcel_name" TEXT NOT NULL,
    "staff_id" UUID NOT NULL,
    "staff_name" TEXT NOT NULL,
    "area_ha" NUMERIC(12, 3) NOT NULL,
    "expected_rolls" INTEGER NOT NULL,
    "appointment_on" DATE NOT NULL,
    "vehicle" TEXT NOT NULL,
    "status" TEXT NOT NULL DEFAULT 'waiting_weigh',
    "received_rolls" INTEGER,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,
    "updated_by" UUID NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "collection_ticket_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "collection_ticket_rolls_check" CHECK ("expected_rolls" > 0 AND ("received_rolls" IS NULL OR "received_rolls" >= 0)),
    CONSTRAINT "collection_ticket_vehicle_check" CHECK ("vehicle" IN ('htx', 'rented')),
    CONSTRAINT "collection_ticket_status_check" CHECK ("status" IN ('waiting_weigh', 'waiting_review', 'done', 'ended')),
    CONSTRAINT "collection_ticket_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "collection_ticket_plan_id_fkey" FOREIGN KEY ("plan_id") REFERENCES "plan"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "collection_ticket_parcel_id_fkey" FOREIGN KEY ("parcel_id") REFERENCES "parcel"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "collection_ticket_staff_id_fkey" FOREIGN KEY ("staff_id") REFERENCES "staff_profile"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "collection_ticket_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "collection_ticket_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "collection_ticket_htx_id_code_key" ON "collection_ticket"("htx_id", "code");

-- 6 bước của phiếu (FN-23 B3): 1 Chuẩn bị máy cuộn, dây buộc; 2 Phơi, đảo rơm (không bắt buộc); 3 Cuộn rơm và bó
-- chặt; 4 Gom cuộn về điểm tập kết; 5 Cân mẫu và kiểm tra (tự Xong khi lô Đạt); 6 Nhập kho (mở khi bước 5 Xong).
CREATE TABLE "collection_step" (
    "ticket_id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "step_no" INTEGER NOT NULL,
    "done_on" DATE NOT NULL,
    "lat" NUMERIC(9, 6),
    "lng" NUMERIC(9, 6),
    "done_by" UUID,
    "done_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "collection_step_pkey" PRIMARY KEY ("ticket_id", "step_no"),
    CONSTRAINT "collection_step_no_check" CHECK ("step_no" BETWEEN 1 AND 6),
    CONSTRAINT "collection_step_gps_check" CHECK (
        ("lat" IS NULL AND "lng" IS NULL) OR ("lat" BETWEEN -90 AND 90 AND "lng" BETWEEN -180 AND 180)
    ),
    CONSTRAINT "collection_step_ticket_id_fkey" FOREIGN KEY ("ticket_id") REFERENCES "collection_ticket"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "collection_step_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "collection_step_done_by_fkey" FOREIGN KEY ("done_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

-- Phiếu cân & lô (FN-23 B4, B5). status: draft (Nháp), waiting_review (Chờ duyệt), passed (Đạt), failed (Không đạt).
-- Thông số kiểm mẫu chụp lại từ byproduct_param hiệu lực lúc lập phiếu (BR-05).
CREATE TABLE "weigh_batch" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "code" TEXT NOT NULL,
    "collection_point" TEXT NOT NULL,
    "total_rolls" INTEGER NOT NULL,
    "min_samples" INTEGER NOT NULL,
    "min_kg" NUMERIC(10, 3) NOT NULL,
    "max_kg" NUMERIC(10, 3) NOT NULL,
    "suggested_rolls" INTEGER[] NOT NULL,
    "status" TEXT NOT NULL DEFAULT 'draft',
    "weighed_on" DATE NOT NULL,
    "weighed_by" UUID NOT NULL,
    "review_note" TEXT,
    "reviewed_by" UUID,
    "reviewed_at" TIMESTAMPTZ(3),
    "created_at" TIMESTAMPTZ(3) NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "weigh_batch_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "weigh_batch_status_check" CHECK ("status" IN ('draft', 'waiting_review', 'passed', 'failed')),
    CONSTRAINT "weigh_batch_rolls_check" CHECK ("total_rolls" > 0 AND "min_samples" > 0),
    CONSTRAINT "weigh_batch_point_check" CHECK (btrim("collection_point") <> ''),
    CONSTRAINT "weigh_batch_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "weigh_batch_weighed_by_fkey" FOREIGN KEY ("weighed_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "weigh_batch_reviewed_by_fkey" FOREIGN KEY ("reviewed_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "weigh_batch_htx_id_code_key" ON "weigh_batch"("htx_id", "code");

CREATE TABLE "weigh_batch_ticket" (
    "batch_id" UUID NOT NULL,
    "ticket_id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,

    CONSTRAINT "weigh_batch_ticket_pkey" PRIMARY KEY ("batch_id", "ticket_id"),
    CONSTRAINT "weigh_batch_ticket_batch_id_fkey" FOREIGN KEY ("batch_id") REFERENCES "weigh_batch"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "weigh_batch_ticket_ticket_id_fkey" FOREIGN KEY ("ticket_id") REFERENCES "collection_ticket"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "weigh_batch_ticket_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE INDEX "weigh_batch_ticket_ticket_id_idx" ON "weigh_batch_ticket"("ticket_id");

-- Cuộn mẫu (B4): số cuộn, khối lượng ±0,1 kg, bó chặt, kết quả; ảnh bắt buộc (photo_key trên kho ảnh).
CREATE TABLE "weigh_sample" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "batch_id" UUID NOT NULL,
    "roll_no" INTEGER NOT NULL,
    "weight_kg" NUMERIC(6, 1) NOT NULL,
    "tight" BOOLEAN NOT NULL,
    "passed" BOOLEAN NOT NULL,
    "photo_key" TEXT NOT NULL,
    "photo_uploaded_at" TIMESTAMPTZ(3),
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "weigh_sample_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "weigh_sample_weight_check" CHECK ("weight_kg" > 0),
    CONSTRAINT "weigh_sample_roll_check" CHECK ("roll_no" > 0),
    CONSTRAINT "weigh_sample_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "weigh_sample_batch_id_fkey" FOREIGN KEY ("batch_id") REFERENCES "weigh_batch"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "weigh_sample_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "weigh_sample_batch_id_roll_no_key" ON "weigh_sample"("batch_id", "roll_no");

-- Ảnh hiện trường khi duyệt lô (B5), tối đa 5 ảnh.
CREATE TABLE "weigh_batch_photo" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "batch_id" UUID NOT NULL,
    "object_key" TEXT NOT NULL,
    "uploaded_at" TIMESTAMPTZ(3),
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "weigh_batch_photo_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "weigh_batch_photo_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "weigh_batch_photo_batch_id_fkey" FOREIGN KEY ("batch_id") REFERENCES "weigh_batch"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "weigh_batch_photo_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

-- Thông báo G6: dịch vụ kèm số tiền (FN-20), hợp đồng chờ ký / đã ký (FN-21), lịch hẹn thu gom và lô chờ duyệt (FN-23).
ALTER TABLE "notification" DROP CONSTRAINT "notification_type_check";
ALTER TABLE "notification" ADD CONSTRAINT "notification_type_check" CHECK ("type" IN ('task_due', 'task_overdue', 'crop_calendar',
    'process_version', 'admin_review', 'link_result', 'service_charge', 'contract_pending', 'contract_signed',
    'collection_appointment', 'weigh_review'));
