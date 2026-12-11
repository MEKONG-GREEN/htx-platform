package account

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/htx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auditlog"
	platformauth "github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/mail"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/pii"
)

// MaxResetBatch là số tài khoản tối đa mỗi lần đặt lại mật khẩu (cùng giới hạn 500 dòng của FN-08 BR-08).
const MaxResetBatch = 500

// Filter là bộ lọc danh sách tài khoản (FN-08 B1; htxID là tab Người dùng của HTX, FN-07 B1).
type Filter struct {
	HtxID    *uuid.UUID
	Role     *api.AccountRole
	Status   *api.RecordStatus
	Q        *string
	Page     *int
	PageSize *int
}

// Service là nghiệp vụ tài khoản phía Admin. Hàm có actor nhận Admin đã qua access.RequirePlatformAdmin.
type Service interface {
	List(ctx context.Context, f Filter) (api.AccountList, error)
	// Get trả chi tiết tài khoản (SĐT đầy đủ) cho Admin actor và ghi nhật ký truy cập (auditlog.ActionView).
	Get(ctx context.Context, actor, id uuid.UUID) (api.Account, error)
	Create(ctx context.Context, actor uuid.UUID, in api.AccountInput) (api.AccountCreated, error)
	Update(ctx context.Context, actor, id uuid.UUID, in api.AccountUpdate) (api.Account, error)
	SetStatus(ctx context.Context, actor, id uuid.UUID, status api.RecordStatus) (api.Account, error)
	ResetPasswords(ctx context.Context, actor uuid.UUID, in api.ResetPasswordsInput) (api.PasswordResults, error)
	ResendActivation(ctx context.Context, actor, id uuid.UUID) (api.PasswordResult, error)
	OtpHistory(ctx context.Context) (api.OtpSettingHistory, error)
	// BulkTemplate, BulkCheck, BulkCreate: tạo tài khoản hàng loạt từ Excel (FN-08 B4, B5).
	BulkTemplate(ctx context.Context) ([]byte, error)
	BulkCheck(ctx context.Context, file io.Reader) (api.BulkCheck, error)
	BulkCreate(ctx context.Context, actor uuid.UUID, file io.Reader) (api.BulkResult, error)
}

type service struct {
	repo   *repository
	htx    htx.Service
	links  Links
	mailer mail.Sender
	logger *slog.Logger
	now    func() time.Time
	// mailWait: thời gian request chờ gửi email mật khẩu tạm (sendTempPasswords).
	mailWait time.Duration
}

var _ Service = (*service)(nil)

// List che SĐT phần giữa (NĐ 13/2023, kế hoạch G2); tìm theo SĐT đầy đủ vẫn được vì lọc ở SQL.
func (s *service) List(ctx context.Context, f Filter) (api.AccountList, error) {
	page, size := httpx.Paging(f.Page, f.PageSize)
	out, err := s.repo.list(ctx, f, httpx.LikePattern(f.Q), page, size)
	if err != nil {
		return out, err
	}
	for i := range out.Items {
		out.Items[i].Phone = pii.MaskPhone(out.Items[i].Phone)
	}
	if err := s.fillViewHtx(ctx, out.Items); err != nil {
		return out, err
	}
	return out, nil
}

// fillViewHtx điền HTX được xem (FN-07 B4) cho các tài khoản.
func (s *service) fillViewHtx(ctx context.Context, accs []api.Account) error {
	if s.links == nil || len(accs) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(accs))
	for _, a := range accs {
		ids = append(ids, a.Id)
	}
	g, err := s.links.Grants(ctx, ids)
	if err != nil {
		return err
	}
	for i := range accs {
		if v, ok := g[accs[i].Id]; ok {
			accs[i].ViewHtx = v
		}
	}
	return nil
}

// saveViewHtx lưu lựa chọn "Được xem dữ liệu của HTX" khi form gửi lên (nil là giữ nguyên).
func (s *service) saveViewHtx(ctx context.Context, actor, id uuid.UUID, htxID *uuid.UUID, ids *[]uuid.UUID) error {
	if s.links == nil || ids == nil {
		return nil
	}
	return s.links.SetGrants(ctx, actor, id, htxID, *ids)
}

// checkViewHtx kiểm lựa chọn trước khi lưu tài khoản.
func (s *service) checkViewHtx(ctx context.Context, id uuid.UUID, htxID *uuid.UUID, ids *[]uuid.UUID) error {
	if s.links == nil || ids == nil {
		return nil
	}
	return s.links.CheckGrants(ctx, id, htxID, *ids)
}

