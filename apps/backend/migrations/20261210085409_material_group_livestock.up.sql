-- Hai nhóm vật tư riêng cho vật nuôi (Diệu chốt 10/12): Thức ăn (feed), Vắc-xin/Thuốc (vet_medicine). Kế hoạch,
-- quy trình cây trồng không dùng hai nhóm này; vật nuôi chỉ dùng hai nhóm này và Nhiên liệu (kiểm ở backend).
ALTER TABLE "material" DROP CONSTRAINT "material_group_check";
ALTER TABLE "material" ADD CONSTRAINT "material_group_check"
    CHECK ("material_group" IN ('fertilizer', 'pesticide', 'seed', 'fuel', 'collection', 'feed', 'vet_medicine'));
