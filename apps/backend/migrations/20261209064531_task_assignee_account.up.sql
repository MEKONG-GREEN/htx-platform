-- G7-01 đổi 09/12 (Diệu): Thành viên HTX (nông hộ) không đăng nhập hệ thống. Việc giao cho một tài khoản Cán bộ HTX,
-- bỏ giao cho tổ; hồ sơ thành viên bỏ liên kết tài khoản (staff_profile.user_id).
ALTER TABLE "task" ADD COLUMN "assignee_id" UUID;

-- Việc đã có: giao cho thành viên thì lấy tài khoản đã liên kết; giao cho tổ thì lấy tài khoản của tổ trưởng, không có
-- thì của một thành viên tổ, không có nữa thì người giao.
UPDATE "task" t SET "assignee_id" = COALESCE(
    (SELECT s."user_id" FROM "staff_profile" s WHERE s."id" = t."staff_id"),
    (SELECT s."user_id" FROM "team" tm JOIN "staff_profile" s ON s."id" = tm."leader_id" WHERE tm."id" = t."team_id"),
    (SELECT s."user_id" FROM "team_member" m JOIN "staff_profile" s ON s."id" = m."staff_id"
     WHERE m."team_id" = t."team_id" AND s."user_id" IS NOT NULL ORDER BY s."code" LIMIT 1),
    t."created_by");
UPDATE "task" t SET "recipient_name" = u."full_name" FROM "user" u WHERE u."id" = t."assignee_id";

ALTER TABLE "task" ALTER COLUMN "assignee_id" SET NOT NULL;
ALTER TABLE "task" ADD CONSTRAINT "task_assignee_id_fkey" FOREIGN KEY ("assignee_id") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE;
CREATE INDEX "task_htx_id_assignee_id_idx" ON "task"("htx_id", "assignee_id");
ALTER TABLE "task" DROP CONSTRAINT "task_recipient_check";
ALTER TABLE "task" DROP COLUMN "staff_id";
ALTER TABLE "task" DROP COLUMN "team_id";

ALTER TABLE "staff_profile" DROP COLUMN "user_id";
