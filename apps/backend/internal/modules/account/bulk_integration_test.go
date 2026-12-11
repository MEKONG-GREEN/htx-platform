//go:build integration

package account_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/mail"
)

var bulkHeader = []string{"Họ tên", "SĐT", "Email", "Vai trò", "Mã HTX (số ĐKKD)", "Chức vụ"}

// xlsx tạo file Excel một sheet với tên sheet và các dòng cho trước.
func xlsx(t *testing.T, sheet string, rows [][]string) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		t.Fatal(err)
	}
	for i, r := range rows {
		vals := make([]any, len(r))
		for j, v := range r {
			vals[j] = v
		}
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		if err := f.SetSheetRow(sheet, cell, &vals); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func readXlsx(t *testing.T, file []byte, sheet string) [][]string {
	t.Helper()
	f, err := excelize.OpenReader(bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rows, err := f.GetRows(sheet)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func (e *env) upload(path string, file []byte) resp {
	e.t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", "tai-khoan.xlsx")
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := part.Write(file); err != nil {
		e.t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		e.t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+e.admin)
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return resp{code: rec.Code, body: rec.Body.Bytes()}
}

func (e *env) bulkCreate(file []byte) api.BulkResult {
	e.t.Helper()
	r := e.upload("/v1/admin/accounts/bulk", file)
	if r.code != http.StatusOK {
		e.t.Fatalf("bulk: %d %s", r.code, r.body)
	}
	var out api.BulkResult
	if err := json.Unmarshal(r.body, &out); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func staffRow(i int) []string {
	return []string{fmt.Sprintf("Cán bộ %03d", i), fmt.Sprintf("0913%06d", i), "", "Cán bộ HTX", "dk-a", "Thủ kho"}
}

func (e *env) userID(phone string) uuid.UUID {
	e.t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM "user" WHERE phone = $1`, phone).Scan(&id); err != nil {
		e.t.Fatalf("không thấy tài khoản %s: %v", phone, err)
	}
	return id
}

// FN-08 AC-02: OTP Tắt, file 100 dòng → không gửi email nào, cả 100 tài khoản đăng nhập được bằng mật khẩu trong
// file kết quả (BR-06), mật khẩu tạm: lần đầu phải đổi.
func TestFN08AC02BulkWithOtpOffNoEmailAndPasswordsWork(t *testing.T) {
	e := setup(t)
	e.setOtp(false)
	rows := [][]string{bulkHeader}
	for i := 1; i <= 100; i++ {
		rows = append(rows, staffRow(i))
	}
	out := e.bulkCreate(xlsx(t, "Tài khoản", rows))
	if out.Total != 100 || out.Created != 100 || out.EmailsSent != 0 || len(out.Errors) != 0 || out.ErrorFile != nil {
		t.Fatalf("kết quả = %+v", out)
	}
	if len(e.mailer.sent) != 0 {
		t.Errorf("đã gửi %d email khi OTP Tắt", len(e.mailer.sent))
	}
	result := readXlsx(t, *out.ResultFile, "Kết quả")
	if len(result) != 101 || result[0][5] != "Mật khẩu" {
		t.Fatalf("file kết quả: %d dòng, đầu %v", len(result), result[0])
	}
	for _, line := range result[1:] {
		id := e.userID(line[2])
		if !e.passwordWorks(id, line[5]) {
			t.Fatalf("mật khẩu trong file kết quả không dùng được cho %s", line[2])
		}
	}
	var mustChange, storekeeper int
	if err := e.pool.QueryRow(context.Background(), `
SELECT count(*) FILTER (WHERE u.must_change_password), count(*) FILTER (WHERE m.position = 'storekeeper')
FROM "user" u JOIN membership m ON m.user_id = u.id WHERE u.phone LIKE '0913%'`).Scan(&mustChange, &storekeeper); err != nil {
		t.Fatal(err)
	}
	if mustChange != 100 || storekeeper != 100 { // mật khẩu tạm: lần đầu phải đổi
		t.Errorf("bắt đổi mật khẩu = %d, thủ kho = %d", mustChange, storekeeper)
	}
}

// FN-08 AC-04: file có dòng trùng SĐT vẫn tạo được các dòng hợp lệ và trả danh sách dòng lỗi kèm lý do.
func TestFN08AC04BulkDuplicatePhoneKeepsValidRows(t *testing.T) {
	e := setup(t)
	e.setOtp(false)
	rows := [][]string{
		bulkHeader,
		staffRow(1),
		{"Trùng hệ thống", "0900000102", "", "Cán bộ HTX", "DK-A", "Kế toán"},
		staffRow(2),
		{"Trùng trong file", "0913000001", "", "Cán bộ HTX", "DK-A", ""},
		{"Sai mã HTX", "0913000009", "", "Quản lý HTX", "DK-ZZ", ""},
		{"Thiếu vai trò", "0913000010", "", "", "DK-A", ""},
		{"SĐT sai", "0000000000", "", "Admin", "", ""},
		{"Admin mới", "0913000012", "", "Admin", "", ""},
	}
	out := e.bulkCreate(xlsx(t, "Tài khoản", rows))
	if out.Total != 8 || out.Created != 3 || len(out.Errors) != 5 {
		t.Fatalf("kết quả = %+v", out)
	}
	want := map[int]string{
		3: "Số này đã là người dùng Cán bộ A (HTX HTX Thử A)",
		5: "SĐT trùng với dòng 2",
		6: "Mã HTX không tồn tại",
		7: "Chọn một vai trò",
	}
	for _, er := range out.Errors {
		if w, ok := want[er.Row]; ok && er.Message != w {
			t.Errorf("dòng %d: %q, muốn %q", er.Row, er.Message, w)
		}
	}
	if out.Errors[1].Phone != "091****001" {
		t.Errorf("SĐT dòng lỗi chưa che: %q", out.Errors[1].Phone)
	}
	errRows := readXlsx(t, *out.ErrorFile, "Dòng lỗi")
	if len(errRows) != 6 || errRows[0][len(errRows[0])-1] != "Lý do" {
		t.Errorf("file dòng lỗi = %v", errRows)
	}
	var exports int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE action = 'access.export' AND user_id = $1`, adminID).Scan(&exports); err != nil || exports != 1 {
		t.Errorf("nhật ký xuất file = %d, %v", exports, err)
	}
}

// FN-08 B3, B4: OTP Bật thì dòng thiếu email là dòng lỗi, dòng đủ email được gửi mật khẩu tạm.
func TestBulkWithOtpOnSendsEmails(t *testing.T) {
	e := setup(t)
	rows := [][]string{bulkHeader, staffRow(1), staffRow(2)}
	rows[2][2] = "can.bo.2@example.vn"
	out := e.bulkCreate(xlsx(t, "Tài khoản", rows))
	if out.Created != 1 || out.EmailsSent != 1 || len(out.Errors) != 1 || len(e.mailer.sent) != 1 {
		t.Fatalf("kết quả = %+v, email = %d", out, len(e.mailer.sent))
	}
	result := readXlsx(t, *out.ResultFile, "Kết quả")
	if result[0][5] != "Email mật khẩu tạm" || result[1][5] != "Đã gửi" {
		t.Errorf("file kết quả khi OTP Bật không được có mật khẩu: %v", result)
	}
}

// FN-08 ngoại lệ "File sai mẫu → từ chối cả file", BR-08 tối đa 500 dòng; kiểm trước khi tạo không ghi gì.
func TestBulkRejectsWholeFileAndCheckWritesNothing(t *testing.T) {
	e := setup(t)
	bad := map[string][]byte{
		"sai tên sheet":   xlsx(t, "Sheet", [][]string{bulkHeader, staffRow(1)}),
		"sai cột":         xlsx(t, "Tài khoản", [][]string{{"Họ tên", "Điện thoại"}, staffRow(1)}),
		"không phải xlsx": []byte("ho ten,sdt"),
		"chỉ có tiêu đề":  xlsx(t, "Tài khoản", [][]string{bulkHeader}),
	}
	tooMany := [][]string{bulkHeader}
	for i := 1; i <= 501; i++ {
		tooMany = append(tooMany, staffRow(i))
	}
	bad["501 dòng"] = xlsx(t, "Tài khoản", tooMany)
	for name, file := range bad {
		r := e.upload("/v1/admin/accounts/bulk", file)
		if r.code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, r.code, r.body)
		}
	}

	var check api.BulkCheck
	r := e.upload("/v1/admin/accounts/bulk/check", xlsx(t, "Tài khoản", [][]string{bulkHeader, staffRow(1), staffRow(1)}))
	if r.code != http.StatusOK {
		t.Fatalf("check: %d %s", r.code, r.body)
	}
	if err := json.Unmarshal(r.body, &check); err != nil {
		t.Fatal(err)
	}
	// SĐT toàn 0 và email sai tên miền bị báo lỗi ở bước kiểm, không cho nạp.
	badRow := staffRow(9)
	badRow[1], badRow[2] = "0000000000", "abc@xyz"
	rb := e.upload("/v1/admin/accounts/bulk/check", xlsx(t, "Tài khoản", [][]string{bulkHeader, badRow}))
	var badCheck api.BulkCheck
	if err := json.Unmarshal(rb.body, &badCheck); err != nil || rb.code != http.StatusOK {
		t.Fatalf("check: %d %s", rb.code, rb.body)
	}
	if badCheck.Valid != 0 || len(badCheck.Errors) != 1 ||
		!strings.Contains(badCheck.Errors[0].Message, "Số điện thoại không hợp lệ") ||
		!strings.Contains(badCheck.Errors[0].Message, "Email không hợp lệ") {
		t.Errorf("check SĐT, email sai = %+v", badCheck)
	}
	// OTP đang Bật: cả hai dòng thiếu email; dòng 3 trùng SĐT dòng 2.
	if check.Total != 2 || check.Valid != 0 || len(check.Errors) != 2 {
		t.Errorf("check = %+v", check)
	}
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM "user" WHERE phone LIKE '0913%'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("kiểm file đã tạo %d tài khoản, %v", n, err)
	}
}

