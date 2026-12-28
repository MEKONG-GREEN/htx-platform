-- Tìm không phân biệt dấu và hoa thường: "giong" ra "Giống lúa". Dùng cho ô tìm kiếm, cả hai vế: search_fold(cột) LIKE search_fold(mẫu).
CREATE FUNCTION "search_fold"("s" TEXT) RETURNS TEXT
LANGUAGE sql IMMUTABLE PARALLEL SAFE
AS $$ SELECT lower(translate(regexp_replace(normalize("s", NFD), '[\u0300-\u036f]', '', 'g'), 'đĐ', 'dd')) $$;
