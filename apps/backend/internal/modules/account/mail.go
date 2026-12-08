package account

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/mail"
)

const sendMailTimeout = 30 * time.Second

// tempPasswordEmail là email mật khẩu tạm khi công tắc OTP Bật (FN-07 B5, FN-08 B3).
func tempPasswordEmail(to, fullName, phone, password string) mail.Message {
	return mail.Message{
		To:      to,
		Subject: "Tài khoản App HTX của bạn",
		Body: "Chào " + fullName + ",\n\n" +
			"Quản trị viên đã tạo hoặc đặt lại tài khoản App HTX cho bạn.\n" +
			"Tên đăng nhập: " + phone + "\n" +
			"Mật khẩu tạm: " + password + "\n\n" +
			"Lần đầu đăng nhập, app sẽ yêu cầu bạn đặt mật khẩu mới.\n" +
			"Nếu bạn không biết về tài khoản này, hãy báo cho quản trị viên.\n",
	}
}

// sendTempPassword gửi email mật khẩu tạm sau khi transaction đã commit, ghi lại kết quả để Admin gửi lại khi
// thất bại (FN-07 ngoại lệ). Không ghi email, mật khẩu vào log.
// TODO(ADR 0007 bước 4): chuyển sang job outbox khi có worker.
func (s *service) sendTempPassword(ctx context.Context, userID uuid.UUID, msg mail.Message) bool {
	sent := false
	if s.mailer.Enabled() {
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sendMailTimeout)
		err := s.mailer.Send(sctx, msg)
		cancel()
		if err != nil {
			s.logger.ErrorContext(ctx, "gửi email mật khẩu tạm thất bại", "user_id", userID, "err", err)
		} else {
			sent = true
		}
	} else {
		s.logger.WarnContext(ctx, "chưa cấu hình SMTP, không gửi được email mật khẩu tạm", "user_id", userID)
	}
	if err := s.repo.recordEmailResult(context.WithoutCancel(ctx), userID, sent, s.now()); err != nil {
		s.logger.ErrorContext(ctx, "ghi kết quả gửi email thất bại", "user_id", userID, "err", err)
	}
	return sent
}
