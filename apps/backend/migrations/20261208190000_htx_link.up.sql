-- G7 FN-26, FN-27: liên kết dữ liệu một chiều "HTX xin xem (viewer) xem dữ liệu HTX có dữ liệu (owner)".
-- Hết hạn tính theo ends_on lúc đọc; khi ghi, liên kết đã quá hạn được đổi sang 'expired'.
CREATE TABLE "htx_link" (
    "id" UUID NOT NULL,
    "viewer_htx_id" UUID NOT NULL,
    "owner_htx_id" UUID NOT NULL,
    -- Yêu cầu "Xin thêm dữ liệu" trên liên kết đang chạy (G7-16); duyệt xong gộp vào liên kết cha, status 'merged'.
    "parent_id" UUID,
    "requested_types" TEXT[] NOT NULL,
    "data_types" TEXT[] NOT NULL,
    "months" INTEGER NOT NULL,
    "reason" TEXT,
    "status" TEXT NOT NULL,
    "by_admin" BOOLEAN NOT NULL DEFAULT false,
    "requested_by" UUID,
    "requested_at" TIMESTAMPTZ(3) NOT NULL,
    "owner_decided_by" UUID,
    "owner_decided_at" TIMESTAMPTZ(3),
    "admin_decided_by" UUID,
    "admin_decided_at" TIMESTAMPTZ(3),
    "reject_reason" TEXT,
    "rejected_by_admin" BOOLEAN NOT NULL DEFAULT false,
    "starts_on" DATE,
    "ends_on" DATE,
    "revoked_by" UUID,
    "revoked_at" TIMESTAMPTZ(3),
    "revoke_reason" TEXT,
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "htx_link_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "htx_link_viewer_htx_id_fkey" FOREIGN KEY ("viewer_htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "htx_link_owner_htx_id_fkey" FOREIGN KEY ("owner_htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "htx_link_parent_id_fkey" FOREIGN KEY ("parent_id") REFERENCES "htx_link"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "htx_link_requested_by_fkey" FOREIGN KEY ("requested_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "htx_link_owner_decided_by_fkey" FOREIGN KEY ("owner_decided_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "htx_link_admin_decided_by_fkey" FOREIGN KEY ("admin_decided_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "htx_link_revoked_by_fkey" FOREIGN KEY ("revoked_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "htx_link_pair_check" CHECK ("viewer_htx_id" <> "owner_htx_id"),
    CONSTRAINT "htx_link_months_check" CHECK ("months" IN (3, 6, 12)),
    CONSTRAINT "htx_link_status_check" CHECK ("status" IN ('pending_owner', 'pending_admin', 'active', 'expired', 'revoked', 'rejected', 'merged')),
    CONSTRAINT "htx_link_types_check" CHECK (cardinality("data_types") > 0
        AND "data_types" <@ ARRAY['plan_calendar', 'diary', 'yield', 'material_price', 'sale_price', 'qr_trace']::TEXT[]
        AND "requested_types" <@ ARRAY['plan_calendar', 'diary', 'yield', 'material_price', 'sale_price', 'qr_trace']::TEXT[]),
    CONSTRAINT "htx_link_active_check" CHECK ("status" NOT IN ('active', 'expired') OR "parent_id" IS NOT NULL
        OR ("starts_on" IS NOT NULL AND "ends_on" IS NOT NULL))
);
-- G7-19: mỗi cặp chỉ một liên kết đang chờ hoặc đang chạy; mỗi liên kết chỉ một yêu cầu xin thêm đang chờ.
CREATE UNIQUE INDEX "htx_link_open_pair_key" ON "htx_link"("viewer_htx_id", "owner_htx_id")
    WHERE "parent_id" IS NULL AND "status" IN ('pending_owner', 'pending_admin', 'active');
CREATE UNIQUE INDEX "htx_link_open_extra_key" ON "htx_link"("parent_id")
    WHERE "parent_id" IS NOT NULL AND "status" IN ('pending_owner', 'pending_admin');
CREATE INDEX "htx_link_viewer_htx_id_idx" ON "htx_link"("viewer_htx_id");
CREATE INDEX "htx_link_owner_htx_id_idx" ON "htx_link"("owner_htx_id");
CREATE INDEX "htx_link_status_idx" ON "htx_link"("status");

-- FN-07 B4, BR-03: người dùng của HTX viewer được Admin chọn xem dữ liệu HTX owner. Chỉ có hiệu lực khi liên kết
-- viewer → owner đang chạy; liên kết hết thì dòng giữ nguyên nhưng không còn tác dụng.
CREATE TABLE "htx_link_user" (
    "user_id" UUID NOT NULL,
    "viewer_htx_id" UUID NOT NULL,
    "owner_htx_id" UUID NOT NULL,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "htx_link_user_pkey" PRIMARY KEY ("user_id", "viewer_htx_id", "owner_htx_id"),
    CONSTRAINT "htx_link_user_user_id_fkey" FOREIGN KEY ("user_id") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "htx_link_user_viewer_htx_id_fkey" FOREIGN KEY ("viewer_htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "htx_link_user_owner_htx_id_fkey" FOREIGN KEY ("owner_htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "htx_link_user_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE INDEX "htx_link_user_viewer_htx_id_idx" ON "htx_link_user"("viewer_htx_id");
