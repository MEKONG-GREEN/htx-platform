package account

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/htx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auditlog"
	platformauth "github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/pii"
)

// Tạo tài khoản hàng loạt từ Excel (FN-08 B4, B5, BR-06, BR-08, AC-02, AC-04). File mẫu do hệ thống phát; file kết
// quả và file dòng lỗi trả về một lần trong response, server không lưu (file kết quả có mật khẩu khi OTP Tắt).

// MaxBulkRows là số dòng dữ liệu tối đa mỗi file (FN-08 BR-08).
const MaxBulkRows = 500

// MaxBulkFileBytes giới hạn dung lượng file tải lên.
const MaxBulkFileBytes = 5 << 20

const (
	sheetAccounts = "Tài khoản"
	sheetGuide    = "Hướng dẫn"
	sheetResult   = "Kết quả"
	sheetErrors   = "Dòng lỗi"
	sheetHtxList  = "Danh sách HTX"
)

// htxSep ngăn số ĐKKD với tên HTX trong danh sách chọn Mã HTX ("<số ĐKKD> - <tên HTX>"); khi đọc file chỉ lấy phần
// trước dấu này, nên gõ tay chỉ số ĐKKD vẫn được.
const htxSep = " - "

// htxCode lấy số ĐKKD từ ô Mã HTX: nhận cả "<số ĐKKD>" lẫn "<số ĐKKD> - <tên HTX>" chọn từ danh sách.
func htxCode(cell string) string {
	if i := strings.Index(cell, htxSep); i > 0 {
		return strings.TrimSpace(cell[:i])
	}
	return cell
}

// bulkHeader là các cột của file mẫu theo đúng thứ tự FN-08 B4.
// Không có cột mật khẩu: mật khẩu tạm luôn do hệ thống tạo. File cũ còn cột Mật khẩu vẫn đọc được, cột đó bị bỏ qua.
var bulkHeader = []string{"Họ tên", "SĐT", "Email", "Vai trò", "Mã HTX (số ĐKKD)", "Chức vụ"}

const (
	colName = iota
	colPhone
	colEmail
	colRole
	colHtx
	colPosition
	numCols
)

var (
	errWrongTemplate = httpx.InvalidField("file", "File không đúng mẫu. Tải file mẫu, nhập lại rồi tải lên.")
	errTooManyRows   = httpx.InvalidField("file", fmt.Sprintf("Mỗi file tối đa %d dòng", MaxBulkRows))
	errEmptyFile     = httpx.InvalidField("file", "File chưa có dòng dữ liệu nào")
)

// bulkRow là một dòng dữ liệu đọc từ file; num là số dòng trong Excel.
type bulkRow struct {
	num    int
	values [numCols]string
}

func (r bulkRow) get(col int) string { return strings.TrimSpace(r.values[col]) }

// bulkLine là kết quả kiểm một dòng: draft khi hợp lệ, msg khi lỗi.
type bulkLine struct {
	row   bulkRow
	draft draft
	msg   string
}

func roleByLabel(label string) (api.AccountRole, bool) {
	for k, v := range shared.AccountRoleLabels() {
		if strings.EqualFold(v, label) {
			return api.AccountRole(k), true
		}
	}
	return "", false
}

func positionByLabel(label string) (api.Position, bool) {
	for k, v := range shared.PositionLabels() {
		if strings.EqualFold(v, label) {
			return api.Position(k), true
		}
	}
	return "", false
}

// BulkTemplate trả file Excel mẫu: sheet nhập liệu có dòng tiêu đề cố định, hướng dẫn hiện khi chọn từng ô, danh
// sách chọn Vai trò, Mã HTX, Chức vụ; sheet Hướng dẫn (các bước, cách nhập từng cột, dòng ví dụ) và sheet Danh sách
// HTX (nguồn của danh sách chọn Mã HTX, vì danh sách dài quá giới hạn 255 ký tự của ô kiểm Excel). Không có cột mật
// khẩu: mật khẩu tạm do hệ thống tạo (FN-08 B4).
func (s *service) BulkTemplate(ctx context.Context) ([]byte, error) {
	htxs, err := s.htx.RegistrationOptions(ctx)
	if err != nil {
		return nil, err
	}
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	if err := f.SetSheetName("Sheet1", sheetAccounts); err != nil {
		return nil, fmt.Errorf("account: file mẫu: %w", err)
	}
	if err := writeRow(f, sheetAccounts, 1, bulkHeader); err != nil {
		return nil, err
	}
	if err := formatAccountsSheet(f); err != nil {
		return nil, err
	}
	roles := make([]string, 0, 3)
	for _, r := range []string{"manager", "staff", "admin"} {
		roles = append(roles, shared.AccountRoleLabels()[r])
	}
	positions := make([]string, 0, len(shared.Positions()))
	for _, p := range shared.Positions() {
		positions = append(positions, shared.PositionLabels()[p])
	}
	if err := addInputHints(f, roles, positions); err != nil {
		return nil, err
	}
	if err := addHtxList(f, htxs); err != nil {
		return nil, err
	}
	if err := addGuide(f, roles, positions, htxs); err != nil {
		return nil, err
	}
	return save(f)
}

