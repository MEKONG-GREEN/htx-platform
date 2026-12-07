//go:build integration

package auth_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/authn"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/db"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpserver"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/pgtest"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/seed"
)

const password = "Htx@2026-test"

// newApp dựng router thật trên database mới: migration, dữ liệu mẫu, module auth và một route mẫu có Guard
// để kiểm phân quyền 3 lớp.
func newApp(t *testing.T) http.Handler {
	t.Helper()
	gin.SetMode(gin.TestMode)
	url := pgtest.NewDatabase(t)
	if _, err := db.Migrate(url); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := seed.Demo(ctx, pool, password); err != nil {
		t.Fatal(err)
	}
	tokens, err := authn.NewTokens([]byte(strings.Repeat("s", 32)), 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	r := httpserver.NewRouter(httpserver.Options{Logger: slog.New(slog.NewJSONHandler(io.Discard, nil))})
	auth.New(pool, tokens).Register(r)

	guard := access.NewGuard(access.NewPgStore(pool))
	ok := func(c *gin.Context) {
		id, _ := access.HtxID(c)
		c.String(http.StatusOK, id.String())
	}
	user := authn.RequireUser(tokens, nil)
	r.GET("/test/staff", user, guard.Require(shared.ModuleStaff, shared.LevelView), ok)
	r.POST("/test/staff", user, guard.Require(shared.ModuleStaff, shared.LevelEdit), ok)
	return r
}

type call struct {
	method, path string
	body         any
	token, htx   string
}

func do(t *testing.T, h http.Handler, c call) *httptest.ResponseRecorder {
	t.Helper()
	var body io.Reader
	if c.body != nil {
		b, err := json.Marshal(c.body)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(b)
	}
	req := httptest.NewRequest(c.method, c.path, body)
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if c.htx != "" {
		req.Header.Set(access.HtxHeader, c.htx)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("body không đúng dạng: %s", w.Body.String())
	}
	return v
}

func login(t *testing.T, h http.Handler, phone, device string) api.LoginResponse {
	t.Helper()
	w := do(t, h, call{method: http.MethodPost, path: "/v1/auth/login", body: map[string]string{"phone": phone, "password": password, "deviceId": device}})
	if w.Code != http.StatusOK {
		t.Fatalf("đăng nhập %s: %d %s", phone, w.Code, w.Body.String())
	}
	return decode[api.LoginResponse](t, w)
}

func TestLoginReturnsEffectivePermissions(t *testing.T) {
	h := newApp(t)
	res := login(t, h, "0939 117 871", "web")
	if res.User.FullName != seed.DemoLoc.FullName || res.User.Phone != seed.DemoLoc.Phone || res.User.IsPlatformAdmin {
		t.Errorf("user = %+v", res.User)
	}
	if res.ExpiresIn != 900 || res.AccessToken == "" || res.RefreshToken == "" {
		t.Errorf("token = %d %q %q", res.ExpiresIn, res.AccessToken, res.RefreshToken)
	}
	if res.User.Email != nil || res.User.MustChangePassword {
		t.Errorf("email, mustChangePassword = %v %v", res.User.Email, res.User.MustChangePassword)
	}
	if len(res.Memberships) != 1 || res.Memberships[0].HtxId != seed.HtxTanPhu || res.Memberships[0].Role != api.Role(shared.RoleManager) || res.Memberships[0].Position != nil {
		t.Fatalf("memberships = %+v", res.Memberships)
	}
	perms := res.Memberships[0].Permissions
	// Quản lý HTX có edit mọi module HTX bật; Tân Phú không bật module Cán bộ HTX nên không có quyền này.
	if perms["plan"] != "edit" || perms["linking"] != "edit" || perms["staff"] != "" || len(perms) != 5 {
		t.Errorf("permissions = %v", perms)
	}

	w := do(t, h, call{method: http.MethodGet, path: "/v1/auth/memberships", token: res.AccessToken})
	if w.Code != http.StatusOK {
		t.Fatalf("memberships: %d %s", w.Code, w.Body.String())
	}
	if got := decode[[]api.Membership](t, w); len(got) != 1 || got[0].HtxName != "HTX Tân Phú" {
		t.Errorf("memberships = %+v", got)
	}
}

func TestLoginErrors(t *testing.T) {
	h := newApp(t)

	w := do(t, h, call{method: http.MethodPost, path: "/v1/auth/login", body: map[string]string{"phone": seed.DemoMai.Phone, "password": "sai-mat-khau"}})
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("sai mật khẩu: %d", w.Code)
	}
	if b := decode[apperr.Body](t, w); b.Code != shared.CodeInvalidCredentials || b.Message != "Số điện thoại hoặc mật khẩu không đúng" || b.Details != nil {
		t.Errorf("body = %+v", b)
	}

	// SĐT không có tài khoản trả cùng lỗi, không tiết lộ SĐT nào tồn tại.
	w = do(t, h, call{method: http.MethodPost, path: "/v1/auth/login", body: map[string]string{"phone": "0999999999", "password": "x"}})
	if w.Code != http.StatusUnauthorized || decode[apperr.Body](t, w).Code != shared.CodeInvalidCredentials {
		t.Errorf("SĐT lạ: %d %s", w.Code, w.Body.String())
	}

	w = do(t, h, call{method: http.MethodPost, path: "/v1/auth/login", body: map[string]string{"phone": "123", "password": ""}})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("dữ liệu sai: %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"path":"phone"`) || !strings.Contains(w.Body.String(), `"path":"password"`) {
		t.Errorf("thiếu chi tiết trường: %s", w.Body.String())
	}

	w = do(t, h, call{method: http.MethodGet, path: "/v1/auth/memberships"})
	if w.Code != http.StatusUnauthorized || decode[apperr.Body](t, w).Code != shared.CodeUnauthenticated {
		t.Errorf("không token: %d %s", w.Code, w.Body.String())
	}
}

