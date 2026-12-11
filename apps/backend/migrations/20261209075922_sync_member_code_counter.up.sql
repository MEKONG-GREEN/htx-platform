-- Sửa lỗi 09/12: dữ liệu mẫu (cmd/seed) chèn sẵn mã TV-xxxx mà không tăng doc_counter, nên lần thêm Thành viên HTX đầu
-- tiên được cấp lại TV-0001 và vi phạm staff_profile_htx_id_code_key (lỗi 500). Đưa bộ đếm TV của mỗi HTX lên ít nhất
-- bằng số lớn nhất đã dùng; bộ đếm đã cao hơn thì giữ nguyên. Mã dài hơn 9 chữ số không do hệ thống cấp, bỏ qua.
INSERT INTO "doc_counter" ("htx_id", "kind", "year", "last")
SELECT "htx_id", 'TV', 0, max(substring("code" FROM 4)::int)
FROM "staff_profile"
WHERE "code" ~ '^TV-\d{1,9}$' -- tối đa 9 chữ số để ép kiểu int không tràn
GROUP BY "htx_id"
ON CONFLICT ("htx_id", "kind", "year") DO UPDATE SET "last" = GREATEST("doc_counter"."last", EXCLUDED."last");