// formatAccountsSheet: SĐT để dạng chữ cho Excel không bỏ số 0 đầu, cột đủ rộng, tiêu đề đậm và cố định khi cuộn.
func formatAccountsSheet(f *excelize.File) error {
	text, err := f.NewStyle(&excelize.Style{NumFmt: 49})
	if err != nil {
		return fmt.Errorf("account: file mẫu: %w", err)
	}
	if err := f.SetColStyle(sheetAccounts, "B", text); err != nil {
		return fmt.Errorf("account: file mẫu: %w", err)
	}
	head, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return fmt.Errorf("account: file mẫu: %w", err)
	}
	last, err := excelize.ColumnNumberToName(numCols)
	if err != nil {
		return fmt.Errorf("account: file mẫu: %w", err)
	}
	if err := f.SetCellStyle(sheetAccounts, "A1", last+"1", head); err != nil {
		return fmt.Errorf("account: file mẫu: %w", err)
	}
	for col, width := range map[string]float64{"A": 24, "B": 14, "C": 28, "D": 14, "E": 36, "F": 18} {
		if err := f.SetColWidth(sheetAccounts, col, col, width); err != nil {
			return fmt.Errorf("account: file mẫu: %w", err)
		}
	}
	panes := &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}
	if err := f.SetPanes(sheetAccounts, panes); err != nil {
		return fmt.Errorf("account: file mẫu: %w", err)
	}
	return nil
}

// inputHint là ô kiểm của một cột nhập liệu: lời hướng dẫn hiện khi chọn ô và luật Excel tự chặn khi nhập sai.
type inputHint struct {
	col, title, msg string
	set             func(*excelize.DataValidation) error
}

func textLength(minLen, maxLen int) func(*excelize.DataValidation) error {
	op := excelize.DataValidationOperatorBetween
	if minLen == maxLen {
		op = excelize.DataValidationOperatorEqual
	}
	return func(dv *excelize.DataValidation) error {
		return dv.SetRange(minLen, maxLen, excelize.DataValidationTypeTextLength, op)
	}
}

func dropList(list []string) func(*excelize.DataValidation) error {
	return func(dv *excelize.DataValidation) error { return dv.SetDropList(list) }
}

// addInputHints gắn ô kiểm cho các cột Họ tên, SĐT, Email, Vai trò, Chức vụ: Excel hiện lời hướng dẫn khi chọn ô và
// báo khi nhập sai (SĐT không đủ 10 ký tự, Vai trò, Chức vụ ngoài danh sách). Server vẫn kiểm lại mọi dòng.
func addInputHints(f *excelize.File, roles, positions []string) error {
	hints := []inputHint{
		{"A", "Họ tên", "Bắt buộc. Họ và tên đầy đủ, tối đa 200 ký tự.", textLength(1, 200)},
		{"B", "SĐT", "Bắt buộc. 10 số, đầu số di động 03, 05, 07, 08, 09 (vd 0912345678). Là tên đăng nhập app; mỗi SĐT một tài khoản.", textLength(10, 10)},
		{"C", "Email", "Bắt buộc khi công tắc OTP Bật (nhận mật khẩu tạm). Dạng ten@tenmien.vn.", textLength(0, 254)},
		{"D", "Vai trò", "Bắt buộc. Chọn trong danh sách: " + strings.Join(roles, ", ") + ".", dropList(roles)},
		{"F", "Chức vụ", "Chỉ với Cán bộ HTX, chọn trong danh sách. Quản lý HTX, Admin để trống.", dropList(positions)},
	}
	for _, h := range hints {
		dv := excelize.NewDataValidation(true)
		dv.Sqref = fmt.Sprintf("%s2:%s%d", h.col, h.col, MaxBulkRows+1)
		if err := h.set(dv); err != nil {
			return fmt.Errorf("account: file mẫu: %w", err)
		}
		dv.SetInput(h.title, h.msg)
		dv.SetError(excelize.DataValidationErrorStyleStop, h.title, "Giá trị chưa đúng. "+h.msg)
		if err := f.AddDataValidation(sheetAccounts, dv); err != nil {
			return fmt.Errorf("account: file mẫu: %w", err)
		}
	}
	return nil
}

