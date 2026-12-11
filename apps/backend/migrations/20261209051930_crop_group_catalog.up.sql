-- Nhóm cây thành danh mục Admin thêm được (thay Q-17, Diệu chốt 09/12). Ba nhóm gốc Lúa, Hoa màu, Cây ăn trái giữ
-- mã cũ (rice, vegetable, fruit), không xóa được và giữ quy tắc riêng (hệ số rơm, thu gom rơm chỉ cho Lúa). Nhóm Admin
-- thêm có mã do server tạo (UUIDv7 dạng chuỗi).
CREATE TABLE "crop_group" (
    "code" TEXT NOT NULL,
    "name" TEXT NOT NULL,
    "builtin" BOOLEAN NOT NULL DEFAULT false,
    "seq" INTEGER NOT NULL,
    "created_by" UUID,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updated_by" UUID,
    "updated_at" TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT "crop_group_pkey" PRIMARY KEY ("code"),
    CONSTRAINT "crop_group_name_check" CHECK (btrim("name") <> ''),
    CONSTRAINT "crop_group_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "crop_group_updated_by_fkey" FOREIGN KEY ("updated_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
-- Tên nhóm so không phân biệt hoa thường, bỏ khoảng trắng (như tên cây).
CREATE UNIQUE INDEX "crop_group_name_key" ON "crop_group"(lower(regexp_replace("name", '\s', '', 'g')));
CREATE UNIQUE INDEX "crop_group_seq_key" ON "crop_group"("seq");

INSERT INTO "crop_group" ("code", "name", "builtin", "seq") VALUES
    ('rice', 'Lúa', true, 1),
    ('vegetable', 'Hoa màu', true, 2),
    ('fruit', 'Cây ăn trái', true, 3);

-- Cây trồng trỏ tới danh mục nhóm thay cho danh sách cố định.
ALTER TABLE "crop" DROP CONSTRAINT "crop_group_check";
ALTER TABLE "crop" ADD CONSTRAINT "crop_crop_group_fkey" FOREIGN KEY ("crop_group") REFERENCES "crop_group"("code") ON DELETE RESTRICT ON UPDATE CASCADE;

-- Loại máy: nhóm trong mảng kiểm ở service (mảng không có khóa ngoại); vẫn bắt buộc Mọi cây hoặc ít nhất một nhóm.
ALTER TABLE "machine_type" DROP CONSTRAINT "machine_type_crop_groups_check";
ALTER TABLE "machine_type" ADD CONSTRAINT "machine_type_crop_groups_check" CHECK ("all_crops" OR cardinality("crop_groups") > 0);

-- Kế hoạch lưu nhóm cây lúc lập (bản chụp), không còn giới hạn ba nhóm.
ALTER TABLE "plan" DROP CONSTRAINT "plan_crop_group_check";
