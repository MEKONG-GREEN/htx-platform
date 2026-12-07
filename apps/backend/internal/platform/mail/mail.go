// Package mail gửi email qua SMTP (BRD v1.8: OTP, mật khẩu tạm gửi qua email, không dùng SMS).
//
// Chỉ gọi ngoài transaction. Khi có worker đọc outbox (ADR 0007, bước 4), việc gửi chuyển sang job outbox.
package mail

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/config"
)

// ErrDisabled là chưa cấu hình SMTP: không gửi, không báo đã gửi giả.
var ErrDisabled = errors.New("mail: chưa cấu hình SMTP")

// Message là một email chữ thường (text/plain UTF-8).
type Message struct {
	To      string
	Subject string
	Body    string
}

// Sender gửi email.
type Sender interface {
	Enabled() bool
	Send(ctx context.Context, m Message) error
}

// sendTimeout giới hạn cả phiên SMTP.
const sendTimeout = 20 * time.Second

// SMTP gửi email qua máy chủ SMTP; dùng STARTTLS khi máy chủ hỗ trợ.
type SMTP struct {
	cfg  config.Mail
	from *mail.Address
}

// NewSMTP tạo bộ gửi từ cấu hình. Cấu hình tắt (không có SMTP_HOST) thì Send trả ErrDisabled.
func NewSMTP(cfg config.Mail) (*SMTP, error) {
	s := &SMTP{cfg: cfg}
	if !cfg.Enabled() {
		return s, nil
	}
	from, err := mail.ParseAddress(cfg.From)
	if err != nil {
		return nil, errors.New("mail: SMTP_FROM không hợp lệ")
	}
	s.from = from
	return s, nil
}

// Enabled cho biết đã cấu hình SMTP.
func (s *SMTP) Enabled() bool { return s.cfg.Enabled() }

// Send gửi một email. Lỗi không chứa địa chỉ người nhận hay nội dung (có OTP).
func (s *SMTP) Send(ctx context.Context, m Message) error {
	if !s.Enabled() {
		return ErrDisabled
	}
	to, err := mail.ParseAddress(m.To)
	if err != nil {
		return errors.New("mail: địa chỉ người nhận không hợp lệ")
	}
	raw, err := build(s.from, to, m)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	addr := net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.Port))
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("mail: kết nối SMTP: %w", err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	c, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("mail: chào SMTP: %w", err)
	}
	defer func() { _ = c.Close() }()

	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: s.cfg.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("mail: STARTTLS: %w", err)
		}
	}
	if s.cfg.Username != "" {
		// PlainAuth của net/smtp từ chối gửi mật khẩu khi chưa TLS (trừ localhost).
		if err := c.Auth(smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.cfg.Host)); err != nil {
			return fmt.Errorf("mail: đăng nhập SMTP: %w", err)
		}
	}
	if err := c.Mail(s.from.Address); err != nil {
		return fmt.Errorf("mail: MAIL FROM: %w", err)
	}
	if err := c.Rcpt(to.Address); err != nil {
		return fmt.Errorf("mail: RCPT TO: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("mail: DATA: %w", err)
	}
	if _, err := w.Write(raw); err != nil {
		return fmt.Errorf("mail: ghi nội dung: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mail: kết thúc DATA: %w", err)
	}
	return c.Quit()
}

// build dựng email MIME: tiêu đề mã hóa RFC 2047, thân quoted-printable UTF-8.
func build(from, to *mail.Address, m Message) ([]byte, error) {
	if strings.ContainsAny(m.Subject, "\r\n") {
		return nil, errors.New("mail: tiêu đề có xuống dòng")
	}
	host := "localhost"
	if _, h, ok := strings.Cut(from.Address, "@"); ok {
		host = h
	}
	var b bytes.Buffer
	header := func(k, v string) { b.WriteString(k + ": " + v + "\r\n") }
	header("From", from.String())
	header("To", to.String())
	header("Subject", mime.QEncoding.Encode("utf-8", m.Subject))
	header("Date", time.Now().UTC().Format(time.RFC1123Z))
	header("Message-ID", "<"+uuid.Must(uuid.NewV7()).String()+"@"+host+">")
	header("MIME-Version", "1.0")
	header("Content-Type", `text/plain; charset="utf-8"`)
	header("Content-Transfer-Encoding", "quoted-printable")
	b.WriteString("\r\n")
	qp := quotedprintable.NewWriter(&b)
	if _, err := qp.Write([]byte(strings.ReplaceAll(m.Body, "\n", "\r\n"))); err != nil {
		return nil, fmt.Errorf("mail: mã hóa nội dung: %w", err)
	}
	if err := qp.Close(); err != nil {
		return nil, fmt.Errorf("mail: mã hóa nội dung: %w", err)
	}
	return b.Bytes(), nil
}
