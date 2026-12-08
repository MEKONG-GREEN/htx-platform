package mail

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"mime/multipart"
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

// FN-21: bản hợp đồng PDF gửi kèm email; email đọc lại được bằng net/mail và multipart.
func TestBuildAttachment(t *testing.T) {
	from := &mail.Address{Name: "HTX", Address: "no-reply@example.vn"}
	to := &mail.Address{Address: "ben-mua@example.vn"}
	pdf := []byte("%PDF-1.4 bản thử")
	raw, err := build(from, to, Message{Subject: "Hợp đồng HD-0001", Body: "Bản hợp đồng có chữ ký.",
		Attachments: []Attachment{{Name: "HD-0001.pdf", ContentType: "application/pdf", Data: pdf}}})
	if err != nil {
		t.Fatal(err)
	}
	msg, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	mt, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/mixed" {
		t.Fatalf("Content-Type = %q, %v", mt, err)
	}
	r := multipart.NewReader(msg.Body, params["boundary"])
	text, err := r.NextPart()
	if err != nil || !strings.HasPrefix(text.Header.Get("Content-Type"), "text/plain") {
		t.Fatalf("phần chữ: %v", err)
	}
	file, err := r.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	if file.FileName() != "HD-0001.pdf" {
		t.Errorf("tên tệp = %q", file.FileName())
	}
	b, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, file))
	if err != nil || string(b) != string(pdf) {
		t.Errorf("nội dung tệp = %q, %v", b, err)
	}
	if _, err := build(from, to, Message{Subject: "x", Attachments: []Attachment{{Name: "a\r\nb.pdf", ContentType: "application/pdf"}}}); err == nil {
		t.Error("tên tệp có xuống dòng phải bị chặn")
	}
}