// File mẫu tải về đọc lại được: đúng tiêu đề cột, có sheet hướng dẫn; chỉ Admin tải được.
func TestBulkTemplate(t *testing.T) {
	e := setup(t)
	r := e.do(http.MethodGet, "/v1/admin/accounts/bulk/template", e.admin, nil)
	if r.code != http.StatusOK {
		t.Fatalf("%d %s", r.code, r.body)
	}
	rows := readXlsx(t, r.body, "Tài khoản")
	if fmt.Sprint(rows[0]) != fmt.Sprint(bulkHeader) {
		t.Errorf("tiêu đề = %v", rows[0])
	}
	if guide := readXlsx(t, r.body, "Hướng dẫn"); len(guide) < 8 {
		t.Errorf("hướng dẫn = %v", guide)
	}
	// Cột Mã HTX chọn từ sheet Danh sách HTX ("<số ĐKKD> - <tên HTX>", xếp theo tên).
	list := readXlsx(t, r.body, "Danh sách HTX")
	if len(list) != 3 || list[1][0] != "DK-A - HTX Thử A" || list[2][0] != "DK-B - HTX Thử B" {
		t.Errorf("danh sách HTX = %v", list)
	}
	f, err := excelize.OpenReader(bytes.NewReader(r.body))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	dvs, err := f.GetDataValidations("Tài khoản")
	if err != nil {
		t.Fatal(err)
	}
	var htxList string
	for _, dv := range dvs {
		if strings.HasPrefix(dv.Sqref, "E2:") {
			htxList = dv.Formula1
		}
	}
	if !strings.Contains(htxList, "'Danh sách HTX'!$A$2:$A$3") {
		t.Errorf("danh sách chọn Mã HTX = %q", htxList)
	}
	// Mỗi cột nhập liệu có lời hướng dẫn hiện khi chọn ô.
	hints := map[string]bool{}
	for _, dv := range dvs {
		if dv.PromptTitle != nil && dv.Prompt != nil && *dv.Prompt != "" {
			hints[dv.Sqref[:1]] = true
		}
	}
	for _, col := range []string{"A", "B", "C", "D", "E", "F"} {
		if !hints[col] {
			t.Errorf("cột %s chưa có hướng dẫn nhập", col)
		}
	}
	if guide := readXlsx(t, r.body, "Hướng dẫn"); !strings.Contains(fmt.Sprint(guide), "Ví dụ") {
		t.Errorf("hướng dẫn thiếu dòng ví dụ: %v", guide)
	}
	e.fail(http.MethodGet, "/v1/admin/accounts/bulk/template", e.manager, nil, http.StatusForbidden, shared.CodeForbidden)
}

