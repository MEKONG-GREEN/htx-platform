//go:build integration

package seed_test

import (
	"context"
	"testing"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/authn"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/db"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/pgtest"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/seed"
)

func TestAdminAndDemoAreIdempotent(t *testing.T) {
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

	if _, err := seed.Admin(ctx, pool, seed.AdminInput{Phone: "0912 000 111", Password: "ngan"}); err == nil {
		t.Error("mật khẩu ngắn phải bị từ chối")
	}
	if _, err := seed.Admin(ctx, pool, seed.AdminInput{Phone: "123", Password: "mat-khau-du-dai"}); err == nil {
		t.Error("SĐT sai phải bị từ chối")
	}
	if _, err := seed.Admin(ctx, pool, seed.AdminInput{Phone: "0912000111", Password: "mat-khau-du-dai", Email: "khong-phai-email"}); err == nil {
		t.Error("email sai phải bị từ chối")
	}
	created, err := seed.Admin(ctx, pool, seed.AdminInput{Phone: "0912 000 111", Password: "mat-khau-thu-nhat", Email: "admin@example.vn"})
	if err != nil || !created {
		t.Fatalf("tạo admin: %v %v", created, err)
	}
	// Chạy lại với mật khẩu khác: không ghi đè.
	created, err = seed.Admin(ctx, pool, seed.AdminInput{Phone: "0912000111", Password: "mat-khau-thu-hai"})
	if err != nil || created {
		t.Fatalf("chạy lại: %v %v", created, err)
	}
	var hash, email string
	var admin bool
	var memberships int
	if err := pool.QueryRow(ctx, `SELECT password_hash, is_platform_admin, email, (SELECT count(*) FROM membership m WHERE m.user_id = u.id)
FROM "user" u WHERE phone = '0912000111'`).Scan(&hash, &admin, &email, &memberships); err != nil {
		t.Fatal(err)
	}
	if ok, _ := authn.VerifyPassword(hash, "mat-khau-thu-nhat"); !ok || !admin || email != "admin@example.vn" || memberships != 0 {
		t.Errorf("admin bị ghi đè, sai email hoặc thuộc HTX: %v %v %q %d", ok, admin, email, memberships)
	}

	first, err := seed.Demo(ctx, pool, "mau")
	if err != nil {
		t.Fatal(err)
	}
	if first != (seed.DemoSummary{Htx: 2, Users: 4, Memberships: 3, StaffProfiles: 4}) {
		t.Errorf("lần đầu = %+v", first)
	}
	again, err := seed.Demo(ctx, pool, "mau-khac")
	if err != nil {
		t.Fatal(err)
	}
	if again != (seed.DemoSummary{}) {
		t.Errorf("lần hai phải không thêm gì: %+v", again)
	}
	var perms, modules int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM user_permission), (SELECT count(*) FROM htx_module WHERE enabled)`).Scan(&perms, &modules); err != nil {
		t.Fatal(err)
	}
	// Chỉ Cán bộ HTX (tổ kỹ thuật, 5 quyền gợi ý) có user_permission; Quản lý HTX tính quyền theo vai trò.
	// Cây Trôm bật 10 module, Tân Phú 5.
	if perms != 5 || modules != 15 {
		t.Errorf("quyền = %d, module bật = %d", perms, modules)
	}
}