func TestLockAfterFiveWrongPasswords(t *testing.T) {
	h := newApp(t)
	wrong := call{method: http.MethodPost, path: "/v1/auth/login", body: map[string]string{"phone": seed.DemoAdmin.Phone, "password": "sai"}}
	for i := range 4 {
		if w := do(t, h, wrong); w.Code != http.StatusUnauthorized {
			t.Fatalf("lần %d: %d", i+1, w.Code)
		}
	}
	if w := do(t, h, wrong); w.Code != http.StatusLocked || decode[apperr.Body](t, w).Code != shared.CodeAccountLocked {
		t.Fatalf("lần 5: %d %s", w.Code, w.Body.String())
	}
	// Đúng mật khẩu vẫn bị chặn khi đang khóa.
	right := call{method: http.MethodPost, path: "/v1/auth/login", body: map[string]string{"phone": seed.DemoAdmin.Phone, "password": password}}
	if w := do(t, h, right); w.Code != http.StatusLocked {
		t.Errorf("đang khóa: %d", w.Code)
	}
}

func TestRefreshRotatesAndDetectsReuse(t *testing.T) {
	h := newApp(t)
	first := login(t, h, seed.DemoSang.Phone, "android-app")
	refresh := func(token string) *httptest.ResponseRecorder {
		return do(t, h, call{method: http.MethodPost, path: "/v1/auth/refresh", body: map[string]string{"refreshToken": token}})
	}

	w := refresh(first.RefreshToken)
	if w.Code != http.StatusOK {
		t.Fatalf("refresh: %d %s", w.Code, w.Body.String())
	}
	rotated := decode[api.LoginResponse](t, w)
	if rotated.RefreshToken == first.RefreshToken || len(rotated.Memberships) != 1 || rotated.Memberships[0].Role != api.Role(shared.RoleStaff) {
		t.Errorf("rotated = %+v", rotated)
	}
	if w := refresh(first.RefreshToken); w.Code != http.StatusUnauthorized {
		t.Errorf("dùng lại token cũ: %d", w.Code)
	}
	// Token mới cũng bị thu hồi vì token cũ bị dùng lại (nghi lộ token).
	if w := refresh(rotated.RefreshToken); w.Code != http.StatusUnauthorized {
		t.Errorf("token mới sau khi token cũ bị dùng lại: %d", w.Code)
	}
	if w := refresh("khong-co"); w.Code != http.StatusUnauthorized {
		t.Errorf("token lạ: %d", w.Code)
	}
}

