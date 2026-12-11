-- Bỏ "module lõi luôn bật" (BR-06 FN-06) theo thiết kế WebThemHTX/WebSuaHTX: Admin tắt được cả 10 module,
-- chỉ cần bật ít nhất một module (kiểm ở service).
ALTER TABLE "htx_module" DROP CONSTRAINT "htx_module_core_check";
