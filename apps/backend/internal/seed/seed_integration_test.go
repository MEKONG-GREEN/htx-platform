//go:build integration

package seed_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/db"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/doccode"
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
	if ok, _ := auth.VerifyPassword(hash, "mat-khau-thu-nhat"); !ok || !admin || email != "admin@example.vn" || memberships != 0 {
		t.Errorf("admin bị ghi đè, sai email hoặc thuộc HTX: %v %v %q %d", ok, admin, email, memberships)
	}

	first, err := seed.Demo(ctx, pool, "mau")
	if err != nil {
		t.Fatal(err)
	}
	if first != (seed.DemoSummary{Htx: 2, Users: 4, Memberships: 3, StaffProfiles: 4,
		Livestock: 3, LivestockBreeds: 4, MachineTypes: 1}) {
		t.Errorf("lần đầu = %+v", first)
	}
	again, err := seed.Demo(ctx, pool, "mau-khac")
	if err != nil {
		t.Fatal(err)
	}
	if again != (seed.DemoSummary{}) {
		t.Errorf("lần hai phải không thêm gì: %+v", again)
	}
	// Lỗi 09/12: thêm thành viên đầu tiên sau seed bị cấp lại TV-0001 (trùng mã, lỗi 500).
	for htx, want := range map[uuid.UUID]string{seed.HtxCayTrom: "TV-0004", seed.HtxTanPhu: "TV-0002"} {
		var code string
		if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			var err error
			code, err = doccode.Next(ctx, tx, htx, doccode.Staff, 0)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if code != want {
			t.Errorf("mã thành viên tiếp theo của %s = %s, muốn %s", htx, code, want)
		}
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

	// Danh mục vật nuôi mẫu (ADR 0013): 2 cấp Vật nuôi → Giống, loại máy lĩnh vực Chăn nuôi không có nhóm cây.
	rows, err := pool.Query(ctx, `SELECT l.name, b.name, b.raising_days_min, b.raising_days_max, b.yield_unit
FROM livestock_breed b JOIN livestock l ON l.id = b.livestock_id ORDER BY l.name, b.name`)
	if err != nil {
		t.Fatal(err)
	}
	type breed struct {
		livestock, name  string
		minDays, maxDays int
		unit             string
	}
	got, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (breed, error) {
		var b breed
		err := r.Scan(&b.livestock, &b.name, &b.minDays, &b.maxDays, &b.unit)
		return b, err
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []breed{
		{"Bò", "Bò lai Sind", 365, 540, "ton"},
		{"Bò", "Bò vàng", 365, 450, "ton"},
		{"Gà", "Gà ta", 90, 120, "kg"},
		{"Heo", "Heo thịt", 150, 180, "kg"},
	}
	if len(got) != len(want) {
		t.Fatalf("giống vật nuôi = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("giống vật nuôi %d = %+v, muốn %+v", i, got[i], want[i])
		}
	}
	var machine, domain string
	var allCrops bool
	var groups int
	if err := pool.QueryRow(ctx, `SELECT name, domain, all_crops, cardinality(crop_groups) FROM machine_type WHERE domain = 'livestock'`).
		Scan(&machine, &domain, &allCrops, &groups); err != nil {
		t.Fatal(err)
	}
	if machine != "Máy băm cỏ" || domain != "livestock" || allCrops || groups != 0 {
		t.Errorf("loại máy Chăn nuôi = %q %q %v %d", machine, domain, allCrops, groups)
	}
}
