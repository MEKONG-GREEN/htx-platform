-- Giữ chỗ Idempotency-Key trong lúc handler chạy: bản ghi chưa có status_code, response_body là "đang xử lý"; request
-- cùng mã đến lúc đó nhận REQUEST_IN_PROGRESS thay vì chạy handler lần nữa. created_at là lúc giữ chỗ; giữ chỗ quá
-- hạn (máy chủ chết giữa chừng) được request sau lấy lại. Chỉ mục theo created_at (dọn bản ghi cũ) đã có từ init.
ALTER TABLE "idempotency_record" ALTER COLUMN "status_code" DROP NOT NULL;
ALTER TABLE "idempotency_record" ALTER COLUMN "response_body" DROP NOT NULL;
ALTER TABLE "idempotency_record" ADD CONSTRAINT "idempotency_record_pending_check"
    CHECK (("status_code" IS NULL) = ("response_body" IS NULL));
