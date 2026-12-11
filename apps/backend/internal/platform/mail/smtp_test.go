package mail

import (
	"bufio"
	"context"
	"errors"
	"net"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/config"
)

// stubSMTP là máy chủ SMTP giả trên 127.0.0.1: trả lời theo kịch bản, ghi lại lệnh và nội dung DATA.
// fail[cmd] đổi câu trả lời của một lệnh (MAIL, RCPT, DATA, AUTH, ".", hoặc "greeting") thành mã lỗi để kiểm nhánh lỗi.
type stubSMTP struct {
	t        *testing.T
	ln       net.Listener
	auth     bool
	greeting string
	fail     map[string]string

	mu   sync.Mutex
	cmds []string
	data string
	done chan struct{}
}

func newStub(t *testing.T, auth bool, fail map[string]string) *stubSMTP {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	greeting := "220 stub ESMTP"
	if g, ok := fail["greeting"]; ok {
		greeting = g
	}
	s := &stubSMTP{t: t, ln: ln, auth: auth, greeting: greeting, fail: fail, done: make(chan struct{})}
	t.Cleanup(func() { _ = ln.Close() })
	go s.serve()
	return s
}

func (s *stubSMTP) port() int { return s.ln.Addr().(*net.TCPAddr).Port }

func (s *stubSMTP) cfg(username string) config.Mail {
	return config.Mail{Host: "127.0.0.1", Port: s.port(), From: "HTX <no-reply@example.vn>", Username: username, Password: "mat-khau-gia"}
}

func (s *stubSMTP) serve() {
	defer close(s.done)
	conn, err := s.ln.Accept()
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	r := bufio.NewReader(conn)
	reply := func(line string) bool {
		_, err := conn.Write([]byte(line + "\r\n"))
		return err == nil
	}
	if !reply(s.greeting) || strings.HasPrefix(s.greeting, "5") {
		return
	}
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		verb := strings.ToUpper(strings.SplitN(line, " ", 2)[0])
		if i := strings.IndexByte(verb, ':'); i >= 0 {
			verb = verb[:i]
		}
		s.mu.Lock()
		s.cmds = append(s.cmds, verb)
		s.mu.Unlock()
		if f, ok := s.fail[verb]; ok {
			reply(f)
			continue
		}
		switch verb {
		case "EHLO":
			if s.auth {
				reply("250-stub")
				reply("250 AUTH PLAIN")
			} else {
				reply("250 stub")
			}
		case "HELO", "MAIL", "RCPT", "RSET", "NOOP":
			reply("250 OK")
		case "AUTH":
			reply("235 OK")
		case "DATA":
			reply("354 go")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				b.WriteString(l)
			}
			s.mu.Lock()
			s.data = b.String()
			s.mu.Unlock()
			if f, ok := s.fail["."]; ok {
				reply(f)
			} else {
				reply("250 queued")
			}
		case "QUIT":
			reply("221 bye")
			return
		default:
			reply("502 unknown")
		}
	}
}

func (s *stubSMTP) result() ([]string, string) {
	<-s.done
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cmds, s.data
}

func TestSendDeliversThroughSMTP(t *testing.T) {
	for _, tc := range []struct {
		name     string
		username string
		wantAuth bool
	}{
		{"không đăng nhập", "", false},
		{"có đăng nhập", "nguoi-gui", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := newStub(t, tc.wantAuth, nil)
			s, err := NewSMTP(stub.cfg(tc.username))
			if err != nil {
				t.Fatal(err)
			}
			if !s.Enabled() {
				t.Fatal("có SMTP_HOST thì phải bật")
			}
			err = s.Send(context.Background(), Message{To: "can-bo@example.vn", Subject: "Mã xác nhận", Body: "Mã: 123456"})
			if err != nil {
				t.Fatalf("Send: %v", err)
			}
			cmds, data := stub.result()
			if got := strings.Join(cmds, ","); strings.Contains(got, "AUTH") != tc.wantAuth {
				t.Errorf("lệnh = %s, muốn AUTH = %v", got, tc.wantAuth)
			}
			msg, err := mail.ReadMessage(strings.NewReader(data))
			if err != nil {
				t.Fatalf("đọc email: %v", err)
			}
			if to := msg.Header.Get("To"); to != "<can-bo@example.vn>" {
				t.Errorf("To = %q", to)
			}
			if !strings.Contains(data, "123456") {
				t.Errorf("thiếu nội dung trong:\n%s", data)
			}
		})
	}
}