// addHtxList ghi sheet Danh sách HTX và gắn danh sách chọn cột Mã HTX trỏ vào đó. Chưa có HTX nào thì cột Mã HTX
// chỉ có lời hướng dẫn.
func addHtxList(f *excelize.File, htxs []htx.RegistrationOption) error {
	dv := excelize.NewDataValidation(true)
	dv.Sqref = fmt.Sprintf("E2:E%d", MaxBulkRows+1)
	dv.SetInput("Mã HTX", "Bắt buộc với Quản lý HTX, Cán bộ HTX; Admin để trống. Chọn trong danh sách (sheet "+sheetHtxList+") hoặc gõ số ĐKKD.")
	if len(htxs) == 0 {
		if err := textLength(0, 200)(dv); err != nil {
			return fmt.Errorf("account: file mẫu: %w", err)
		}
		if err := f.AddDataValidation(sheetAccounts, dv); err != nil {
			return fmt.Errorf("account: file mẫu: %w", err)
		}
		return nil
	}
	if _, err := f.NewSheet(sheetHtxList); err != nil {
		return fmt.Errorf("account: file mẫu: %w", err)
	}
	if err := writeRow(f, sheetHtxList, 1, []string{"Mã HTX - Tên HTX", "Số ĐKKD", "Tên HTX"}); err != nil {
		return err
	}
	for i, h := range htxs {
		if err := writeRow(f, sheetHtxList, i+2, []string{h.Code + htxSep + h.Name, h.Code, h.Name}); err != nil {
			return err
		}
	}
	if err := f.SetColWidth(sheetHtxList, "A", "A", 48); err != nil {
		return fmt.Errorf("account: file mẫu: %w", err)
	}
	dv.SetSqrefDropList(fmt.Sprintf("'%s'!$A$2:$A$%d", sheetHtxList, len(htxs)+1))
	// Cho gõ tay số ĐKKD (không có trong danh sách chọn): chỉ nhắc, không chặn.
	dv.SetError(excelize.DataValidationErrorStyleInformation, "Mã HTX", "Không có trong danh sách. Nếu là số ĐKKD đúng thì bấm OK để giữ.")
	if err := f.AddDataValidation(sheetAccounts, dv); err != nil {
		return fmt.Errorf("account: file mẫu: %w", err)
	}
	return nil
}

