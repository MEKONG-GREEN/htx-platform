-- Số kg của một đơn vị tính (ví dụ "Bao 20kg" là 20) để báo cáo cộng giống, phân ghi theo bao ra kg (FN-30).
-- Trống là chưa khai: báo cáo nêu tên vật tư chưa quy đổi, không đoán từ chữ của đơn vị.
ALTER TABLE "material"
    ADD COLUMN "kg_per_unit" NUMERIC(14, 3),
    ADD CONSTRAINT "material_kg_per_unit_check" CHECK ("kg_per_unit" > 0);
