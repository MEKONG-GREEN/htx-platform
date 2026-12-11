-- G3: hồ sơ HTX, điều khoản, diện tích theo loại đất, thửa, thông báo, bộ đệm thời tiết, vai trò "Lần trước"
-- (BRD v1.8 FN-11, FN-12, FN-28, FN-29; quyết định Q-07, D18, G3-01..06 ngày 08/12/2026).

-- FN-12 B2, B6: số nông hộ (D18, G3-01 theo KhaiBaoHTX), vị trí trụ sở (G3-02: GPS lấy tại chỗ hoặc gõ tay; FN-29 lấy
-- thời tiết theo vị trí này), lần khai báo đầu (BR-06: Admin thấy HTX trong báo cáo sau khi khai báo).
ALTER TABLE "htx"
    ADD COLUMN "household_count" INTEGER,
    ADD COLUMN "hq_lat" NUMERIC(9, 6),
    ADD COLUMN "hq_lng" NUMERIC(9, 6),
    ADD COLUMN "declared_at" TIMESTAMPTZ(3),
    ADD CONSTRAINT "htx_household_count_check" CHECK ("household_count" IS NULL OR "household_count" >= 0),
    ADD CONSTRAINT "htx_hq_check" CHECK (
        ("hq_lat" IS NULL AND "hq_lng" IS NULL)
        OR ("hq_lat" BETWEEN -90 AND 90 AND "hq_lng" BETWEEN -180 AND 180)
    );

-- FN-11 B1: vai trò kèm "Lần trước". Mỗi tài khoản thuộc một HTX (ADR 0008) nên ghi lần chọn trên membership.
ALTER TABLE "membership" ADD COLUMN "last_selected_at" TIMESTAMPTZ(3);

-- FN-12 B1, BR-05: điều khoản lưu theo phiên bản (G3-05); lưu phiên bản và thời điểm Quản lý HTX đồng ý.
CREATE TABLE "terms_version" (
    "version" TEXT NOT NULL,
    "content" TEXT NOT NULL,
    "published_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT "terms_version_pkey" PRIMARY KEY ("version"),
    CONSTRAINT "terms_version_content_check" CHECK (btrim("content") <> '')
);