// addGuide ghi sheet Hướng dẫn: các bước, cách nhập từng cột và dòng ví dụ.
func addGuide(f *excelize.File, roles, positions []string, htxs []htx.RegistrationOption) error {
	if _, err := f.NewSheet(sheetGuide); err != nil {
		return fmt.Errorf("account: file mẫu: %w", err)
	}
	exampleHtx := "1800123456" + htxSep + "HTX Ví Dụ"
	if len(htxs) > 0 {
		exampleHtx = htxs[0].Code + htxSep + htxs[0].Name
	}
	manager := shared.AccountRoleLabels()["manager"]
	staff := shared.AccountRoleLabels()["staff"]
	guide := [][]string{
		{"Các bước"},
		{"1", "Nhập mỗi tài khoản một dòng ở sheet " + sheetAccounts + ", bắt đầu từ dòng 2. Không sửa, không xóa dòng tiêu đề."},
		{"2", "Chọn một ô để xem hướng dẫn nhập của cột đó. Vai trò, Mã HTX, Chức vụ chọn bằng mũi tên trong ô."},
		{"3", "Lưu file (.xlsx), tải lên ở trang Tạo tài khoản hàng loạt rồi bấm Kiểm tra. Hệ thống báo từng dòng lỗi và lý do; sửa rồi tải lại, hoặc chỉ tạo các dòng hợp lệ."},
		{"4", "Mật khẩu tạm do hệ thống tạo. Công tắc OTP Bật: gửi qua email. Tắt: nằm trong file kết quả, chỉ tải được một lần. Lần đầu đăng nhập phải đổi mật khẩu."},
		{},
		{"Cột", "Cách nhập"},
		{"Họ tên", "Bắt buộc, tối đa 200 ký tự"},
		{"SĐT", "Bắt buộc, 10 số, đầu số di động 03, 05, 07, 08, 09. Là tên đăng nhập app; không trùng trong file và với tài khoản đã có"},
		{"Email", "Bắt buộc khi công tắc OTP Bật (nhận mật khẩu tạm); dạng ten@tenmien.vn, không trùng"},
		{"Vai trò", "Bắt buộc: " + strings.Join(roles, " / ")},
		{"Mã HTX (số ĐKKD)", "Bắt buộc với " + manager + ", " + staff + "; để trống với Admin. Chọn trong danh sách (sheet " + sheetHtxList + ") hoặc gõ số ĐKKD"},
		{"Chức vụ", "Chỉ với " + staff + ": " + strings.Join(positions, " / ") + ". Quyền module gán theo chức vụ, sửa sau ở trang HTX"},
		{"Giới hạn", fmt.Sprintf("Tối đa %d dòng mỗi file", MaxBulkRows)},
		{},
		{"Ví dụ"},
		bulkHeader,
		{"Nguyễn Văn An", "0912345678", "an.nguyen@gmail.com", manager, exampleHtx, ""},
		{"Trần Thị Bình", "0387654321", "", staff, exampleHtx, positions[0]},
	}
	for i, line := range guide {
		if err := writeRow(f, sheetGuide, i+1, line); err != nil {
			return err
		}
	}
	for col, width := range map[string]float64{"A": 20, "B": 100} {
		if err := f.SetColWidth(sheetGuide, col, col, width); err != nil {
			return fmt.Errorf("account: file mẫu: %w", err)
		}
	}
	return nil
}

func readBulk(file io.Reader) ([]bulkRow, error) {
	f, err := excelize.OpenReader(io.LimitReader(file, MaxBulkFileBytes+1))
	if err != nil {
		return nil, errWrongTemplate
	}
	defer func() { _ = f.Close() }()
	rows, err := f.GetRows(sheetAccounts)
	if err != nil || len(rows) == 0 {
		return nil, errWrongTemplate
	}
	head := rows[0]
	if len(head) < len(bulkHeader) {
		return nil, errWrongTemplate
	}
	for i, h := range bulkHeader {
		if strings.TrimSpace(head[i]) != h {
			return nil, errWrongTemplate
		}
	}
	var out []bulkRow
	for i, cells := range rows[1:] {
		r := bulkRow{num: i + 2}
		empty := true
		for c := 0; c < numCols && c < len(cells); c++ {
			r.values[c] = cells[c]
			if strings.TrimSpace(cells[c]) != "" {
				empty = false
			}
		}
		if empty {
			continue
		}
		if len(out) == MaxBulkRows {
			return nil, errTooManyRows
		}
		out = append(out, r)
	}
	if len(out) == 0 {
		return nil, errEmptyFile
	}
	return out, nil
}

// errorText đổi lỗi kiểm dữ liệu thành lý do ghi vào dòng lỗi.
func errorText(err error) (string, bool) {
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Status() >= 500 {
		return "", false
	}
	if fes, ok := ae.Details.([]api.FieldError); ok && len(fes) > 0 {
		msgs := make([]string, 0, len(fes))
		for _, fe := range fes {
			msgs = append(msgs, fe.Message)
		}
		return strings.Join(msgs, "; "), true
	}
	return ae.Code.Message(), true
}

