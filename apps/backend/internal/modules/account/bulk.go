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
)

// bulkHeader là các cột của file mẫu theo đúng thứ tự FN-08 B4.
var bulkHeader = []string{"Họ tên", "SĐT", "Email", "Vai trò", "Mã HTX (số ĐKKD)", "Chức vụ", "Mật khẩu"}

const (
	colName = iota
	colPhone
	colEmail
	colRole
	colHtx
	colPosition
	colPassword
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

// BulkTemplate trả file Excel mẫu: sheet nhập liệu có danh sách chọn Vai trò, Chức vụ và sheet hướng dẫn.
func (s *service) BulkTemplate(context.Context) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	if err := f.SetSheetName("Sheet1", sheetAccounts); err != nil {
		return nil, fmt.Errorf("account: file mẫu: %w", err)
	}
	if err := writeRow(f, sheetAccounts, 1, bulkHeader); err != nil {
		return nil, err
	}
	text, err := f.NewStyle(&excelize.Style{NumFmt: 49})
	if err != nil {
		return nil, fmt.Errorf("account: file mẫu: %w", err)
	}
	// SĐT để dạng chữ để Excel không bỏ số 0 đầu.
	if err := f.SetColStyle(sheetAccounts, "B", text); err != nil {
		return nil, fmt.Errorf("account: file mẫu: %w", err)
	}
	roles := make([]string, 0, 3)
	for _, r := range []string{"manager", "staff", "admin"} {
		roles = append(roles, shared.AccountRoleLabels()[r])
	}
	positions := make([]string, 0, len(shared.Positions()))
	for _, p := range shared.Positions() {
		positions = append(positions, shared.PositionLabels()[p])
	}
	for col, list := range map[string][]string{"D": roles, "F": positions} {
		dv := excelize.NewDataValidation(true)
		dv.Sqref = fmt.Sprintf("%s2:%s%d", col, col, MaxBulkRows+1)
		if err := dv.SetDropList(list); err != nil {
			return nil, fmt.Errorf("account: file mẫu: %w", err)
		}
		if err := f.AddDataValidation(sheetAccounts, dv); err != nil {
			return nil, fmt.Errorf("account: file mẫu: %w", err)
		}
	}
	if _, err := f.NewSheet(sheetGuide); err != nil {
		return nil, fmt.Errorf("account: file mẫu: %w", err)
	}
	guide := [][]string{
		{"Cột", "Cách nhập"},
		{"Họ tên", "Bắt buộc"},
		{"SĐT", "Bắt buộc, 10 số; là tên đăng nhập app. Mỗi SĐT một tài khoản"},
		{"Email", "Bắt buộc khi công tắc OTP Bật (nhận mật khẩu tạm)"},
		{"Vai trò", strings.Join(roles, " / ")},
		{"Mã HTX (số ĐKKD)", "Bắt buộc với Quản lý HTX, Cán bộ HTX; để trống với Admin"},
		{"Chức vụ", "Chỉ với Cán bộ HTX: " + strings.Join(positions, " / ") + ". Quyền module gán theo chức vụ, sửa sau ở trang HTX"},
		{"Mật khẩu", "Chỉ dùng khi công tắc OTP Tắt; để trống thì hệ thống tạo ngẫu nhiên. Ít nhất 8 ký tự, có chữ và số"},
		{"Giới hạn", fmt.Sprintf("Tối đa %d dòng mỗi file", MaxBulkRows)},
	}
	for i, line := range guide {
		if err := writeRow(f, sheetGuide, i+1, line); err != nil {
			return nil, err
		}
	}
	return save(f)
}

// readBulk đọc file tải lên; sai mẫu, rỗng hoặc quá 500 dòng thì từ chối cả file.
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
		if pw := r.get(colPassword); pw != "" {
			in.Password = &pw
		}
		var problems []string
		role, ok := roleByLabel(r.get(colRole))
		if !ok {
			problems = append(problems, "Chọn một vai trò")
		}
		in.Role = role
		if code := r.get(colHtx); code != "" && role != api.AccountRoleAdmin {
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
	type created struct {
		line     bulkLine
		password string
		emailed  bool
	}
	var done []created
	var failed []bulkLine
	for _, l := range lines {
		if l.msg == "" {
			res, err := s.commit(ctx, actor, l.draft)
			if err != nil {
				msg, ok := errorText(err)
				if !ok {
					return api.BulkResult{}, err
				}
				l.msg = msg
			} else {
				c := created{line: l, emailed: res.EmailSent}
				if res.Password != nil {
					c.password = *res.Password
				}
				done = append(done, c)
				out.Created++
				if res.EmailSent {
					out.EmailsSent++
				}
				continue
			}
		}
		failed = append(failed, l)
		out.Errors = append(out.Errors, rowError(l))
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
			case c.emailed:
				line = append(line, "Đã gửi")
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
		header := append([]string{"Dòng"}, bulkHeader[:colPassword]...)
		header = append(header, "Lý do")
		data := make([][]string, 0, len(failed))
		for _, l := range failed {
			line := []string{strconv.Itoa(l.row.num)}
			for c := 0; c < colPassword; c++ {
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
