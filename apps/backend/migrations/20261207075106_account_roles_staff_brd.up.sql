-- Tài khoản, vai trò và module Cán bộ HTX theo BRD v1.8 (docs/adr/0008-tai-khoan-vai-tro-theo-brd.md).

-- Module household đổi thành staff (Cán bộ HTX).
ALTER TYPE "module_key" RENAME VALUE 'household' TO 'staff';

-- Vai trò trong HTX tách khỏi chức vụ: Giám đốc thành vai trò manager, chức vụ chỉ để gợi ý quyền.
CREATE TYPE "htx_role" AS ENUM ('manager', 'staff');
ALTER TABLE "membership" ADD COLUMN "role" "htx_role" NOT NULL DEFAULT 'staff';
UPDATE "membership" SET "role" = 'manager' WHERE "position" = 'director';
ALTER TABLE "membership" ALTER COLUMN "role" DROP DEFAULT;

-- Quản lý HTX có quyền edit mọi module đã bật, tính trong code, không lưu từng dòng.
DELETE FROM "user_permission"
WHERE "membership_id" IN (SELECT "id" FROM "membership" WHERE "role" = 'manager');

ALTER TYPE "position" RENAME TO "position_old";
CREATE TYPE "position" AS ENUM ('accountant', 'storekeeper', 'technician', 'machinery', 'other');
ALTER TABLE "membership" ALTER COLUMN "position" DROP NOT NULL;
ALTER TABLE "membership" ALTER COLUMN "position" TYPE "position" USING (
    CASE "position"::text
        WHEN 'director' THEN NULL
        WHEN 'member' THEN 'other'
        ELSE "position"::text
    END
)::"position";
DROP TYPE "position_old";

-- Một tài khoản thuộc đúng một HTX; xem HTX khác qua module Liên kết HTX.
DROP INDEX "membership_user_id_htx_id_key";
CREATE UNIQUE INDEX "membership_user_id_key" ON "membership"("user_id");

-- Email nhận mật khẩu tạm, OTP thay cho SMS.
ALTER TABLE "user" ADD COLUMN "email" TEXT;
ALTER TABLE "user" ADD COLUMN "must_change_password" BOOLEAN NOT NULL DEFAULT false;
CREATE UNIQUE INDEX "user_email_key" ON "user"(lower("email"));

-- Nông hộ đổi thành hồ sơ Cán bộ HTX (FN-13). Thửa phụ trách và tổ làm bảng riêng sau.
ALTER TABLE "household" RENAME TO "staff_profile";
ALTER TABLE "staff_profile" RENAME CONSTRAINT "household_pkey" TO "staff_profile_pkey";
ALTER TABLE "staff_profile" RENAME CONSTRAINT "household_htx_id_fkey" TO "staff_profile_htx_id_fkey";
ALTER INDEX "household_htx_id_code_key" RENAME TO "staff_profile_htx_id_code_key";
ALTER TABLE "staff_profile" RENAME COLUMN "head_name" TO "full_name";
ALTER INDEX "household_htx_id_head_name_idx" RENAME TO "staff_profile_htx_id_full_name_idx";
ALTER TABLE "staff_profile" RENAME COLUMN "address" TO "hamlet";
ALTER TABLE "staff_profile" RENAME COLUMN "land_area_ha" TO "crop_area_ha";
ALTER TABLE "staff_profile" ALTER COLUMN "crop_area_ha" DROP NOT NULL;
ALTER TABLE "staff_profile"
    ADD COLUMN "livestock_area_ha" DECIMAL(12,4),
    ADD COLUMN "national_id" TEXT,
    ADD COLUMN "joined_on" DATE,
    ADD COLUMN "user_id" UUID,
    ADD CONSTRAINT "staff_profile_area_check" CHECK (
        ("crop_area_ha" IS NULL OR "crop_area_ha" >= 0)
        AND ("livestock_area_ha" IS NULL OR "livestock_area_ha" >= 0)
    );
CREATE UNIQUE INDEX "staff_profile_htx_id_national_id_key" ON "staff_profile"("htx_id", "national_id");
CREATE UNIQUE INDEX "staff_profile_user_id_key" ON "staff_profile"("user_id");
ALTER TABLE "staff_profile" ADD CONSTRAINT "staff_profile_user_id_fkey" FOREIGN KEY ("user_id") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE;
