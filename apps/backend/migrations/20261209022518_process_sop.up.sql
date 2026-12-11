-- Thư viện SOP (quy trình canh tác mẫu theo thiết kế "Thư viện SOP"): tên quy trình, tên mốc gốc, khoảng ngày của
-- giai đoạn, loại việc và cách tính ngày của bước.

-- Tên hiển thị của quy trình; quy trình cũ lấy tên bằng mã. anchor_name: tên mốc gốc (VD "Ngày xuống giống").
ALTER TABLE "process"
    ADD COLUMN "name" TEXT,
    ADD COLUMN "anchor_name" TEXT NOT NULL DEFAULT 'Ngày bắt đầu';
UPDATE "process" SET "name" = "code";
ALTER TABLE "process"
    ALTER COLUMN "name" SET NOT NULL,
    ADD CONSTRAINT "process_name_check" CHECK (btrim("name") <> ''),
    ADD CONSTRAINT "process_anchor_name_check" CHECK (btrim("anchor_name") <> '');

-- Khoảng ngày của giai đoạn, tính từ mốc gốc (âm = trước mốc); day_to NULL = mở.
ALTER TABLE "process_stage"
    ADD COLUMN "day_from" INTEGER,
    ADD COLUMN "day_to" INTEGER,
    ADD CONSTRAINT "process_stage_window_check" CHECK (
        ("day_from" IS NULL AND "day_to" IS NULL) OR ("day_from" IS NOT NULL AND ("day_to" IS NULL OR "day_to" >= "day_from"))
    );

-- Bước: loại việc; cách tính ngày day_ref (start: mốc gốc, expected_harvest: ngày thu hoạch dự kiến, actual_harvest:
-- ngày thu hoạch thực tế, stage: theo khoảng ngày của giai đoạn, none: không ngày); khoảng day_offset → day_to
-- (day_to NULL = mở, không báo trễ). Bước cũ giữ nghĩa cũ: làm đúng ngày thứ day_offset tính từ ngày bắt đầu.
ALTER TABLE "process_step"
    ADD COLUMN "kind" TEXT NOT NULL DEFAULT 'other',
    ADD COLUMN "day_ref" TEXT NOT NULL DEFAULT 'start',
    ADD COLUMN "day_to" INTEGER;

-- Điền day_to cho bước của các bản đã có (kể cả bản đã phát hành) để giữ hạn cũ; không đổi nội dung bước nên tạm
-- tắt trigger chặn sửa bản đã phát hành cho riêng câu lệnh này.
ALTER TABLE "process_step" DISABLE TRIGGER "process_step_published_guard";
UPDATE "process_step" SET "day_to" = "day_offset";
ALTER TABLE "process_step" ENABLE TRIGGER "process_step_published_guard";

ALTER TABLE "process_step"
    DROP CONSTRAINT "process_step_day_offset_check",
    ADD CONSTRAINT "process_step_kind_check" CHECK (
        "kind" IN ('land_prep', 'planting', 'water', 'fertilize', 'spray', 'monitor', 'prune', 'harvest', 'other')
    ),
    ADD CONSTRAINT "process_step_day_ref_check" CHECK (
        "day_ref" IN ('start', 'expected_harvest', 'actual_harvest', 'stage', 'none')
    ),
    ADD CONSTRAINT "process_step_day_window_check" CHECK (
        ("day_ref" = 'none' AND "day_offset" = 0 AND "day_to" IS NULL)
        OR ("day_ref" <> 'none' AND ("day_to" IS NULL OR "day_to" >= "day_offset"))
    );

-- Bước nhật ký chụp lại cách tính ngày; due_on là ngày bắt đầu làm được, due_until là hạn cuối (NULL = không báo trễ).
ALTER TABLE "diary_step"
    ADD COLUMN "day_ref" TEXT NOT NULL DEFAULT 'start',
    ADD COLUMN "day_to" INTEGER,
    ADD COLUMN "due_until" DATE;
UPDATE "diary_step" SET "day_to" = "day_offset", "due_until" = "due_on";
ALTER TABLE "diary_step"
    ADD CONSTRAINT "diary_step_day_ref_check" CHECK (
        "day_ref" IN ('start', 'expected_harvest', 'actual_harvest', 'stage', 'none')
    ),
    ADD CONSTRAINT "diary_step_due_until_check" CHECK ("due_until" IS NULL OR "due_until" >= "due_on");
