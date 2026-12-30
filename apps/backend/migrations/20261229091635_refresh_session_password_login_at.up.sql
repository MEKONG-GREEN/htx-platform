-- Mốc đăng nhập bằng mật khẩu của từng phiên, giữ nguyên qua các lần làm mới token. Đổi mật khẩu tạm không cần nhập
-- lại chỉ khi chính phiên đang gọi vừa đăng nhập bằng mật khẩu (trong 30 phút); mốc đăng nhập của tài khoản không đủ, vì
-- phiên cũ làm mới token sau khi Admin bắt đổi mật khẩu cũng mang cờ phải đổi. Phiên có trước cột này không biết mốc:
-- coi như đăng nhập đã cũ (phải nhập mật khẩu hiện tại hoặc đăng nhập lại).
ALTER TABLE "refresh_session" ADD COLUMN "password_login_at" TIMESTAMPTZ(3);
