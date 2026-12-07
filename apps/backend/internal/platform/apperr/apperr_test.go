package apperr_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

func TestResponse(t *testing.T) {
	cause := errors.New("pq: chi tiết nội bộ")
	tests := []struct {
		name         string
		err          error
		wantStatus   int
		wantCode     shared.ErrorCode
		wantInternal bool
	}{
		{"lỗi nghiệp vụ", apperr.New(shared.CodeNotFound), http.StatusNotFound, shared.CodeNotFound, false},
		{"bọc qua fmt", fmt.Errorf("tầng trên: %w", apperr.New(shared.CodeConflict)), http.StatusConflict, shared.CodeConflict, false},
		{"lỗi lạ", cause, http.StatusInternalServerError, shared.CodeInternalError, true},
		{"nghiệp vụ mã 5xx", apperr.New(shared.CodeInternalError).Wrap(cause), http.StatusInternalServerError, shared.CodeInternalError, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body, internal := apperr.Response(tt.err)
			if status != tt.wantStatus || body.Code != tt.wantCode || internal != tt.wantInternal {
				t.Errorf("= %d %s %v; muốn %d %s %v", status, body.Code, internal, tt.wantStatus, tt.wantCode, tt.wantInternal)
			}
			if body.Message != tt.wantCode.Message() {
				t.Errorf("message = %q", body.Message)
			}
		})
	}
}

func TestWrapKeepsCauseForLogsOnly(t *testing.T) {
	cause := errors.New("lỗi gốc")
	err := apperr.New(shared.CodeConflict).Wrap(cause).WithDetails(map[string]string{"field": "code"})
	if !errors.Is(err, cause) {
		t.Error("errors.Is phải thấy lỗi gốc")
	}
	_, body, _ := apperr.Response(err)
	if body.Message != shared.CodeConflict.Message() || body.Details == nil {
		t.Errorf("body = %+v", body)
	}
}

func TestEveryCodeHasStatusAndMessage(t *testing.T) {
	for _, c := range shared.ErrorCodes() {
		if c.Status() < 400 || c.Message() == "" {
			t.Errorf("%s: status %d, message %q", c, c.Status(), c.Message())
		}
	}
	if shared.ErrorCode("LẠ").Status() != 500 {
		t.Error("mã lạ phải là 500")
	}
}