// File mẫu cũ còn cột Mật khẩu vẫn tải lên được; mật khẩu trong file bị bỏ qua, hệ thống tạo mật khẩu tạm.
func TestBulkOldTemplatePasswordIgnored(t *testing.T) {
	e := setup(t)
	e.setOtp(false)
	head := append(append([]string{}, bulkHeader...), "Mật khẩu")
	row := append(staffRow(1), "matkhau123")
	out := e.bulkCreate(xlsx(t, "Tài khoản", [][]string{head, row}))
	if out.Created != 1 {
		t.Fatalf("kết quả = %+v", out)
	}
	if e.passwordWorks(e.userID(row[1]), "matkhau123") {
		t.Error("mật khẩu trong file cũ vẫn được dùng")
	}
}

// slowMailer giữ mọi lần gửi tới khi release đóng (SMTP chậm); đếm số lần gửi cùng lúc nhiều nhất.
type slowMailer struct {
	release chan struct{}
	mu      sync.Mutex
	active  int
	peak    int
	sent    int
}

func (m *slowMailer) Enabled() bool { return true }

func (m *slowMailer) Send(context.Context, mail.Message) error {
	m.mu.Lock()
	m.active++
	m.peak = max(m.peak, m.active)
	m.mu.Unlock()
	<-m.release
	m.mu.Lock()
	m.active--
	m.sent++
	m.mu.Unlock()
	return nil
}

