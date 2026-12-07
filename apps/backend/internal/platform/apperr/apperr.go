// Package apperr là lỗi nghiệp vụ trả cho client dạng { code, message, details }.
//
// Handler gọi `_ = c.Error(err)` rồi return; middleware chung của httpserver viết response. Lỗi không phải
// *apperr.Error được coi là lỗi hệ thống: ghi log, trả INTERNAL_ERROR, không lộ chi tiết.
package apperr

import (
	"errors"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
)

// Error là lỗi nghiệp vụ mang mã trong danh mục chung (packages/shared/data/shared.json).
type Error struct {
	Code    shared.ErrorCode
	Details any
	// cause là lỗi gốc để ghi log; không trả cho client.
	cause error
}

// New tạo lỗi với mã cho trước.
func New(code shared.ErrorCode) *Error {
	return &Error{Code: code}
}

// WithDetails gắn chi tiết trả cho client (ví dụ danh sách trường sai). Không đưa dữ liệu cá nhân vào đây.
func (e *Error) WithDetails(details any) *Error {
	c := *e
	c.Details = details
	return &c
}

// Wrap gắn lỗi gốc để ghi log; client chỉ thấy mã và câu tiếng Việt.
func (e *Error) Wrap(cause error) *Error {
	c := *e
	c.cause = cause
	return &c
}

func (e *Error) Error() string {
	if e.cause != nil {
		return string(e.Code) + ": " + e.cause.Error()
	}
	return string(e.Code)
}

func (e *Error) Unwrap() error { return e.cause }

// Status trả HTTP status theo mã.
func (e *Error) Status() int { return e.Code.Status() }

// Body là nội dung JSON trả cho client.
type Body struct {
	Code    shared.ErrorCode `json:"code"`
	Message string           `json:"message"`
	Details any              `json:"details,omitempty"`
}

// Response đổi một lỗi bất kỳ thành status và body. internal = true nghĩa là lỗi hệ thống, cần ghi log.
func Response(err error) (status int, body Body, internal bool) {
	var e *Error
	if errors.As(err, &e) {
		return e.Status(), Body{Code: e.Code, Message: e.Code.Message(), Details: e.Details}, e.Status() >= 500
	}
	code := shared.CodeInternalError
	return code.Status(), Body{Code: code, Message: code.Message()}, true
}
