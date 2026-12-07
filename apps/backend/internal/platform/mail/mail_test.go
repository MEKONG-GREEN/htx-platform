package mail

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"testing"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/config"
)

func TestDisabledDoesNotPretendToSend(t *testing.T) {
	s, err := NewSMTP(config.Mail{})
	if err != nil {
		t.Fatal(err)
	}
	if s.Enabled() {
		t.Fatal("không có SMTP_HOST thì phải tắt")
	}
	if err := s.Send(context.Background(), Message{To: "a@example.vn", Subject: "x", Body: "y"}); !errors.Is(err, ErrDisabled) {
		t.Errorf("err = %v, muốn ErrDisabled", err)
	}
}

func TestBuildEncodesVietnamese(t *testing.T) {
	from := &mail.Address{Name: "HTX", Address: "no-reply@example.vn"}
	to := &mail.Address{Address: "can-bo@example.vn"}
	raw, err := build(from, to, Message{Subject: "Mã xác nhận", Body: "Mã của bạn: 123456\nHiệu lực 5 phút."})
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	for _, want := range []string{"Subject: =?utf-8?q?", "Content-Transfer-Encoding: quoted-printable", "123456", "@example.vn>\r\n"} {
		if !strings.Contains(s, want) {
			t.Errorf("thiếu %q trong:\n%s", want, s)
		}
	}
	if _, err := build(from, to, Message{Subject: "a\r\nBcc: x@y.z"}); err == nil {
		t.Error("tiêu đề có xuống dòng phải bị chặn (chèn header)")
	}
}