func (s *service) Get(ctx context.Context, actor, id uuid.UUID) (api.Account, error) {
	a, err := s.get(ctx, id)
	if err != nil {
		return a, err
	}
	if err := auditlog.Access(ctx, s.repo.pool, actor, a.HtxId, auditlog.ActionView, "user", id.String(), s.now()); err != nil {
		return api.Account{}, err
	}
	return a, nil
}

func (s *service) get(ctx context.Context, id uuid.UUID) (api.Account, error) {
	a, err := s.repo.get(ctx, s.repo.pool, id)
	if err != nil {
		return a, err
	}
	one := []api.Account{a}
	if err := s.fillViewHtx(ctx, one); err != nil {
		return api.Account{}, err
	}
	return one[0], nil
}

func (s *service) OtpHistory(ctx context.Context) (api.OtpSettingHistory, error) {
	return s.repo.otpHistory(ctx)
}

// profile là phần chung của form tạo và sửa đã kiểm.
type profile struct {
	fullName string
	email    *string
	role     api.AccountRole
	position *shared.Position
}

// requireEmail: công tắc OTP Bật thì tạo tài khoản phải có email (FN-07 ngoại lệ, FN-08 B2); sửa tài khoản thì
// không được xóa email đang có, tài khoản cũ chưa có email vẫn sửa được.
func checkProfile(fe *httpx.FieldErrors, fullName string, email *string, role api.AccountRole, position *api.Position, requireEmail bool) profile {
	p := profile{fullName: httpx.CleanText(fullName), role: role}
	switch {
	case p.fullName == "":
		fe.Add("fullName", "Nhập họ tên")
	case utf8.RuneCountInString(p.fullName) > 200:
		fe.Add("fullName", "Họ tên tối đa 200 ký tự")
	}
	if e := httpx.OptionalText(email); e != nil {
		norm, ok := platformauth.NormalizeEmail(*e)
		if ok {
			p.email = &norm
		} else {
			fe.Add("email", "Email không hợp lệ")
		}
	} else if requireEmail {
		fe.Add("email", "Nhập email để nhận mật khẩu tạm (công tắc OTP đang Bật)")
	}
	if !role.Valid() {
		fe.Add("role", "Chọn một vai trò")
	}
	// Chức vụ chỉ gợi ý quyền của Cán bộ HTX (ADR 0008); vai trò khác bỏ qua.
	if role == api.AccountRoleStaff && position != nil {
		if !position.Valid() {
			fe.Add("position", "Chức vụ không hợp lệ")
		} else {
			ps := shared.Position(*position)
			p.position = &ps
		}
	}
	return p
}

// checkPermissions kiểm quyền Cán bộ HTX (FN-07 B3, BR-01): chỉ module HTX đã bật, ít nhất một module Xem/Nhập.
// grants nil thì dùng quyền gợi ý theo chức vụ (bỏ module HTX chưa bật).
func checkPermissions(fe *httpx.FieldErrors, grants *api.PermissionGrants, position *shared.Position, enabled []shared.ModuleKey) map[shared.ModuleKey]shared.PermissionLevel {
	out := map[shared.ModuleKey]shared.PermissionLevel{}
	before := len(*fe)
	if grants == nil {
		if position != nil {
			for m, l := range shared.DefaultPermissions(*position) {
				if slices.Contains(enabled, m) {
					out[m] = l
				}
			}
		}
	} else {
		for key, level := range *grants {
			m := shared.ModuleKey(key)
			switch {
			case !slices.Contains(shared.Modules(), m):
				fe.Add("permissions."+key, "Module không hợp lệ")
				continue
			case !level.Valid():
				fe.Add("permissions."+key, "Mức quyền không hợp lệ")
				continue
			case level == api.PermissionLevelNone:
				continue
			case !slices.Contains(enabled, m):
				fe.Add("permissions."+key, "HTX chưa bật module này")
				continue
			}
			out[m] = shared.PermissionLevel(level)
		}
	}
	if len(out) == 0 && len(*fe) == before {
		fe.Add("permissions", "Chọn ít nhất một module được xem hoặc nhập")
	}
	return out
}

