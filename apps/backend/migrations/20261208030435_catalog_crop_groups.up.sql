-- Q-17 (chốt 08/12 theo thiết kế WebGiong): 3 nhóm cây Lúa, Hoa màu, Cây ăn trái; bỏ "Cây công nghiệp".
-- Không tự đổi nhóm của dữ liệu cũ: còn cây hoặc loại máy nhóm 'industrial' thì migration dừng để Admin xử lý tay.
ALTER TABLE "crop" DROP CONSTRAINT "crop_group_check";
ALTER TABLE "crop" ADD CONSTRAINT "crop_group_check" CHECK ("crop_group" IN ('rice', 'vegetable', 'fruit'));

ALTER TABLE "machine_type" DROP CONSTRAINT "machine_type_crop_groups_check";
ALTER TABLE "machine_type" ADD CONSTRAINT "machine_type_crop_groups_check" CHECK (
    "crop_groups" <@ ARRAY['rice', 'vegetable', 'fruit']::TEXT[]
    AND ("all_crops" OR cardinality("crop_groups") > 0)
);
