-- Kế hoạch vật nuôi (Diệu chốt 10/12, .claude/plans/vat-nuoi.md phần C, D). Kế hoạch là cây trồng (crop) hoặc vật nuôi
-- (livestock). Kế hoạch vật nuôi ghi tên vật nuôi, tên giống vào hai cột crop_name, variety_name có sẵn để mọi chỗ
-- đang hiện tên cây, giống (nhật ký, kho, công việc, QR, báo cáo) hiện đúng; crop_group để rỗng (không phải nhóm cây
-- nào: luật rơm, độ ẩm của lúa, lọc máy theo nhóm cây không áp dụng). Kế hoạch vật nuôi không chiếm đất: diện tích
-- là 0 (cộng diện tích ở báo cáo, đất còn trống không đổi); số con là head_count, tổng số con của thành viên.
ALTER TABLE "plan"
    ADD COLUMN "kind" TEXT NOT NULL DEFAULT 'crop',
    ADD COLUMN "livestock_id" UUID,
    ADD COLUMN "livestock_breed_id" UUID,
    ADD COLUMN "head_count" INTEGER,
    ALTER COLUMN "crop_id" DROP NOT NULL,
    ALTER COLUMN "variety_id" DROP NOT NULL,
    DROP CONSTRAINT "plan_area_check",
    ADD CONSTRAINT "plan_kind_check" CHECK ("kind" IN ('crop', 'livestock')),
    ADD CONSTRAINT "plan_subject_check" CHECK (
        ("kind" = 'crop' AND "crop_id" IS NOT NULL AND "variety_id" IS NOT NULL AND "area_ha" > 0
            AND "livestock_id" IS NULL AND "livestock_breed_id" IS NULL AND "head_count" IS NULL)
        OR ("kind" = 'livestock' AND "livestock_id" IS NOT NULL AND "livestock_breed_id" IS NOT NULL
            AND "head_count" > 0 AND "area_ha" = 0 AND "crop_group" = ''
            AND "crop_id" IS NULL AND "variety_id" IS NULL AND "yield_unit" IN ('ton', 'kg'))
    ),
    ADD CONSTRAINT "plan_livestock_id_fkey" FOREIGN KEY ("livestock_id") REFERENCES "livestock"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    ADD CONSTRAINT "plan_livestock_breed_id_fkey" FOREIGN KEY ("livestock_breed_id") REFERENCES "livestock_breed"("id") ON DELETE RESTRICT ON UPDATE CASCADE;
CREATE INDEX "plan_livestock_id_idx" ON "plan"("livestock_id");
CREATE INDEX "plan_livestock_breed_id_idx" ON "plan"("livestock_breed_id");

-- Thành viên của kế hoạch cây trồng nhập diện tích; của kế hoạch vật nuôi nhập số con (diện tích để 0).
ALTER TABLE "plan_member"
    ADD COLUMN "head_count" INTEGER,
    DROP CONSTRAINT "plan_member_area_check",
    ADD CONSTRAINT "plan_member_amount_check" CHECK (
        ("area_ha" > 0 AND "head_count" IS NULL) OR ("area_ha" = 0 AND "head_count" > 0)
    );

-- Xuất chuồng: số con mỗi đợt, bắt buộc với kế hoạch vật nuôi (kiểm ở nghiệp vụ), trống với cây trồng.
ALTER TABLE "harvest_batch"
    ADD COLUMN "head_count" INTEGER,
    ADD CONSTRAINT "harvest_batch_head_count_check" CHECK ("head_count" IS NULL OR "head_count" > 0);