func (s *service) Create(ctx context.Context, actor uuid.UUID, in api.AccountInput) (api.AccountCreated, error) {
	otpOn, err := s.repo.otpEnabled(ctx)
	if err != nil {
		return api.AccountCreated{}, err
	}
	d, err := s.prepare(ctx, in, otpOn)
	if err != nil {
		return api.AccountCreated{}, err
	}
	if err := s.checkViewHtx(ctx, uuid.Nil, d.rec.htxID, in.ViewHtxIds); err != nil {
		return api.AccountCreated{}, err
	}
	acc, password, err := s.commit(ctx, actor, d)
	if err != nil {
		return api.AccountCreated{}, err
	}
	out := api.AccountCreated{Account: acc}
	if d.rec.otpOn {
		mails := []tempMail{{userID: acc.Id, msg: tempPasswordEmail(*d.rec.email, d.rec.fullName, d.rec.phone, password)}}
		out.EmailSent = s.sendTempPasswords(ctx, mails)[0] == mailSent
		if out.Account, err = s.get(ctx, acc.Id); err != nil {
			return out, err
		}
	} else {
		// FN-08 BR-06: mật khẩu chỉ trả một lần ở màn kết quả.
		out.Password = &password
	}
	if in.ViewHtxIds != nil && len(*in.ViewHtxIds) > 0 {
		if err := s.saveViewHtx(ctx, actor, out.Account.Id, d.rec.htxID, in.ViewHtxIds); err != nil {
			return out, err
		}
		if out.Account, err = s.get(ctx, out.Account.Id); err != nil {
			return out, err
		}
	}
	return out, nil
}

// draft là tài khoản mới đã kiểm xong (password rỗng thì tạo ngẫu nhiên khi lưu; hash có sẵn khi tạo hàng loạt đã băm
// trước song song).
type draft struct {
	rec      newAccount
	password string
	hash     string
}

// prepare kiểm form tạo tài khoản (FN-07 B2..B5, FN-08 B2, B3 và ngoại lệ), dùng chung cho tạo từng tài khoản và
// tạo hàng loạt từ Excel.
func (s *service) prepare(ctx context.Context, in api.AccountInput, otpOn bool) (draft, error) {
	var fe httpx.FieldErrors
	p := checkProfile(&fe, in.FullName, in.Email, in.Role, in.Position, otpOn)
	phone := platformauth.NormalizePhone(in.Phone)
	if !platformauth.ValidMobile(phone) {
		fe.Add("phone", "Số điện thoại không hợp lệ: 10 số, đầu số di động 03, 05, 07, 08, 09")
	}
	var (
		info *htx.Info
		err  error
	)
	if p.role == api.AccountRoleManager || p.role == api.AccountRoleStaff {
		if in.HtxId == nil {
			fe.Add("htxId", "Chọn HTX")
		} else if info, err = s.htx.Info(ctx, *in.HtxId); err != nil {
			return draft{}, err
		} else if info == nil {
			fe.Add("htxId", "HTX không tồn tại")
		} else if !info.Active {
			fe.Add("htxId", "HTX đã ngừng hoạt động")
		}
	}
	var perms map[shared.ModuleKey]shared.PermissionLevel
	if p.role == api.AccountRoleStaff && info != nil {
		perms = checkPermissions(&fe, in.Permissions, p.position, info.EnabledModules)
	}
	password := ""
	if !otpOn && in.Password != nil && *in.Password != "" {
		password = *in.Password
		for _, e := range platformauth.CheckNewPassword("password", password) {
			fe.Add(e.Path, e.Message)
		}
	}
	if err := fe.Err(); err != nil {
		return draft{}, err
	}
	if err := s.checkUnique(ctx, phone, p.email, nil); err != nil {
		return draft{}, err
	}
	rec := newAccount{
		fullName: p.fullName, phone: phone, email: p.email, role: p.role, position: p.position, perms: perms, otpOn: otpOn,
	}
	if info != nil {
		rec.htxID = &info.ID
		rec.htxName = info.Name
	}
	return draft{rec: rec, password: password}, nil
}

// commit băm mật khẩu (nếu chưa băm) và lưu tài khoản, trả tài khoản cùng mật khẩu tạm. Không gửi email: người gọi
// gửi sau khi lưu (sendTempPasswords), tạo hàng loạt thì gửi một lượt cho mọi dòng.
func (s *service) commit(ctx context.Context, actor uuid.UUID, d draft) (api.Account, string, error) {
	var err error
	password := d.password
	if password == "" {
		if password, err = platformauth.RandomPassword(); err != nil {
			return api.Account{}, "", err
		}
	}
	rec := d.rec
	rec.hash = d.hash
	if rec.hash == "" {
		if rec.hash, err = platformauth.HashPassword(password); err != nil {
			return api.Account{}, "", err
		}
	}
	if rec.id, err = uuid.NewV7(); err != nil {
		return api.Account{}, "", fmt.Errorf("account: tạo id: %w", err)
	}
	acc, err := s.repo.create(ctx, actor, rec, s.now())
	if err != nil {
		return api.Account{}, "", err
	}
	return acc, password, nil
}

