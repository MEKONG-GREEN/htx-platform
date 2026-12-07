package access

import (
	"context"
	"errors"
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/authn"
)

// HtxHeader là header mang id HTX đang làm việc.
const HtxHeader = "X-Htx-Id"

const htxKey = "access.htx"

// FieldError là chi tiết của VALIDATION_FAILED (schema FieldError trong openapi.yaml).
type FieldError struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

// FactStore đọc Facts từ DB; bản pgx là PgStore, test dùng bản giả.
type FactStore interface {
	Facts(ctx context.Context, htxID, userID uuid.UUID, module shared.ModuleKey) (Facts, error)
}

// Guard tạo middleware kiểm quyền theo module.
type Guard struct {
	store FactStore
}

// NewGuard tạo Guard.
func NewGuard(store FactStore) *Guard { return &Guard{store: store} }

// Require chặn request không đủ quyền module ở mức level trên HTX trong header X-Htx-Id.
// Đặt sau authn.RequireUser. Endpoint ghi dùng shared.LevelEdit.
func (g *Guard) Require(module shared.ModuleKey, level shared.PermissionLevel) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, ok := authn.CurrentUser(c)
		if !ok {
			_ = c.Error(apperr.New(shared.CodeUnauthenticated))
			c.Abort()
			return
		}
		htxID, err := uuid.Parse(c.GetHeader(HtxHeader))
		if err != nil {
			_ = c.Error(apperr.New(shared.CodeValidationFailed).WithDetails([]FieldError{{Path: HtxHeader, Message: "Thiếu hoặc sai mã HTX"}}))
			c.Abort()
			return
		}
		facts, err := g.store.Facts(c.Request.Context(), htxID, user.UserID, module)
		if err != nil {
			_ = c.Error(fmt.Errorf("access: đọc quyền: %w", err))
			c.Abort()
			return
		}
		if _, code, ok := Decide(facts, level); !ok {
			_ = c.Error(apperr.New(code))
			c.Abort()
			return
		}
		c.Set(htxKey, htxID)
		c.Next()
	}
}

// HtxID trả HTX đã qua kiểm quyền; ok = false khi route không gắn Guard.Require.
func HtxID(c *gin.Context) (uuid.UUID, bool) {
	v, ok := c.Get(htxKey)
	if !ok {
		return uuid.Nil, false
	}
	id, ok := v.(uuid.UUID)
	return id, ok
}

// PgStore đọc Facts từ bảng membership, htx, htx_module, user_permission.
type PgStore struct {
	pool *pgxpool.Pool
}

// NewPgStore tạo PgStore.
func NewPgStore(pool *pgxpool.Pool) *PgStore { return &PgStore{pool: pool} }

// Facts đọc quyền trong một truy vấn; không có membership hoạt động thì IsMember = false.
func (s *PgStore) Facts(ctx context.Context, htxID, userID uuid.UUID, module shared.ModuleKey) (Facts, error) {
	const q = `
SELECT m.role::text, COALESCE(hm.enabled, false), COALESCE(up.level::text, '')
FROM membership m
JOIN htx h ON h.id = m.htx_id AND h.status = 'active'
LEFT JOIN htx_module hm ON hm.htx_id = m.htx_id AND hm.module = $3::module_key
LEFT JOIN user_permission up ON up.membership_id = m.id AND up.module = $3::module_key
WHERE m.htx_id = $1 AND m.user_id = $2 AND m.status = 'active'`
	var f Facts
	var role, granted string
	err := s.pool.QueryRow(ctx, q, htxID, userID, string(module)).Scan(&role, &f.ModuleEnabled, &granted)
	if errors.Is(err, pgx.ErrNoRows) {
		return Facts{}, nil
	}
	if err != nil {
		return Facts{}, fmt.Errorf("access: truy vấn quyền: %w", err)
	}
	f.IsMember = true
	f.Role = shared.Role(role)
	f.Granted = shared.PermissionLevel(granted)
	return f, nil
}
