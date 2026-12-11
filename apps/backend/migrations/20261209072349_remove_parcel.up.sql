-- Đổi 09/12 (Diệu): hệ thống không quản lý thửa đất. Kế hoạch sản xuất ghi danh sách Thành viên HTX tham gia và diện
-- tích của từng người (diện tích kế hoạch là tổng); bỏ Xen canh. Phiếu thu gom rơm chọn kế hoạch và thành viên tham gia.
CREATE TABLE "plan_member" (
    "plan_id" UUID NOT NULL,
    "staff_id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "area_ha" NUMERIC(12, 3) NOT NULL,

    CONSTRAINT "plan_member_pkey" PRIMARY KEY ("plan_id", "staff_id"),
    CONSTRAINT "plan_member_area_check" CHECK ("area_ha" > 0),
    CONSTRAINT "plan_member_plan_id_fkey" FOREIGN KEY ("plan_id") REFERENCES "plan"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "plan_member_staff_id_fkey" FOREIGN KEY ("staff_id") REFERENCES "staff_profile"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "plan_member_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE INDEX "plan_member_staff_id_idx" ON "plan_member"("htx_id", "staff_id");

-- Dữ liệu cũ: thửa của kế hoạch tính cho thành viên phụ trách thửa trong thời gian kế hoạch (người nhận sau cùng);
-- thửa chưa có người phụ trách thì bỏ.
INSERT INTO "plan_member" ("plan_id", "staff_id", "htx_id", "area_ha")
SELECT pp."plan_id", a."staff_id", pp."htx_id", sum(pp."area_ha")
FROM "plan_parcel" pp
JOIN "plan" p ON p."id" = pp."plan_id"
JOIN LATERAL (
    SELECT x."staff_id" FROM "parcel_assignment" x
    WHERE x."parcel_id" = pp."parcel_id" AND x."from_on" <= p."ends_on" AND (x."to_on" IS NULL OR x."to_on" > p."starts_on")
    ORDER BY x."from_on" DESC LIMIT 1
) a ON true
GROUP BY pp."plan_id", a."staff_id", pp."htx_id";

-- Diện tích kế hoạch là tổng diện tích của thành viên, chỉ khi mọi thửa của kế hoạch đều chuyển được cho thành viên
-- (tổng thành viên bằng tổng thửa cũ). Có thửa bị bỏ vì chưa có người phụ trách, hoặc kế hoạch không còn ai, thì giữ
-- diện tích đã lưu để không làm hụt diện tích kế hoạch.
UPDATE "plan" p SET "area_ha" = m."total"
FROM (SELECT "plan_id", sum("area_ha") AS "total" FROM "plan_member" GROUP BY "plan_id") m
JOIN (SELECT "plan_id", sum("area_ha") AS "total" FROM "plan_parcel" GROUP BY "plan_id") pp ON pp."plan_id" = m."plan_id"
WHERE m."plan_id" = p."id" AND m."total" = pp."total";

ALTER TABLE "plan" DROP COLUMN "intercrop";

ALTER TABLE "collection_ticket" DROP CONSTRAINT "collection_ticket_parcel_id_fkey";
ALTER TABLE "collection_ticket" DROP COLUMN "parcel_id";
ALTER TABLE "collection_ticket" DROP COLUMN "parcel_name";

DROP TABLE "plan_parcel";
DROP TABLE "parcel_assignment";
DROP TABLE "parcel";