func TestSendErrors(t *testing.T) {
	for _, tc := range []struct {
		name     string
		auth     bool
		username string
		fail     map[string]string
		want     string
	}{
		{"đăng nhập bị từ chối", true, "nguoi-gui", map[string]string{"AUTH": "535 bad"}, "đăng nhập SMTP"},
		{"MAIL FROM bị từ chối", false, "", map[string]string{"MAIL": "550 no"}, "MAIL FROM"},
		{"RCPT TO bị từ chối", false, "", map[string]string{"RCPT": "550 no"}, "RCPT TO"},
		{"DATA bị từ chối", false, "", map[string]string{"DATA": "554 no"}, "DATA"},
		{"kết thúc DATA bị từ chối", false, "", map[string]string{".": "554 no"}, "kết thúc DATA"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := newStub(t, tc.auth, tc.fail)
			s, err := NewSMTP(stub.cfg(tc.username))
			if err != nil {
				t.Fatal(err)
			}
			err = s.Send(context.Background(), Message{To: "can-bo@example.vn", Subject: "x", Body: "y"})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, muốn chứa %q", err, tc.want)
			}
			if strings.Contains(err.Error(), "can-bo@example.vn") {
				t.Errorf("lỗi lộ địa chỉ người nhận: %v", err)
			}
		})
	}
}

func TestSendGreetingRejected(t *testing.T) {
	stub := newStub(t, false, map[string]string{"greeting": "554 go away"})
	s, err := NewSMTP(stub.cfg(""))
	if err != nil {
		t.Fatal(err)
	}
	err = s.Send(context.Background(), Message{To: "can-bo@example.vn", Subject: "x", Body: "y"})
	if err == nil || !strings.Contains(err.Error(), "chào SMTP") {
		t.Fatalf("err = %v, muốn lỗi chào SMTP", err)
	}
}

func TestSendConnectFails(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	s, err := NewSMTP(config.Mail{Host: "127.0.0.1", Port: port, From: "no-reply@example.vn"})
	if err != nil {
		t.Fatal(err)
	}
	err = s.Send(context.Background(), Message{To: "can-bo@example.vn", Subject: "x"})
	if err == nil || !strings.Contains(err.Error(), "kết nối SMTP") {
		t.Fatalf("err = %v, muốn lỗi kết nối (cổng %s)", err, strconv.Itoa(port))
	}
}

func TestSendRejectsBadInputBeforeConnecting(t *testing.T) {
	// Cổng 1 không có máy chủ: nếu Send kết nối thì lỗi sẽ là "kết nối SMTP", không phải lỗi kiểm tra.
	s, err := NewSMTP(config.Mail{Host: "127.0.0.1", Port: 1, From: "no-reply@example.vn"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		m    Message
		want string
	}{
		{"địa chỉ sai", Message{To: "khong-phai-email", Subject: "x"}, "người nhận không hợp lệ"},
		{"tiêu đề chèn header", Message{To: "a@example.vn", Subject: "x\nBcc: b@example.vn"}, "tiêu đề có xuống dòng"},
		{"tên tệp có ngoặc kép", Message{To: "a@example.vn", Subject: "x",
			Attachments: []Attachment{{Name: `a".pdf`, ContentType: "application/pdf"}}}, "tên tệp đính kèm"},
		{"kiểu tệp có xuống dòng", Message{To: "a@example.vn", Subject: "x",
			Attachments: []Attachment{{Name: "a.pdf", ContentType: "application/pdf\r\nX: y"}}}, "tên tệp đính kèm"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := s.Send(context.Background(), tc.m)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, muốn chứa %q", err, tc.want)
			}
		})
	}
}

func TestNewSMTPRejectsBadFrom(t *testing.T) {
	_, err := NewSMTP(config.Mail{Host: "127.0.0.1", Port: 25, From: "không hợp lệ"})
	if err == nil {
		t.Fatal("SMTP_FROM sai phải báo lỗi lúc khởi động")
	}
}

func TestBuildLongAttachmentWrapsAt76(t *testing.T) {
	from := &mail.Address{Address: "no-reply"}
	to := &mail.Address{Address: "a@example.vn"}
	raw, err := build(from, to, Message{Subject: "x", Body: "y",
		Attachments: []Attachment{{Name: "Hợp đồng.pdf", ContentType: "application/pdf", Data: make([]byte, 500)}}})
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	if !strings.Contains(s, "@localhost>") {
		t.Error("From không có @ thì Message-ID dùng localhost")
	}
	// Phần base64 (500 byte = 668 ký tự) phải ngắt dòng 76 ký tự (RFC 2045).
	b64 := regexp.MustCompile(`^[A-Za-z0-9+/=]+$`)
	var lines int
	for _, line := range strings.Split(s, "\r\n") {
		if !b64.MatchString(line) || len(line) < 20 {
			continue
		}
		lines++
		if len(line) > 76 {
			t.Errorf("dòng base64 dài %d > 76", len(line))
		}
	}
	if lines < 9 {
		t.Errorf("tệp 500 byte phải ngắt thành ít nhất 9 dòng base64, có %d", lines)
	}
	if !strings.Contains(s, "=?utf-8?q?") {
		t.Error("tên tệp tiếng Việt phải mã hóa RFC 2047")
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("hỏng") }

func TestWriteQPPropagatesError(t *testing.T) {
	if err := writeQP(failWriter{}, strings.Repeat("a", 200)); err == nil {
		t.Fatal("ghi lỗi phải trả lỗi")
	}
}