// hashWorkers là số lần băm Argon2id (~19 MiB mỗi lần) chạy cùng lúc khi băm nhiều mật khẩu (tạo hàng loạt, đặt lại
// nhiều tài khoản): 500 mật khẩu băm lần lượt mất hàng chục giây, gần WriteTimeout của API.
const hashWorkers = 4

// hashPasswords băm các mật khẩu song song (tối đa hashWorkers cùng lúc), giữ thứ tự.
func hashPasswords(passwords []string) ([]string, error) {
	out := make([]string, len(passwords))
	errs := make([]error, len(passwords))
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(hashWorkers, len(passwords)) {
		wg.Go(func() {
			for i := range next {
				out[i], errs[i] = platformauth.HashPassword(passwords[i])
			}
		})
	}
	for i := range passwords {
		next <- i
	}
	close(next)
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return out, nil
}

// checkUnique chặn trùng SĐT (FN-07, FN-08 ngoại lệ) và email; exclude là tài khoản đang sửa.
func (s *service) checkUnique(ctx context.Context, phone string, email *string, exclude *uuid.UUID) error {
	var fe httpx.FieldErrors
	if phone != "" {
		owner, err := s.repo.ownerByPhone(ctx, phone, exclude)
		if err != nil {
			return err
		}
		if owner != nil {
			fe.Add("phone", fmt.Sprintf("Số này đã là người dùng %s (%s)", owner.name, owner.where()))
		}
	}
	if email != nil {
		owner, err := s.repo.ownerByEmail(ctx, *email, exclude)
		if err != nil {
			return err
		}
		if owner != nil {
			fe.Add("email", fmt.Sprintf("Email này đã dùng cho tài khoản %s (%s)", owner.name, owner.where()))
		}
	}
	return fe.Err()
}

func (s *service) Update(ctx context.Context, actor, id uuid.UUID, in api.AccountUpdate) (api.Account, error) {
	otpOn, err := s.repo.otpEnabled(ctx)
	if err != nil {
		return api.Account{}, err
	}
	cur, err := s.get(ctx, id)
	if err != nil {
		return api.Account{}, err
	}
	var fe httpx.FieldErrors
	p := checkProfile(&fe, in.FullName, in.Email, in.Role, in.Position, otpOn && cur.Email != nil)
	if p.role.Valid() && (cur.Role == api.AccountRoleAdmin) != (p.role == api.AccountRoleAdmin) {
		fe.Add("role", "Không đổi được giữa Admin và vai trò trong HTX; tạo tài khoản mới")
	}
	var perms map[shared.ModuleKey]shared.PermissionLevel
	if p.role == api.AccountRoleStaff && cur.HtxId != nil {
		info, err := s.htx.Info(ctx, *cur.HtxId)
		if err != nil {
			return api.Account{}, err
		}
		if info == nil {
			return api.Account{}, apperr.New(shared.CodeNotFound)
		}
		grants := in.Permissions
		if grants == nil && cur.Role == api.AccountRoleStaff {
			// Không gửi quyền: giữ quyền đang có, bỏ module HTX đã tắt.
			keep := api.PermissionGrants{}
			for k, l := range cur.Permissions {
				if slices.Contains(info.EnabledModules, shared.ModuleKey(k)) {
					keep[k] = l
				}
			}
			grants = &keep
		}
		perms = checkPermissions(&fe, grants, p.position, info.EnabledModules)
	}
	if err := fe.Err(); err != nil {
		return api.Account{}, err
	}
	if err := s.checkUnique(ctx, "", p.email, &id); err != nil {
		return api.Account{}, err
	}
	if err := s.checkViewHtx(ctx, id, cur.HtxId, in.ViewHtxIds); err != nil {
		return api.Account{}, err
	}
	if _, err := s.repo.update(ctx, actor, id, accountChange{
		fullName: p.fullName, email: p.email, role: p.role, position: p.position, perms: perms,
	}, s.now()); err != nil {
		return api.Account{}, err
	}
	if err := s.saveViewHtx(ctx, actor, id, cur.HtxId, in.ViewHtxIds); err != nil {
		return api.Account{}, err
	}
	return s.get(ctx, id)
}

