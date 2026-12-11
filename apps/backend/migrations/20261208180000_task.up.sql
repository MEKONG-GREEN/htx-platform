-- G7: giao việc (BRD v1.8 FN-25; kế hoạch G7 và câu G7-01..22, Diệu chốt 08/12/2026). Việc giao cho một Cán bộ HTX có
-- tài khoản hoặc một tổ (BR-03, G7-02). Trạng thái (BR-01): new (Mới giao), received (Đã nhận), in_progress (Đang làm),
-- submitted (Chờ duyệt), approved (Đã duyệt), cancelled (Đã hủy). Việc không xóa; hủy ghi người, lúc.
CREATE TABLE "task" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "title" TEXT NOT NULL,
    "requirement" TEXT,
    "staff_id" UUID,
    "team_id" UUID,
    "recipient_name" TEXT NOT NULL,
    "due_on" DATE NOT NULL,
    "priority" TEXT NOT NULL,
    "result_kind" TEXT NOT NULL,
    "plan_id" UUID,
    "step_id" UUID,
    "step_label" TEXT,
    "status" TEXT NOT NULL,
    "result_value" TEXT,
    "result_note" TEXT,
    "submitted_by" UUID,
    "submitted_at" TIMESTAMPTZ(3),
    "rework_reason" TEXT,
    "due_reminded_at" TIMESTAMPTZ(3),
    "overdue_notified_at" TIMESTAMPTZ(3),
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,
    "updated_by" UUID NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "task_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "task_title_check" CHECK (btrim("title") <> ''),
    CONSTRAINT "task_recipient_check" CHECK (("staff_id" IS NULL) <> ("team_id" IS NULL)),
    CONSTRAINT "task_priority_check" CHECK ("priority" IN ('normal', 'urgent')),
    CONSTRAINT "task_result_kind_check" CHECK ("result_kind" IN ('photo', 'number', 'none')),
    CONSTRAINT "task_status_check" CHECK ("status" IN ('new', 'received', 'in_progress', 'submitted', 'approved', 'cancelled')),
    CONSTRAINT "task_step_check" CHECK ("step_id" IS NULL OR "plan_id" IS NOT NULL),
    CONSTRAINT "task_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "task_staff_id_fkey" FOREIGN KEY ("staff_id") REFERENCES "staff_profile"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "task_team_id_fkey" FOREIGN KEY ("team_id") REFERENCES "team"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "task_plan_id_fkey" FOREIGN KEY ("plan_id") REFERENCES "plan"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "task_step_id_fkey" FOREIGN KEY ("step_id") REFERENCES "diary_step"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "task_submitted_by_fkey" FOREIGN KEY ("submitted_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "task_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "task_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE INDEX "task_htx_id_status_idx" ON "task"("htx_id", "status", "due_on");
CREATE INDEX "task_htx_id_staff_id_idx" ON "task"("htx_id", "staff_id");
CREATE INDEX "task_htx_id_team_id_idx" ON "task"("htx_id", "team_id");

-- Dòng thời gian ChiTietViec: Đã giao → Đã nhận → Đã gửi kết quả → Duyệt xong; làm lại, hủy, sửa.
CREATE TABLE "task_event" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "task_id" UUID NOT NULL,
    "kind" TEXT NOT NULL,
    "note" TEXT,
    "by_user" UUID NOT NULL,
    "at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "task_event_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "task_event_kind_check" CHECK ("kind" IN ('assigned', 'edited', 'received', 'submitted', 'approved', 'rework', 'progress', 'cancelled')),
    CONSTRAINT "task_event_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "task_event_task_id_fkey" FOREIGN KEY ("task_id") REFERENCES "task"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "task_event_by_user_fkey" FOREIGN KEY ("by_user") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE INDEX "task_event_htx_id_task_id_idx" ON "task_event"("htx_id", "task_id", "at");

-- Ảnh kết quả (BR-02), tối đa 5 ảnh mỗi việc (G7-07); tệp trên kho ảnh MinIO.
CREATE TABLE "task_photo" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "task_id" UUID NOT NULL,
    "object_key" TEXT NOT NULL,
    "uploaded_at" TIMESTAMPTZ(3),
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "task_photo_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "task_photo_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "task_photo_task_id_fkey" FOREIGN KEY ("task_id") REFERENCES "task"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "task_photo_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE INDEX "task_photo_htx_id_task_id_idx" ON "task_photo"("htx_id", "task_id");

-- Thông báo G7: việc mới, đã gửi kết quả, đã duyệt / làm lại, đã hủy (FN-25); yêu cầu liên kết HTX (FN-26).
ALTER TABLE "notification" DROP CONSTRAINT "notification_type_check";
ALTER TABLE "notification" ADD CONSTRAINT "notification_type_check" CHECK ("type" IN ('task_due', 'task_overdue', 'crop_calendar',
    'process_version', 'admin_review', 'link_result', 'service_charge', 'contract_pending', 'contract_signed',
    'collection_appointment', 'weigh_review', 'task_assigned', 'task_submitted', 'task_reviewed', 'task_cancelled', 'link_request'));