// checkBulk kiểm từng dòng như form Thêm tài khoản, thêm kiểm trùng SĐT, email giữa các dòng trong file.
func (s *service) checkBulk(ctx context.Context, rows []bulkRow, otpOn bool) ([]bulkLine, error) {
	htxIDs, err := s.htx.IDsByRegistration(ctx)
	if err != nil {
		return nil, err
	}
	seenPhone := map[string]int{}
	seenEmail := map[string]int{}
	lines := make([]bulkLine, 0, len(rows))
	for _, r := range rows {
		line := bulkLine{row: r}
		in := api.AccountInput{FullName: r.get(colName), Phone: r.get(colPhone)}
		if e := r.get(colEmail); e != "" {
			in.Email = &e
		}
		var problems []string
		role, ok := roleByLabel(r.get(colRole))
		if !ok {
			problems = append(problems, "Chọn một vai trò")
		}
		in.Role = role
		if code := htxCode(r.get(colHtx)); code != "" && role != api.AccountRoleAdmin {
			if id, ok := htxIDs[strings.ToLower(code)]; ok {
				in.HtxId = &id
			} else {
				problems = append(problems, "Mã HTX không tồn tại")
			}
		}
		if label := r.get(colPosition); label != "" && role == api.AccountRoleStaff {
			if p, ok := positionByLabel(label); ok {
				in.Position = &p
			} else {
				problems = append(problems, "Chức vụ không hợp lệ")
			}
		}
		phone := platformauth.NormalizePhone(in.Phone)
		if n, dup := seenPhone[phone]; dup && phone != "" {
			problems = append(problems, fmt.Sprintf("SĐT trùng với dòng %d", n))
		} else {
			seenPhone[phone] = r.num
		}
		if in.Email != nil {
			if e, ok := platformauth.NormalizeEmail(*in.Email); ok {
				if n, dup := seenEmail[e]; dup {
					problems = append(problems, fmt.Sprintf("Email trùng với dòng %d", n))
				} else {
					seenEmail[e] = r.num
				}
			}
		}
		if len(problems) > 0 {
			line.msg = strings.Join(problems, "; ")
			lines = append(lines, line)
			continue
		}
		d, err := s.prepare(ctx, in, otpOn)
		if err != nil {
			msg, ok := errorText(err)
			if !ok {
				return nil, err
			}
			line.msg = msg
		}
		line.draft = d
		lines = append(lines, line)
	}
	return lines, nil
}

func rowError(l bulkLine) api.BulkRowError {
	return api.BulkRowError{
		Row: l.row.num, FullName: l.row.get(colName), Phone: pii.MaskPhone(platformauth.NormalizePhone(l.row.get(colPhone))),
		Message: l.msg,
	}
}

func (s *service) BulkCheck(ctx context.Context, file io.Reader) (api.BulkCheck, error) {
	rows, err := readBulk(file)
	if err != nil {
		return api.BulkCheck{}, err
	}
	otpOn, err := s.repo.otpEnabled(ctx)
	if err != nil {
		return api.BulkCheck{}, err
	}
	lines, err := s.checkBulk(ctx, rows, otpOn)
	if err != nil {
		return api.BulkCheck{}, err
	}
	out := api.BulkCheck{Total: len(lines), Errors: []api.BulkRowError{}}
	for _, l := range lines {
		if l.msg != "" {
			out.Errors = append(out.Errors, rowError(l))
		} else {
			out.Valid++
		}
	}
	return out, nil
}

// prehash tạo mật khẩu tạm và băm trước, song song, cho các dòng hợp lệ (commit không phải băm lần lượt từng dòng).
func prehash(lines []bulkLine) error {
	var idx []int
	var passwords []string
	for i, l := range lines {
		if l.msg != "" {
			continue
		}
		pw := l.draft.password
		if pw == "" {
			var err error
			if pw, err = platformauth.RandomPassword(); err != nil {
				return err
			}
		}
		idx = append(idx, i)
		passwords = append(passwords, pw)
	}
	hashes, err := hashPasswords(passwords)
	if err != nil {
		return err
	}
	for k, i := range idx {
		lines[i].draft.password, lines[i].draft.hash = passwords[k], hashes[k]
	}
	return nil
}