func (m *slowMailer) stats() (peak, sent int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.peak, m.sent
}

// SMTP chậm: tạo hàng loạt không chờ từng email lần lượt (lỗi cũ: 500 dòng × tới 30 giây vượt WriteTimeout 60 giây,
// mất file kết quả dù tài khoản đã tạo). Email gửi song song, hết thời gian chờ thì trả kết quả "Đang gửi" và gửi
// tiếp ở nền, ghi kết quả vào tài khoản.
func TestBulkWithSlowSmtpReturnsWithinWaitAndSendsInBackground(t *testing.T) {
	slow := &slowMailer{release: make(chan struct{})}
	e := setupWith(t, setupOptions{mailer: slow, mailWait: 300 * time.Millisecond})
	rows := [][]string{bulkHeader}
	for i := 1; i <= 20; i++ {
		r := staffRow(i)
		r[2] = fmt.Sprintf("can.bo.%d@example.vn", i)
		rows = append(rows, r)
	}
	start := time.Now()
	out := e.bulkCreate(xlsx(t, "Tài khoản", rows))
	if took := time.Since(start); took > 10*time.Second {
		t.Fatalf("tạo hàng loạt chờ SMTP %v", took)
	}
	if out.Created != 20 || out.EmailsSent != 0 || out.ResultFile == nil {
		t.Fatalf("kết quả = %+v", out)
	}
	result := readXlsx(t, *out.ResultFile, "Kết quả")
	if len(result) != 21 || result[1][5] != "Đang gửi, xem kết quả ở danh sách tài khoản" {
		t.Fatalf("file kết quả: %v", result)
	}
	if peak, _ := slow.stats(); peak < 2 {
		t.Errorf("email gửi lần lượt (cùng lúc nhiều nhất %d)", peak)
	}

	// SMTP trả lời: email còn lại gửi xong ở nền.
	close(slow.release)
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, sent := slow.stats(); sent == 20 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("email không gửi xong ở nền")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
