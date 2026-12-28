// Package httpx gom tiện ích chung cho handler gin: đọc body, tham số path và query, gom lỗi theo trường, trả JSON.
// Lỗi luôn đi qua c.Error để middleware của httpserver trả ApiError.
package httpx

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
)

// FieldErrors gom lỗi theo trường; rỗng là hợp lệ.
type FieldErrors []api.FieldError

// Add thêm lỗi của một trường.
func (f *FieldErrors) Add(path, message string) {
	*f = append(*f, api.FieldError{Path: path, Message: message})
}

// Err trả VALIDATION_FAILED kèm danh sách lỗi, hoặc nil khi không có lỗi.
func (f FieldErrors) Err() error {
	if len(f) == 0 {
		return nil
	}
	return Invalid(f...)
}

// Invalid trả VALIDATION_FAILED kèm lỗi theo trường.
func Invalid(errs ...api.FieldError) error {
	return apperr.New(shared.CodeValidationFailed).WithDetails(errs)
}

// InvalidField trả VALIDATION_FAILED cho một trường.
func InvalidField(path, message string) error {
	return Invalid(api.FieldError{Path: path, Message: message})
}

// Bind đọc body JSON; sai dạng thì VALIDATION_FAILED.
func Bind(c *gin.Context, v any) bool {
	if err := json.NewDecoder(c.Request.Body).Decode(v); err != nil {
		_ = c.Error(apperr.New(shared.CodeValidationFailed).Wrap(err))
		return false
	}
	return true
}

// Actor trả id người dùng đã đăng nhập (sau auth.RequireUser).
func Actor(c *gin.Context) (uuid.UUID, bool) {
	p, ok := auth.CurrentUser(c)
	if !ok {
		_ = c.Error(apperr.New(shared.CodeUnauthenticated))
	}
	return p.UserID, ok
}

// PathID đọc :id; không phải UUID thì NOT_FOUND (như không có bản ghi).
func PathID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		_ = c.Error(apperr.New(shared.CodeNotFound))
		return uuid.Nil, false
	}
	return id, true
}

// Query đọc tham số query; sai dạng thì gom lỗi VALIDATION_FAILED với path là tên tham số.
type Query struct {
	C  *gin.Context
	fe FieldErrors
}

// Str trả tham số đã có giá trị (bỏ qua chuỗi rỗng).
func (q *Query) Str(name string) *string {
	v, ok := q.C.GetQuery(name)
	if !ok || strings.TrimSpace(v) == "" {
		return nil
	}
	return &v
}

// Int đọc số nguyên trong [minimum, maximum].
func (q *Query) Int(name string, minimum, maximum int) *int {
	v := q.Str(name)
	if v == nil {
		return nil
	}
	n, err := strconv.Atoi(*v)
	if err != nil || n < minimum || n > maximum {
		q.fe.Add(name, "Giá trị không hợp lệ")
		return nil
	}
	return &n
}

// UUID đọc một UUID.
func (q *Query) UUID(name string) *uuid.UUID {
	v := q.Str(name)
	if v == nil {
		return nil
	}
	id, err := uuid.Parse(*v)
	if err != nil {
		q.fe.Add(name, "Giá trị không hợp lệ")
		return nil
	}
	return &id
}

// Date đọc ngày dạng yyyy-MM-dd (00:00 UTC).
func (q *Query) Date(name string) *time.Time {
	v := q.Str(name)
	if v == nil {
		return nil
	}
	t, err := time.Parse(time.DateOnly, *v)
	if err != nil {
		q.fe.Add(name, "Giá trị không hợp lệ")
		return nil
	}
	return &t
}

// Need báo thiếu tham số bắt buộc khi present = false.
func (q *Query) Need(name string, present bool) {
	if !present {
		q.fe.Add(name, "Thiếu tham số")
	}
}

// Page đọc page và pageSize (1–100).
func (q *Query) Page() (page, pageSize *int) {
	return q.Int("page", 1, 1<<20), q.Int("pageSize", 1, 100)
}

// Done ghi lỗi query nếu có; trả true khi đọc xong không lỗi.
func (q *Query) Done() bool {
	if err := q.fe.Err(); err != nil {
		_ = q.C.Error(err)
		return false
	}
	return true
}

// Enum đọc giá trị enum sinh từ openapi.yaml.
func Enum[T interface {
	~string
	Valid() bool
}](q *Query, name string) *T {
	v := q.Str(name)
	if v == nil {
		return nil
	}
	t := T(*v)
	if !t.Valid() {
		q.fe.Add(name, "Giá trị không hợp lệ")
		return nil
	}
	return &t
}

// Respond trả JSON hoặc lỗi.
func Respond[T any](c *gin.Context, status int, v T, err error) {
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(status, v)
}

// Write tạo handler ghi có body: đọc actor, :id (khi withID) và body rồi gọi fn.
func Write[In, Out any](status int, withID bool, fn func(c *gin.Context, actor, id uuid.UUID, in In) (Out, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, ok := Actor(c)
		if !ok {
			return
		}
		var id uuid.UUID
		if withID {
			if id, ok = PathID(c); !ok {
				return
			}
		}
		var in In
		if !Bind(c, &in) {
			return
		}
		out, err := fn(c, user, id, in)
		Respond(c, status, out, err)
	}
}

// Paging chuẩn hóa phân trang: page từ 1, pageSize 1–100 (mặc định 20).
func Paging(p, size *int) (page, pageSize int) {
	page, pageSize = 1, 20
	if p != nil && *p > 0 {
		page = *p
	}
	if size != nil && *size > 0 {
		pageSize = min(*size, 100)
	}
	return page, pageSize
}

// LikePattern trả mẫu LIKE cho ô tìm kiếm (so qua hàm SQL search_fold), thoát ký tự đặc biệt; rỗng là không lọc.
func LikePattern(q *string) string {
	if q == nil {
		return ""
	}
	s := strings.TrimSpace(*q)
	if s == "" {
		return ""
	}
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s) + "%"
}

// CleanText bỏ khoảng trắng thừa đầu, cuối và giữa các từ.
func CleanText(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// OptionalText trả chuỗi đã làm sạch, nil khi rỗng.
func OptionalText(s *string) *string {
	if s == nil {
		return nil
	}
	t := CleanText(*s)
	if t == "" {
		return nil
	}
	return &t
}
