// Package auth là module đăng nhập: POST /v1/auth/login, /refresh, /logout và GET /v1/auth/memberships.
//
// Bảng user, membership, refresh_session không thuộc riêng HTX nào nên repository của module này không lọc
// htx_id; quyền theo HTX trả về đã tính việc HTX tắt module (access.EffectiveLevel).
package auth

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/authn"
)

// New dựng module từ pool DB và bộ ký token.
func New(pool *pgxpool.Pool, tokens *authn.Tokens) *Handler {
	return NewHandler(NewService(&repository{pool: pool}, tokens, time.Now), tokens)
}
