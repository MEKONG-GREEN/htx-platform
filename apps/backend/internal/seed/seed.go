// Package seed tạo tài khoản quản trị đầu tiên và dữ liệu mẫu (lệnh cmd/seed).
//
// Mọi bước chỉ thêm cái chưa có, chạy lại nhiều lần vẫn an toàn: không ghi đè mật khẩu, không sửa dữ liệu
// người dùng đã đổi trên Admin. Tên người, số điện thoại là dữ liệu giả, không phải dữ liệu thật của nông hộ.
package seed

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/doccode"
)

// MinAdminPasswordLen là độ dài tối thiểu mật khẩu admin đầu tiên.
const MinAdminPasswordLen = 10

// AdminInput là tài khoản quản trị nền tảng đầu tiên. Admin không thuộc HTX nào (ADR 0008).
type AdminInput struct {
	Phone    string
	Password string
	FullName string
	// Email không bắt buộc; dùng nhận mật khẩu tạm, OTP khi có ticket đăng nhập bằng email.
	Email string
}

// Admin tạo tài khoản quản trị nền tảng nếu SĐT (và email) chưa có tài khoản. Đã có thì không đổi gì (kể cả mật
// khẩu) và trả created = false.
func Admin(ctx context.Context, pool *pgxpool.Pool, in AdminInput) (created bool, err error) {
	phone := normalizePhone(in.Phone)
	if !phoneRe.MatchString(phone) {
		return false, errors.New("seed: SĐT admin phải đủ 10 số, bắt đầu bằng 0")
	}
	if len([]rune(in.Password)) < MinAdminPasswordLen {
		return false, fmt.Errorf("seed: mật khẩu admin cần ít nhất %d ký tự", MinAdminPasswordLen)
	}
	if in.FullName == "" {
		in.FullName = "Admin Mekong Green"
	}
	var email *string
	if e := strings.TrimSpace(in.Email); e != "" {
		if _, err := mail.ParseAddress(e); err != nil || strings.ContainsAny(e, "<> ") {
			return false, errors.New("seed: email admin không hợp lệ")
		}
		email = &e
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		return false, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return false, fmt.Errorf("seed: sinh id: %w", err)
	}
	tag, err := pool.Exec(ctx, `
INSERT INTO "user" (id, full_name, phone, email, password_hash, is_platform_admin, updated_at)
VALUES ($1, $2, $3, $4, $5, true, now())
ON CONFLICT DO NOTHING`, id, in.FullName, phone, email, hash)
	if err != nil {
		return false, fmt.Errorf("seed: tạo admin: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// Id cố định của dữ liệu mẫu, giữ như bản NestJS để tài liệu và test dùng chung.
var (
	HtxCayTrom = uuid.MustParse("0b5e1f7a-3c2d-4e8f-9a10-000000000001")
	HtxTanPhu  = uuid.MustParse("0b5e1f7a-3c2d-4e8f-9a10-000000000002")
)

// DemoUser là tài khoản mẫu.
type DemoUser struct {
	ID       uuid.UUID
	FullName string
	Phone    string
	Admin    bool
}

// Tài khoản mẫu; mật khẩu chung do người chạy seed đặt (SEED_PASSWORD).
var (
	DemoAdmin = DemoUser{uuid.MustParse("7d1c2b3a-0000-4000-8000-000000000001"), "Admin Mekong Green", "0900000001", true}
	DemoLoc   = DemoUser{uuid.MustParse("7d1c2b3a-0000-4000-8000-000000000002"), "Phan Văn Lộc", "0939117871", false}
	DemoSang  = DemoUser{uuid.MustParse("7d1c2b3a-0000-4000-8000-000000000003"), "Ngô Văn Sang", "0916404515", false}
	DemoMai   = DemoUser{uuid.MustParse("7d1c2b3a-0000-4000-8000-000000000004"), "Trần Thị Mai", "0907555123", false}
)

type demoHtx struct {
	id             uuid.UUID
	name, regNo    string
	address        string
	enabledModules []shared.ModuleKey
}

// demoMembership: Quản lý HTX không có chức vụ, quyền tính theo vai trò; Thành viên HTX nhận quyền gợi ý theo chức vụ.
type demoMembership struct {
	id       uuid.UUID
	user     DemoUser
	htxID    uuid.UUID
	role     shared.Role
	position *shared.Position
}

type demoStaffProfile struct {
	id       uuid.UUID
	htxID    uuid.UUID
	code     string
	fullName string
	hamlet   string
	areaHa   string
}

var (
	demoHtxs = []demoHtx{
		{HtxCayTrom, "HTX Nông nghiệp Cây Trôm", "1501234567", "Tân Phú, An Giang", shared.Modules()},
		// HTX Tân Phú không bật module Thành viên HTX: Quản lý HTX cũng không thấy module này.
		{HtxTanPhu, "HTX Tân Phú", "1501778120", "Ấp 1, xã Tân Phú, An Giang",
			[]shared.ModuleKey{shared.ModulePlan, shared.ModuleDiary, shared.ModuleInventory, shared.ModuleTask, shared.ModuleLinking}},
	}
	demoUsers       = []DemoUser{DemoAdmin, DemoLoc, DemoSang, DemoMai}
	technician      = shared.PositionTechnician
	demoMemberships = []demoMembership{
		// Mỗi tài khoản thuộc đúng một HTX (ADR 0008); Admin không có membership.
		{uuid.MustParse("5a6b7c8d-0000-4000-8000-000000000001"), DemoLoc, HtxTanPhu, shared.RoleManager, nil},
		{uuid.MustParse("5a6b7c8d-0000-4000-8000-000000000003"), DemoSang, HtxCayTrom, shared.RoleStaff, &technician},
		{uuid.MustParse("5a6b7c8d-0000-4000-8000-000000000004"), DemoMai, HtxCayTrom, shared.RoleManager, nil},
	}
	demoStaffProfiles = []demoStaffProfile{
		{uuid.MustParse("3c4d5e6f-0000-4000-8000-000000000001"), HtxCayTrom, "TV-0001", "Nguyễn Văn Ba", "Ấp Tân Thạnh", "2.5"},
		{uuid.MustParse("3c4d5e6f-0000-4000-8000-000000000002"), HtxCayTrom, "TV-0002", "Lê Thị Hoa", "Ấp Tân Thạnh", "1.8"},
		{uuid.MustParse("3c4d5e6f-0000-4000-8000-000000000004"), HtxCayTrom, "TV-0003", "Trần Văn Út", "Ấp Tân Hòa", "1.2"},
		{uuid.MustParse("3c4d5e6f-0000-4000-8000-000000000003"), HtxTanPhu, "TV-0001", "Võ Văn Tư", "Ấp 1", "3.2"},
	}
)

// Danh mục vật nuôi mẫu (Diệu chốt 10/12, ADR 0013): 2 cấp Vật nuôi → Giống, giống có thời gian nuôi và đơn vị
// xuất chuồng; loại máy lĩnh vực Chăn nuôi. Id cố định để chạy lại không thêm trùng.
type demoLivestock struct {
	id     uuid.UUID
	name   string
	breeds []demoBreed
}

type demoBreed struct {
	id                             uuid.UUID
	name                           string
	raisingDaysMin, raisingDaysMax int
	yieldUnit                      shared.YieldUnit
}

type demoMachineType struct {
	id       uuid.UUID
	name     string
	stage    shared.FarmingStage
	workUnit shared.WorkUnit
	domain   shared.MachineDomain
}

var (
	demoLivestocks = []demoLivestock{
		{uuid.MustParse("4e5f6a7b-0000-4000-8000-000000000001"), "Bò", []demoBreed{
			{uuid.MustParse("4e5f6a7b-0000-4000-8000-000000000101"), "Bò lai Sind", 365, 540, shared.YieldUnitTon},
			{uuid.MustParse("4e5f6a7b-0000-4000-8000-000000000102"), "Bò vàng", 365, 450, shared.YieldUnitTon},
		}},
		{uuid.MustParse("4e5f6a7b-0000-4000-8000-000000000002"), "Heo", []demoBreed{
			{uuid.MustParse("4e5f6a7b-0000-4000-8000-000000000201"), "Heo thịt", 150, 180, shared.YieldUnitKg},
		}},
		{uuid.MustParse("4e5f6a7b-0000-4000-8000-000000000003"), "Gà", []demoBreed{
			{uuid.MustParse("4e5f6a7b-0000-4000-8000-000000000301"), "Gà ta", 90, 120, shared.YieldUnitKg},
		}},
	}
	demoLivestockMachines = []demoMachineType{
		{uuid.MustParse("4e5f6a7b-0000-4000-8000-000000000901"), "Máy băm cỏ", shared.FarmingStageCareSpraying,
			shared.WorkUnitMachineHour, shared.MachineDomainLivestock},
	}
)

// DemoSummary đếm bản ghi mẫu vừa thêm.
type DemoSummary struct {
	Htx, Users, Memberships, StaffProfiles   int64
	Livestock, LivestockBreeds, MachineTypes int64
}

// Demo thêm 2 HTX, 4 tài khoản (Admin, 2 Quản lý HTX, 1 Thành viên HTX; mật khẩu chung password), quyền gợi ý theo
// chức vụ cho Thành viên HTX, 4 hồ sơ Thành viên HTX, danh mục vật nuôi mẫu (3 vật nuôi, 4 giống, 1 loại máy
// Chăn nuôi; người tạo là Admin mẫu). Chạy trong một transaction; bản ghi đã có được giữ nguyên.
func Demo(ctx context.Context, pool *pgxpool.Pool, password string) (DemoSummary, error) {
	var sum DemoSummary
	if password == "" {
		return sum, errors.New("seed: thiếu mật khẩu cho tài khoản mẫu")
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return sum, err
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		for _, h := range demoHtxs {
			n, err := exec(ctx, tx, `
INSERT INTO htx (id, name, registration_no, address, updated_at) VALUES ($1, $2, $3, $4, now())
ON CONFLICT DO NOTHING`, h.id, h.name, h.regNo, h.address)
			if err != nil {
				return fmt.Errorf("seed: thêm HTX: %w", err)
			}
			sum.Htx += n
			for _, m := range shared.Modules() {
				if _, err := exec(ctx, tx, `
INSERT INTO htx_module (htx_id, module, enabled, updated_at) VALUES ($1, $2, $3, now())
ON CONFLICT DO NOTHING`, h.id, string(m), slices.Contains(h.enabledModules, m)); err != nil {
					return fmt.Errorf("seed: bật module: %w", err)
				}
			}
		}
		for _, u := range demoUsers {
			n, err := exec(ctx, tx, `
INSERT INTO "user" (id, full_name, phone, password_hash, is_platform_admin, updated_at) VALUES ($1, $2, $3, $4, $5, now())
ON CONFLICT DO NOTHING`, u.ID, u.FullName, u.Phone, hash, u.Admin)
			if err != nil {
				return fmt.Errorf("seed: thêm tài khoản: %w", err)
			}
			sum.Users += n
		}
		for _, m := range demoMemberships {
			n, err := exec(ctx, tx, `
INSERT INTO membership (id, user_id, htx_id, role, position) SELECT $1, $2, $3, $4::htx_role, $5::"position"
WHERE EXISTS (SELECT 1 FROM "user" WHERE id = $2)
ON CONFLICT DO NOTHING`, m.id, m.user.ID, m.htxID, string(m.role), (*string)(m.position))
			if err != nil {
				return fmt.Errorf("seed: thêm membership: %w", err)
			}
			sum.Memberships += n
			if n == 0 || m.position == nil {
				continue // membership đã có (giữ quyền đã chỉnh trên Admin) hoặc Quản lý HTX (quyền theo vai trò)
			}
			for mod, level := range shared.DefaultPermissions(*m.position) {
				if _, err := exec(ctx, tx, `
INSERT INTO user_permission (membership_id, module, level) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
					m.id, string(mod), string(level)); err != nil {
					return fmt.Errorf("seed: cấp quyền: %w", err)
				}
			}
		}
		for _, p := range demoStaffProfiles {
			n, err := exec(ctx, tx, `
INSERT INTO staff_profile (id, htx_id, code, full_name, hamlet, crop_area_ha, updated_at)
VALUES ($1, $2, $3, $4, $5, $6::numeric, now())
ON CONFLICT DO NOTHING`, p.id, p.htxID, p.code, p.fullName, p.hamlet, p.areaHa)
			if err != nil {
				return fmt.Errorf("seed: thêm hồ sơ Thành viên HTX: %w", err)
			}
			sum.StaffProfiles += n
		}
		// Mã TV-xxxx của hồ sơ mẫu đặt sẵn, nên đưa bộ đếm lên theo để lần thêm thành viên sau không cấp trùng mã.
		if _, err := exec(ctx, tx, `
INSERT INTO doc_counter (htx_id, kind, year, last)
SELECT htx_id, $1, 0, max(substring(code FROM 4)::int) FROM staff_profile WHERE code ~ '^TV-\d{1,9}$' GROUP BY htx_id
ON CONFLICT (htx_id, kind, year) DO UPDATE SET last = GREATEST(doc_counter.last, EXCLUDED.last)`, doccode.Staff); err != nil {
			return fmt.Errorf("seed: đồng bộ bộ đếm mã thành viên: %w", err)
		}
		return demoLivestockCatalog(ctx, tx, &sum)
	})
	return sum, err
}

// demoLivestockCatalog thêm vật nuôi, giống, loại máy Chăn nuôi mẫu. Chỉ thêm khi tài khoản Admin mẫu có (người
// tạo) và, với giống, khi vật nuôi mẫu có; tên đã có (Admin tự tạo trước) thì bỏ qua, không báo lỗi.
func demoLivestockCatalog(ctx context.Context, tx pgx.Tx, sum *DemoSummary) error {
	admin := DemoAdmin.ID
	for _, l := range demoLivestocks {
		n, err := exec(ctx, tx, `
INSERT INTO livestock (id, name, created_by, updated_by) SELECT $1, $2, $3, $3
WHERE EXISTS (SELECT 1 FROM "user" WHERE id = $3)
ON CONFLICT DO NOTHING`, l.id, l.name, admin)
		if err != nil {
			return fmt.Errorf("seed: thêm vật nuôi: %w", err)
		}
		sum.Livestock += n
		for _, b := range l.breeds {
			n, err := exec(ctx, tx, `
INSERT INTO livestock_breed (id, livestock_id, name, raising_days_min, raising_days_max, yield_unit, created_by, updated_by)
SELECT $1, $2, $3, $4, $5, $6, $7, $7
WHERE EXISTS (SELECT 1 FROM livestock WHERE id = $2) AND EXISTS (SELECT 1 FROM "user" WHERE id = $7)
ON CONFLICT DO NOTHING`, b.id, l.id, b.name, b.raisingDaysMin, b.raisingDaysMax, string(b.yieldUnit), admin)
			if err != nil {
				return fmt.Errorf("seed: thêm giống vật nuôi: %w", err)
			}
			sum.LivestockBreeds += n
		}
	}
	for _, m := range demoLivestockMachines {
		n, err := exec(ctx, tx, `
INSERT INTO machine_type (id, name, farming_stage, all_crops, crop_groups, work_unit, domain, created_by, updated_by)
SELECT $1, $2, $3, false, '{}', $4, $5, $6, $6
WHERE EXISTS (SELECT 1 FROM "user" WHERE id = $6)
ON CONFLICT DO NOTHING`, m.id, m.name, string(m.stage), string(m.workUnit), string(m.domain), admin)
		if err != nil {
			return fmt.Errorf("seed: thêm loại máy Chăn nuôi: %w", err)
		}
		sum.MachineTypes += n
	}
	return nil
}

var phoneRe = regexp.MustCompile(`^0\d{9}$`)

// normalizePhone chuẩn hóa SĐT như lúc đăng nhập (normalizePhone của packages/shared): bỏ dấu cách, chấm,
// gạch ngang; +84 thành 0.
func normalizePhone(in string) string {
	p := strings.Map(func(r rune) rune {
		if r == '.' || r == '-' || unicode.IsSpace(r) {
			return -1
		}
		return r
	}, in)
	if rest, ok := strings.CutPrefix(p, "+84"); ok {
		return "0" + rest
	}
	return p
}

func exec(ctx context.Context, tx pgx.Tx, sql string, args ...any) (int64, error) {
	tag, err := tx.Exec(ctx, sql, args...)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
