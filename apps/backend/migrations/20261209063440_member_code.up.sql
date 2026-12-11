-- G5-01 đổi 09/12: hồ sơ trong module staff là Thành viên HTX (nông hộ, không đăng nhập), mã TV-xxxx thay CB-xxxx.
-- Chứng từ nối hồ sơ bằng id nên đổi mã không ảnh hưởng dữ liệu khác.
UPDATE "staff_profile" SET "code" = 'TV-' || substring("code" FROM 4) WHERE "code" ~ '^CB-\d+$';
UPDATE "doc_counter" SET "kind" = 'TV' WHERE "kind" = 'CB';