// BulkCreate tạo tài khoản cho các dòng hợp lệ; mỗi dòng một transaction để dòng lỗi không chặn dòng khác (AC-04).
func (s *service) BulkCreate(ctx context.Context, actor uuid.UUID, file io.Reader) (api.BulkResult, error) {
	rows, err := readBulk(file)
	if err != nil {
		return api.BulkResult{}, err
	}
	otpOn, err := s.repo.otpEnabled(ctx)
	if err != nil {
		return api.BulkResult{}, err
	}
	lines, err := s.checkBulk(ctx, rows, otpOn)
	if err != nil {
		return api.BulkResult{}, err
	}
	out := api.BulkResult{Total: len(lines), Errors: []api.BulkRowError{}}
	if err := prehash(lines); err != nil {
		return api.BulkResult{}, err
	}
	type created struct {
		line     bulkLine
		password string
		email    mailStatus
	}
	var done []created
	var failed []bulkLine
	for _, l := range lines {
		if l.msg == "" {
			acc, password, err := s.commit(ctx, actor, l.draft)
			if err != nil {
				msg, ok := errorText(err)
				if !ok {
					return api.BulkResult{}, err
				}
				l.msg = msg
			} else {
				l.draft.rec.id = acc.Id
				done = append(done, created{line: l, password: password})
				out.Created++
				continue
			}
		}
		failed = append(failed, l)
		out.Errors = append(out.Errors, rowError(l))
	}
	if otpOn {
		// Gửi sau khi đã tạo mọi dòng, song song và có giới hạn thời gian chờ (sendTempPasswords).
		mails := make([]tempMail, len(done))
		for i, c := range done {
			rec := c.line.draft.rec
			mails[i] = tempMail{userID: rec.id, msg: tempPasswordEmail(*rec.email, rec.fullName, rec.phone, c.password)}
		}
		for i, st := range s.sendTempPasswords(ctx, mails) {
			done[i].email = st
			if st == mailSent {
				out.EmailsSent++
			}
		}
	}
	if len(done) > 0 {
		header := []string{"Dòng", "Họ tên", "SĐT", "Vai trò", "HTX"}
		if otpOn {
			header = append(header, "Email mật khẩu tạm")
		} else {
			header = append(header, "Mật khẩu")
		}
		data := make([][]string, 0, len(done))
		for _, c := range done {
			rec := c.line.draft.rec
			line := []string{strconv.Itoa(c.line.row.num), rec.fullName, rec.phone,
				shared.AccountRoleLabels()[string(rec.role)], rec.htxName}
			switch {
			case !otpOn:
				line = append(line, c.password)
			case c.email == mailSent:
				line = append(line, "Đã gửi")
			case c.email == mailPending:
				line = append(line, "Đang gửi, xem kết quả ở danh sách tài khoản")
			default:
				line = append(line, "Gửi lỗi, gửi lại ở danh sách tài khoản")
			}
			data = append(data, line)
		}
		file, err := table(sheetResult, header, data)
		if err != nil {
			return api.BulkResult{}, err
		}
		out.ResultFile = &file
		// File kết quả có SĐT đầy đủ (và mật khẩu khi OTP Tắt): ghi nhật ký xuất dữ liệu (O-05).
		if err := auditlog.Access(ctx, s.repo.pool, actor, nil, auditlog.ActionExport, "user", "bulk:"+strconv.Itoa(len(done)), s.now()); err != nil {
			return api.BulkResult{}, err
		}
	}
	if len(failed) > 0 {
		header := append([]string{"Dòng"}, bulkHeader...)
		header = append(header, "Lý do")
		data := make([][]string, 0, len(failed))
		for _, l := range failed {
			line := []string{strconv.Itoa(l.row.num)}
			for c := range numCols {
				line = append(line, l.row.get(c))
			}
			data = append(data, append(line, l.msg))
		}
		file, err := table(sheetErrors, header, data)
		if err != nil {
			return api.BulkResult{}, err
		}
		out.ErrorFile = &file
	}
	return out, nil
}

// table tạo file Excel một sheet; cột SĐT, mật khẩu để dạng chữ.
func table(sheet string, header []string, data [][]string) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, fmt.Errorf("account: tạo file: %w", err)
	}
	if err := writeRow(f, sheet, 1, header); err != nil {
		return nil, err
	}
	for i, line := range data {
		if err := writeRow(f, sheet, i+2, line); err != nil {
			return nil, err
		}
	}
	return save(f)
}

func writeRow(f *excelize.File, sheet string, row int, values []string) error {
	cell, err := excelize.CoordinatesToCellName(1, row)
	if err != nil {
		return fmt.Errorf("account: ô Excel: %w", err)
	}
	vals := make([]any, len(values))
	for i, v := range values {
		vals[i] = v
	}
	if err := f.SetSheetRow(sheet, cell, &vals); err != nil {
		return fmt.Errorf("account: ghi dòng Excel: %w", err)
	}
	return nil
}

func save(f *excelize.File) ([]byte, error) {
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, fmt.Errorf("account: ghi file Excel: %w", err)
	}
	return buf.Bytes(), nil
}