func (s *service) SetStatus(ctx context.Context, actor, id uuid.UUID, status api.RecordStatus) (api.Account, error) {
	if !status.Valid() {
		return api.Account{}, httpx.InvalidField("status", "Trạng thái không hợp lệ")
	}
	if actor == id && status == api.RecordStatusInactive {
		return api.Account{}, httpx.InvalidField("status", "Không tự khóa tài khoản đang dùng")
	}
	if _, err := s.repo.setStatus(ctx, actor, id, status, s.now()); err != nil {
		return api.Account{}, err
	}
	return s.get(ctx, id)
}

// ResetPasswords đặt lại mật khẩu (FN-08 luồng phụ). Công tắc Bật: mật khẩu tạm gửi email, bắt đổi lần đầu.
// Tắt: mật khẩu Admin nhập hoặc tạo ngẫu nhiên, trả một lần. Mọi phiên cũ bị thu hồi.
func (s *service) ResetPasswords(ctx context.Context, actor uuid.UUID, in api.ResetPasswordsInput) (api.PasswordResults, error) {
	ids := make([]uuid.UUID, 0, len(in.AccountIds))
	for _, id := range in.AccountIds {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 || len(ids) > MaxResetBatch {
		return api.PasswordResults{}, httpx.InvalidField("accountIds", fmt.Sprintf("Chọn từ 1 đến %d tài khoản", MaxResetBatch))
	}
	otpOn, err := s.repo.otpEnabled(ctx)
	if err != nil {
		return api.PasswordResults{}, err
	}
	common := ""
	if !otpOn && in.Password != nil && *in.Password != "" {
		common = *in.Password
		if bad := platformauth.CheckNewPassword("password", common); len(bad) > 0 {
			return api.PasswordResults{}, httpx.Invalid(bad...)
		}
	}
	targets, err := s.repo.resetTargets(ctx, ids)
	if err != nil {
		return api.PasswordResults{}, err
	}
	if len(targets) != len(ids) {
		return api.PasswordResults{}, apperr.New(shared.CodeNotFound)
	}
	var fe httpx.FieldErrors
	if otpOn {
		for _, t := range targets {
			if t.email == nil {
				fe.Add("accountIds", fmt.Sprintf("Tài khoản %s chưa có email để nhận mật khẩu tạm", t.fullName))
			}
		}
	}
	if err := fe.Err(); err != nil {
		return api.PasswordResults{}, err
	}
	passwords := make([]string, len(targets))
	for i := range targets {
		passwords[i] = common
		if passwords[i] == "" {
			if passwords[i], err = platformauth.RandomPassword(); err != nil {
				return api.PasswordResults{}, err
			}
		}
	}
	hashes, err := hashPasswords(passwords)
	if err != nil {
		return api.PasswordResults{}, err
	}
	resets := make([]passwordReset, len(targets))
	for i, t := range targets {
		resets[i] = passwordReset{target: t, password: passwords[i], hash: hashes[i]}
	}
	if err := s.repo.resetPasswords(ctx, actor, resets, otpOn, s.now()); err != nil {
		return api.PasswordResults{}, err
	}
	out := api.PasswordResults{Items: make([]api.PasswordResult, len(resets))}
	var mails []tempMail
	for i, r := range resets {
		out.Items[i] = api.PasswordResult{AccountId: r.target.id, FullName: r.target.fullName, Phone: r.target.phone}
		if otpOn {
			mails = append(mails, tempMail{userID: r.target.id,
				msg: tempPasswordEmail(*r.target.email, r.target.fullName, r.target.phone, r.password)})
		} else {
			pw := r.password
			out.Items[i].Password = &pw
		}
	}
	// Công tắc Bật thì mọi mục đều có email (đã kiểm ở trên), mails cùng thứ tự với Items.
	for i, st := range s.sendTempPasswords(ctx, mails) {
		out.Items[i].EmailSent = st == mailSent
	}
	return out, nil
}

// ResendActivation gửi lại mật khẩu tạm khi lần gửi trước thất bại (FN-07 ngoại lệ); chỉ khi công tắc OTP Bật.
func (s *service) ResendActivation(ctx context.Context, actor, id uuid.UUID) (api.PasswordResult, error) {
	otpOn, err := s.repo.otpEnabled(ctx)
	if err != nil {
		return api.PasswordResult{}, err
	}
	if !otpOn {
		return api.PasswordResult{}, apperr.New(shared.CodeOtpDisabled)
	}
	res, err := s.ResetPasswords(ctx, actor, api.ResetPasswordsInput{AccountIds: []uuid.UUID{id}})
	if err != nil {
		return api.PasswordResult{}, err
	}
	return res.Items[0], nil
}
