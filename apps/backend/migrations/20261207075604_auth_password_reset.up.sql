-- Đăng nhập theo BRD v1.8 (FN-08, FN-10) và ADR 0008: OTP quên mật khẩu gửi email, công tắc OTP toàn hệ thống.
-- Cột user.email, user.must_change_password đã có từ migration 20261207075106.

-- Một lần quên mật khẩu: OTP 6 số gửi email (chỉ lưu HMAC), nhập đúng thì đổi được mã đặt lại mật khẩu dùng một lần.
CREATE TABLE "password_reset" (
    "id" UUID NOT NULL,
    "user_id" UUID NOT NULL,
    "otp_hash" TEXT NOT NULL,
    "otp_expires_at" TIMESTAMPTZ(3) NOT NULL,
    "failed_attempts" INTEGER NOT NULL DEFAULT 0,
    "verified_at" TIMESTAMPTZ(3),
    "reset_token_hash" TEXT,
    "reset_expires_at" TIMESTAMPTZ(3),
    "consumed_at" TIMESTAMPTZ(3),
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT "password_reset_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "password_reset_user_id_fkey" FOREIGN KEY ("user_id") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "password_reset_failed_attempts_check" CHECK ("failed_attempts" >= 0),
    CONSTRAINT "password_reset_token_pair_check" CHECK (("reset_token_hash" IS NULL) = ("reset_expires_at" IS NULL))
);
CREATE INDEX "password_reset_user_id_created_at_idx" ON "password_reset"("user_id", "created_at" DESC);
CREATE UNIQUE INDEX "password_reset_reset_token_hash_key" ON "password_reset"("reset_token_hash");

-- Cấu hình toàn hệ thống, một dòng (id luôn là true). otp_enabled: công tắc "Gửi OTP và email kích hoạt" (FN-08 BR-04),
-- mặc định Bật; mỗi lần đổi ghi audit_log kèm lý do.
CREATE TABLE "system_setting" (
    "id" BOOLEAN NOT NULL DEFAULT true,
    "otp_enabled" BOOLEAN NOT NULL DEFAULT true,
    "updated_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updated_by" UUID,

    CONSTRAINT "system_setting_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "system_setting_single_row_check" CHECK ("id"),
    CONSTRAINT "system_setting_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
INSERT INTO "system_setting" ("id") VALUES (true);
