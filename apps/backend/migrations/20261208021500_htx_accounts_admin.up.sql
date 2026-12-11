-- G2: Admin quản lý HTX, module, người dùng và tài khoản (BRD v1.8 FN-06, FN-07, FN-08).

-- FN-06 B2, BR-07: địa chỉ HTX theo mã ĐVHC 2025 (tỉnh, xã), ấp và số nhà gõ thêm. Cột address cũ (gõ tự do) giữ
-- cho HTX tạo trước G2, HTX mới để trống.
ALTER TABLE "htx" ALTER COLUMN "address" DROP NOT NULL;
ALTER TABLE "htx" RENAME COLUMN "phone" TO "representative_phone";
ALTER TABLE "htx"
    ADD COLUMN "province_code" TEXT,
    ADD COLUMN "commune_code" TEXT,
    ADD COLUMN "hamlet" TEXT,
    ADD COLUMN "street_address" TEXT,
    ADD COLUMN "created_by" UUID,
    ADD COLUMN "updated_by" UUID,
    ADD CONSTRAINT "htx_province_code_fkey" FOREIGN KEY ("province_code") REFERENCES "adm_unit"("code") ON DELETE RESTRICT ON UPDATE CASCADE,
    ADD CONSTRAINT "htx_commune_code_fkey" FOREIGN KEY ("commune_code") REFERENCES "adm_unit"("code") ON DELETE RESTRICT ON UPDATE CASCADE,
    ADD CONSTRAINT "htx_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    ADD CONSTRAINT "htx_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    ADD CONSTRAINT "htx_name_check" CHECK (btrim("name") <> ''),
    ADD CONSTRAINT "htx_address_check" CHECK ("address" IS NOT NULL OR ("province_code" IS NOT NULL AND "commune_code" IS NOT NULL));

-- FN-06 BR-06: 3 module lõi (Kế hoạch sản xuất, Nhật ký và sản lượng, Kho vật tư) luôn bật với mọi HTX.
INSERT INTO "htx_module" ("htx_id", "module", "enabled", "updated_at")
SELECT h."id", m."module", true, now()
FROM "htx" h CROSS JOIN (VALUES ('plan'::module_key), ('diary'::module_key), ('inventory'::module_key)) AS m("module")
ON CONFLICT ("htx_id", "module") DO UPDATE SET "enabled" = true, "updated_at" = now();
ALTER TABLE "htx_module" ADD CONSTRAINT "htx_module_core_check" CHECK ("enabled" OR "module" NOT IN ('plan', 'diary', 'inventory'));

-- FN-08 B1: đăng nhập gần nhất, cách kích hoạt (email: gửi mật khẩu tạm qua email; admin_set: Admin đặt mật khẩu
-- khi công tắc OTP Tắt). activation_email_failed_at: lần gửi email mật khẩu tạm gần nhất thất bại, Admin gửi lại
-- (FN-07 ngoại lệ). Tài khoản tạo trước G2 để trống activation.
ALTER TABLE "user"
    ADD COLUMN "last_login_at" TIMESTAMPTZ(3),
    ADD COLUMN "activation" TEXT,
    ADD COLUMN "activation_email_failed_at" TIMESTAMPTZ(3),
    ADD COLUMN "created_by" UUID,
    ADD COLUMN "updated_by" UUID,
    ADD CONSTRAINT "user_activation_check" CHECK ("activation" IS NULL OR "activation" IN ('email', 'admin_set')),
    ADD CONSTRAINT "user_full_name_check" CHECK (btrim("full_name") <> ''),
    ADD CONSTRAINT "user_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    ADD CONSTRAINT "user_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE;

-- FN-07 BR-01: đếm Quản lý HTX đang hoạt động của một HTX.
CREATE INDEX "membership_htx_id_role_idx" ON "membership"("htx_id", "role");
