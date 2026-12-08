-- "Yêu cầu HTX xem lại" của Admin (FN-31 B5, G8-08): lưu lịch sử, không có trạng thái xử lý.
CREATE TABLE "review_request" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "entity" TEXT NOT NULL,
    "entity_id" UUID NOT NULL,
    "note" TEXT NOT NULL,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "review_request_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "review_request_entity_check" CHECK ("entity" IN ('plan', 'diary_step', 'harvest', 'contract', 'receipt', 'issue', 'service', 'task', 'staff')),
    CONSTRAINT "review_request_note_check" CHECK (btrim("note") <> ''),
    CONSTRAINT "review_request_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "review_request_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

CREATE INDEX "review_request_htx_id_entity_id_idx" ON "review_request"("htx_id", "entity_id");
