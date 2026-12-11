-- Phát hiện dùng lại refresh token chỉ khi token đã bị thay bằng token mới (xoay phiên). Token bị thu hồi vì đăng xuất,
-- đổi hoặc đặt lại mật khẩu, khóa tài khoản không phải dấu hiệu lộ token: gửi lại thì chỉ bị từ chối, không thu hồi phiên
-- mới của máy. Phiên cũ không biết lý do thu hồi: coi như không xoay (không thu hồi thêm).
ALTER TABLE "refresh_session" ADD COLUMN "rotated_at" TIMESTAMPTZ(3);