func TestLogoutRevokesOnlyOwnToken(t *testing.T) {
	h := newApp(t)
	mai := login(t, h, seed.DemoMai.Phone, "web")
	sang := login(t, h, seed.DemoSang.Phone, "web")

	// Sang không thu hồi được token của Mai.
	if w := do(t, h, call{method: http.MethodPost, path: "/v1/auth/logout", token: sang.AccessToken, body: map[string]string{"refreshToken": mai.RefreshToken}}); w.Code != http.StatusNoContent {
		t.Fatalf("logout token người khác: %d", w.Code)
	}
	if w := do(t, h, call{method: http.MethodPost, path: "/v1/auth/refresh", body: map[string]string{"refreshToken": mai.RefreshToken}}); w.Code != http.StatusOK {
		t.Fatalf("token của Mai phải còn: %d", w.Code)
	}

	if w := do(t, h, call{method: http.MethodPost, path: "/v1/auth/logout", token: sang.AccessToken, body: map[string]string{"refreshToken": sang.RefreshToken}}); w.Code != http.StatusNoContent {
		t.Fatalf("logout: %d", w.Code)
	}
	if w := do(t, h, call{method: http.MethodPost, path: "/v1/auth/refresh", body: map[string]string{"refreshToken": sang.RefreshToken}}); w.Code != http.StatusUnauthorized {
		t.Errorf("refresh sau logout: %d", w.Code)
	}
	if w := do(t, h, call{method: http.MethodPost, path: "/v1/auth/logout", body: map[string]string{"refreshToken": sang.RefreshToken}}); w.Code != http.StatusUnauthorized {
		t.Errorf("logout không token: %d", w.Code)
	}
}

// Phân quyền 3 lớp: người của HTX khác bị chặn, HTX tắt module bị chặn, quyền Xem không ghi được;
// Quản lý HTX ghi được mọi module bật dù không có dòng user_permission.
func TestGuardThreeLayers(t *testing.T) {
	h := newApp(t)
	mai := login(t, h, seed.DemoMai.Phone, "web")   // Quản lý HTX Cây Trôm
	loc := login(t, h, seed.DemoLoc.Phone, "web")   // Quản lý HTX Tân Phú (không bật module Cán bộ HTX)
	sang := login(t, h, seed.DemoSang.Phone, "web") // Cán bộ HTX Cây Trôm, tổ kỹ thuật: module Cán bộ HTX chỉ Xem
	cayTrom := seed.HtxCayTrom.String()

	tests := []struct {
		name   string
		c      call
		status int
		code   shared.ErrorCode
	}{
		{"Quản lý HTX ghi được", call{method: http.MethodPost, path: "/test/staff", token: mai.AccessToken, htx: cayTrom}, http.StatusOK, ""},
		{"đúng HTX, đủ quyền", call{method: http.MethodGet, path: "/test/staff", token: mai.AccessToken, htx: cayTrom}, http.StatusOK, ""},
		{"người của HTX khác không đọc được", call{method: http.MethodGet, path: "/test/staff", token: loc.AccessToken, htx: cayTrom}, http.StatusForbidden, shared.CodeForbidden},
		{"người của HTX khác không ghi được", call{method: http.MethodPost, path: "/test/staff", token: loc.AccessToken, htx: cayTrom}, http.StatusForbidden, shared.CodeForbidden},
		{"HTX tắt module", call{method: http.MethodGet, path: "/test/staff", token: loc.AccessToken, htx: seed.HtxTanPhu.String()}, http.StatusForbidden, shared.CodeModuleDisabled},
		{"quyền Xem đọc được", call{method: http.MethodGet, path: "/test/staff", token: sang.AccessToken, htx: cayTrom}, http.StatusOK, ""},
		{"quyền Xem không ghi được", call{method: http.MethodPost, path: "/test/staff", token: sang.AccessToken, htx: cayTrom}, http.StatusForbidden, shared.CodeForbidden},
		{"thiếu X-Htx-Id", call{method: http.MethodGet, path: "/test/staff", token: mai.AccessToken}, http.StatusBadRequest, shared.CodeValidationFailed},
		{"không đăng nhập", call{method: http.MethodGet, path: "/test/staff", htx: cayTrom}, http.StatusUnauthorized, shared.CodeUnauthenticated},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := do(t, h, tt.c)
			if w.Code != tt.status {
				t.Fatalf("status = %d, muốn %d: %s", w.Code, tt.status, w.Body.String())
			}
			if tt.code != "" && decode[apperr.Body](t, w).Code != tt.code {
				t.Errorf("code: %s", w.Body.String())
			}
			if tt.status == http.StatusOK && w.Body.String() != cayTrom {
				t.Errorf("HtxID = %s", w.Body.String())
			}
		})
	}
}
