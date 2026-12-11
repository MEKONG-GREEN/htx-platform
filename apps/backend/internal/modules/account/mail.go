package account

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/mail"
)

const (
	sendMailTimeout = 30 * time.Second
	// mailWorkers là số email mật khẩu tạm gửi cùng lúc (tạo hàng loạt, đặt lại nhiều tài khoản).
	mailWorkers = 8
	// defaultMailWait là thời gian request chờ kết quả gửi email; quá thì trả lời ngay, email còn lại gửi tiếp ở nền và
	// ghi kết quả vào tài khoản. Nhỏ hơn nhiều WriteTimeout 60 giây của API (cộng thời gian băm, ghi DB, tạo file).
	defaultMailWait = 20 * time.Second
)

// mailStatus là kết quả gửi một email mật khẩu tạm lúc trả lời request.
type mailStatus int

const (
	mailFailed mailStatus = iota
	mailSent
	// mailPending: chưa xong khi hết thời gian chờ, vẫn đang gửi ở nền.
	mailPending
)

// tempMail là email mật khẩu tạm gửi cho tài khoản userID.
type tempMail struct {
	userID uuid.UUID
	msg    mail.Message
}

// sendTempPasswords gửi các email song song (tối đa mailWorkers cùng lúc) và chờ tối đa s.mailWait: request tạo hàng
// loạt 500 tài khoản không chờ SMTP chậm lần lượt từng dòng tới quá WriteTimeout (mất file kết quả dù tài khoản đã
// tạo). Email chưa xong khi hết thời gian chờ là mailPending, vẫn gửi tiếp ở nền và ghi kết quả (sendTempPassword).
func (s *service) sendTempPasswords(ctx context.Context, mails []tempMail) []mailStatus {
	out := make([]mailStatus, len(mails))
	for i := range out {
		out[i] = mailPending
	}
	if len(mails) == 0 {
		return out
	}
	type result struct {
		i    int
		sent bool
	}
	// Đủ chỗ cho mọi kết quả: email gửi xong sau khi request đã trả lời không bị kẹt.
	done := make(chan result, len(mails))
	bg := context.WithoutCancel(ctx)
	go func() {
		slots := make(chan struct{}, mailWorkers)
		for i, m := range mails {
			slots <- struct{}{}
			go func() {
				defer func() { <-slots }()
				done <- result{i: i, sent: s.sendTempPassword(bg, m.userID, m.msg)}
			}()
		}
	}()
	wait := time.NewTimer(s.mailWait)
	defer wait.Stop()
	for range mails {
		select {
		case r := <-done:
			out[r.i] = mailFailed
			if r.sent {
				out[r.i] = mailSent
			}
		case <-wait.C:
			s.logger.WarnContext(ctx, "hết thời gian chờ gửi email mật khẩu tạm, gửi tiếp ở nền", "total", len(mails))
			return out
		}
	}
	return out
}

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