-- G3-05: văn bản giữ chỗ cho tới khi Mekong Green cung cấp văn bản thật (thêm phiên bản mới bằng migration sau).
INSERT INTO "terms_version" ("version", "content") VALUES ('0-giu-cho',
'VĂN BẢN GIỮ CHỖ, CHƯA PHẢI ĐIỀU KHOẢN CHÍNH THỨC. Mekong Green sẽ thay bằng văn bản thật trước khi phát hành.

1. Điều khoản chia sẻ dữ liệu hoạt động của HTX cho Mekong Green tổng hợp.
2. Điều khoản xử lý dữ liệu cá nhân theo Nghị định 13/2023/NĐ-CP.');

CREATE TABLE "terms_acceptance" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "user_id" UUID NOT NULL,
    "version" TEXT NOT NULL,
    "accepted_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "terms_acceptance_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "terms_acceptance_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "terms_acceptance_user_id_fkey" FOREIGN KEY ("user_id") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "terms_acceptance_version_fkey" FOREIGN KEY ("version") REFERENCES "terms_version"("version") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "terms_acceptance_htx_id_version_key" ON "terms_acceptance"("htx_id", "version");

-- Q-07: loại đất là danh mục dùng chung do Admin quản lý (không có htx_id, ADR 0010); ẩn thay cho xóa.
-- Ba loại có sẵn lấy theo artboard KhaiBaoHTX; Admin thêm loại khác (chăn nuôi, thủy sản…) trên web.
CREATE TABLE "land_type" (
    "id" UUID NOT NULL,
    "name" TEXT NOT NULL,
    "hidden" BOOLEAN NOT NULL DEFAULT false,
    "created_by" UUID,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updated_by" UUID,
    "updated_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT "land_type_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "land_type_name_check" CHECK (btrim("name") <> ''),
    CONSTRAINT "land_type_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "land_type_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "land_type_name_key" ON "land_type"(lower("name"));

INSERT INTO "land_type" ("id", "name", "created_at", "updated_at") VALUES
    ('01938a00-0000-7000-8000-000000000001', 'Lúa', '2026-12-08 05:00:00+00', '2026-12-08 05:00:00+00'),
    ('01938a00-0000-7000-8000-000000000002', 'Cây ăn trái', '2026-12-08 05:00:01+00', '2026-12-08 05:00:01+00'),
    ('01938a00-0000-7000-8000-000000000003', 'Hoa màu', '2026-12-08 05:00:02+00', '2026-12-08 05:00:02+00');

-- FN-12 B3, BR-01, BR-03: diện tích theo loại lưu theo phiên bản có ngày hiệu lực. Mỗi lần lưu thêm một phiên bản
-- (không ghi đè); phiên bản mới nhất là diện tích hiện hành, các phiên bản cũ là lịch sử thay đổi.
CREATE TABLE "htx_land_version" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "effective_on" DATE NOT NULL,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "htx_land_version_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "htx_land_version_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "htx_land_version_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE INDEX "htx_land_version_htx_id_created_at_idx" ON "htx_land_version"("htx_id", "created_at" DESC);

CREATE TABLE "htx_land_area" (
    "version_id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "land_type_id" UUID NOT NULL,
    "area_ha" NUMERIC(12, 3) NOT NULL,

    CONSTRAINT "htx_land_area_pkey" PRIMARY KEY ("version_id", "land_type_id"),
    CONSTRAINT "htx_land_area_area_check" CHECK ("area_ha" > 0),
    CONSTRAINT "htx_land_area_version_id_fkey" FOREIGN KEY ("version_id") REFERENCES "htx_land_version"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "htx_land_area_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "htx_land_area_land_type_id_fkey" FOREIGN KEY ("land_type_id") REFERENCES "land_type"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

-- FN-12 B4, BR-04: thửa / khu đồng. id do mobile tạo (UUID); mã thửa tự sinh theo HTX. GPS là một điểm vĩ độ,
-- kinh độ (lấy tại chỗ, G3-04 chưa có bản đồ). Cán bộ phụ trách thêm ở G5 cùng hồ sơ Cán bộ HTX (G3-03).
CREATE TABLE "parcel" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "seq" INTEGER NOT NULL,
    "code" TEXT NOT NULL,
    "name" TEXT NOT NULL,
    "hamlet" TEXT,
    "land_type_id" UUID NOT NULL,
    "area_ha" NUMERIC(12, 3) NOT NULL,
    "lat" NUMERIC(9, 6),
    "lng" NUMERIC(9, 6),
    "status" "record_status" NOT NULL DEFAULT 'active',
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,
    "updated_by" UUID NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "parcel_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "parcel_name_check" CHECK (btrim("name") <> ''),
    CONSTRAINT "parcel_area_check" CHECK ("area_ha" > 0),
    CONSTRAINT "parcel_gps_check" CHECK (
        ("lat" IS NULL AND "lng" IS NULL) OR ("lat" BETWEEN -90 AND 90 AND "lng" BETWEEN -180 AND 180)
    ),
    CONSTRAINT "parcel_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "parcel_land_type_id_fkey" FOREIGN KEY ("land_type_id") REFERENCES "land_type"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "parcel_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "parcel_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE UNIQUE INDEX "parcel_htx_id_seq_key" ON "parcel"("htx_id", "seq");
CREATE UNIQUE INDEX "parcel_htx_id_code_key" ON "parcel"("htx_id", "code");

-- FN-28 luồng phụ: thông báo của từng người dùng; loại theo danh mục trong shared.json (notificationType).
CREATE TABLE "notification" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "user_id" UUID NOT NULL,
    "type" TEXT NOT NULL,
    "title" TEXT NOT NULL,
    "body" TEXT NOT NULL DEFAULT '',
    "link" TEXT,
    "created_at" TIMESTAMPTZ(3) NOT NULL,
    "read_at" TIMESTAMPTZ(3),

    CONSTRAINT "notification_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "notification_type_check" CHECK ("type" IN ('task_due', 'task_overdue', 'crop_calendar', 'process_version', 'admin_review', 'link_result')),
    CONSTRAINT "notification_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "notification_user_id_fkey" FOREIGN KEY ("user_id") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE INDEX "notification_user_id_htx_id_created_at_idx" ON "notification"("user_id", "htx_id", "created_at" DESC);

-- FN-29 ngoại lệ: mất kết nối dịch vụ thời tiết thì hiện bản cập nhật gần nhất kèm thời điểm. Lưu bản gần nhất
-- theo HTX và loại (tháng, dự báo).
CREATE TABLE "weather_snapshot" (
    "htx_id" UUID NOT NULL,
    "key" TEXT NOT NULL,
    "payload" JSONB NOT NULL,
    "fetched_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "weather_snapshot_pkey" PRIMARY KEY ("htx_id", "key"),
    CONSTRAINT "weather_snapshot_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

-- Chống gửi trùng: lưu băm nội dung request để cùng mã mà khác nội dung thì báo CONFLICT, không trả nhầm response cũ.
ALTER TABLE idempotency_record ADD COLUMN request_hash TEXT;
