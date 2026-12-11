package htx

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auditlog"
	platformauth "github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// Filter là bộ lọc danh sách HTX (FN-06 B1).
type Filter struct {
	Status   *api.RecordStatus
	Q        *string
	Page     *int
	PageSize *int
}

// Info là thông tin HTX module khác cần (module tài khoản kiểm HTX tồn tại và module đã bật).
type Info struct {
	ID             uuid.UUID
	Name           string
	Active         bool
	EnabledModules []shared.ModuleKey
}

// Service là nghiệp vụ HTX phía Admin. Hàm có actor nhận Admin đã qua access.RequirePlatformAdmin.
type Service interface {
	List(ctx context.Context, f Filter) (api.HtxList, error)
	// Get trả chi tiết HTX cho Admin actor và ghi nhật ký truy cập (auditlog.ActionView).
	Get(ctx context.Context, actor, id uuid.UUID) (api.HtxDetail, error)
	Create(ctx context.Context, actor uuid.UUID, in api.HtxInput) (api.HtxDetail, error)
	Update(ctx context.Context, actor, id uuid.UUID, in api.HtxInput) (api.HtxDetail, error)
	SetStatus(ctx context.Context, actor, id uuid.UUID, status api.RecordStatus) (api.HtxDetail, error)
	// Info trả nil khi HTX không tồn tại.
	Info(ctx context.Context, id uuid.UUID) (*Info, error)
	// ManagerIDs trả tài khoản Quản lý HTX đang hoạt động (nhận thông báo hợp đồng chờ ký, lô chờ duyệt; G6).
	ManagerIDs(ctx context.Context, htxID uuid.UUID) ([]uuid.UUID, error)
	// IDsByRegistration trả id HTX theo số ĐKKD đã chuẩn hóa chữ thường (mã HTX trong file Excel, FN-08 B4).
	IDsByRegistration(ctx context.Context) (map[string]uuid.UUID, error)
	// RegistrationOptions trả số ĐKKD và tên các HTX đang hoạt động, xếp theo tên (danh sách chọn Mã HTX trong file
	// Excel mẫu, FN-08 B4).
	RegistrationOptions(ctx context.Context) ([]RegistrationOption, error)

	// Phần HTX tự khai (FN-12). htxID đã qua access.Guard; actor là Quản lý HTX ở hàm ghi.
	Profile(ctx context.Context, htxID uuid.UUID, canEdit bool) (api.HtxProfile, error)
	SaveProfile(ctx context.Context, htxID, actor uuid.UUID, in api.HtxProfileInput) (api.HtxProfile, error)
	ProfileStatus(ctx context.Context, htxID uuid.UUID) (ProfileStatus, error)
	LandAreaHistory(ctx context.Context, htxID uuid.UUID) (api.LandAreaHistory, error)
	Terms(ctx context.Context, htxID uuid.UUID) (api.Terms, error)
	AcceptTerms(ctx context.Context, htxID, actor uuid.UUID, in api.AcceptTermsInput) (api.Terms, error)
}

type service struct {
	repo *repository
	now  func() time.Time
}

var _ Service = (*service)(nil)

// vnZone là giờ Việt Nam: ĐVHC còn hiệu lực tính theo ngày hôm nay ở Việt Nam.
var vnZone = time.FixedZone("ICT", 7*3600)

func today(now time.Time) time.Time {
	y, m, d := now.In(vnZone).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// values là HtxInput đã kiểm và làm sạch.
type values struct {
	name, regNo, representative, phone string
	province, commune                  string
	hamlet, street                     *string
	modules                            map[shared.ModuleKey]bool
}

func tooLong(s string, n int) bool { return utf8.RuneCountInString(s) > n }

// check kiểm HtxInput (FN-06 B2, ngoại lệ, BR-02, BR-06, BR-07). Địa chỉ ĐVHC kiểm với DB trong checkAddress.
func check(in api.HtxInput) (values, error) {
	var fe httpx.FieldErrors
	v := values{
		name:           httpx.CleanText(in.Name),
		regNo:          httpx.CleanText(in.RegistrationNo),
		representative: httpx.CleanText(in.Representative),
		phone:          platformauth.NormalizePhone(in.RepresentativePhone),
		province:       httpx.CleanText(in.ProvinceCode),
		commune:        httpx.CleanText(in.CommuneCode),
		hamlet:         httpx.OptionalText(in.Hamlet),
		street:         httpx.OptionalText(in.StreetAddress),
		modules:        map[shared.ModuleKey]bool{},
	}
	switch {
	case v.name == "":
		fe.Add("name", "Nhập tên HTX")
	case tooLong(v.name, 200):
		fe.Add("name", "Tên HTX tối đa 200 ký tự")
	}
	switch {
	case v.regNo == "":
		fe.Add("registrationNo", "Nhập số ĐKKD")
	case tooLong(v.regNo, 50):
		fe.Add("registrationNo", "Số ĐKKD tối đa 50 ký tự")
	}
	switch {
	case v.representative == "":
		fe.Add("representative", "Nhập người đại diện")
	case tooLong(v.representative, 200):
		fe.Add("representative", "Tên người đại diện tối đa 200 ký tự")
	}
	if !platformauth.ValidPhone(v.phone) {
		fe.Add("representativePhone", "SĐT đại diện phải đủ 10 số")
	}
	if v.province == "" {
		fe.Add("provinceCode", "Chọn tỉnh")
	}
	if v.commune == "" {
		fe.Add("communeCode", "Chọn xã/phường")
	}
	if v.hamlet != nil && tooLong(*v.hamlet, 200) {
		fe.Add("hamlet", "Ấp tối đa 200 ký tự")
	}
	if v.street != nil && tooLong(*v.street, 200) {
		fe.Add("streetAddress", "Số nhà tối đa 200 ký tự")
	}
	for _, m := range in.Modules {
		if !m.Valid() {
			fe.Add("modules", "Module không hợp lệ")
			break
		}
		v.modules[shared.ModuleKey(m)] = true
	}
	// Thiết kế WebThemHTX/WebSuaHTX: không có module luôn bật, nhưng HTX phải bật ít nhất một module.
	if len(in.Modules) == 0 {
		fe.Add("modules", "Bật ít nhất một module")
	}
	return v, fe.Err()
}

// checkAddress kiểm tỉnh còn hiệu lực và xã thuộc tỉnh đó (BR-07).
func (s *service) checkAddress(ctx context.Context, v values) error {
	ok, err := s.repo.validAddress(ctx, v.province, v.commune, today(s.now()))
	if err != nil {
		return err
	}
	if !ok {
		return httpx.InvalidField("communeCode", "Xã/phường không thuộc tỉnh đã chọn hoặc đã hết hiệu lực")
	}
	return nil
}

// checkRegistration chặn trùng số ĐKKD (BR-01, AC-02); exclude là HTX đang sửa.
func (s *service) checkRegistration(ctx context.Context, regNo string, exclude *uuid.UUID) error {
	name, err := s.repo.htxByRegistration(ctx, regNo, exclude)
	if err != nil {
		return err
	}
	if name != nil {
		return registrationTaken(*name)
	}
	return nil
}

func registrationTaken(name string) error {
	// Câu thiết kế KhaiBaoHTXLoi: "Số ĐKKD này đã có HTX X đăng ký"; tên đã bắt đầu bằng "HTX" thì không lặp.
	if !strings.HasPrefix(strings.ToUpper(name), "HTX ") {
		name = "HTX " + name
	}
	return httpx.InvalidField("registrationNo", fmt.Sprintf("Số ĐKKD này đã có %s đăng ký", name))
}

func (s *service) Create(ctx context.Context, actor uuid.UUID, in api.HtxInput) (api.HtxDetail, error) {
	v, err := check(in)
	if err != nil {
		return api.HtxDetail{}, err
	}
	if err := s.checkAddress(ctx, v); err != nil {
		return api.HtxDetail{}, err
	}
	if err := s.checkRegistration(ctx, v.regNo, nil); err != nil {
		return api.HtxDetail{}, err
	}
	return s.repo.save(ctx, actor, nil, v, s.now())
}

func (s *service) Update(ctx context.Context, actor, id uuid.UUID, in api.HtxInput) (api.HtxDetail, error) {
	v, err := check(in)
	if err != nil {
		return api.HtxDetail{}, err
	}
	if err := s.checkAddress(ctx, v); err != nil {
		return api.HtxDetail{}, err
	}
	if err := s.checkRegistration(ctx, v.regNo, &id); err != nil {
		return api.HtxDetail{}, err
	}
	return s.repo.save(ctx, actor, &id, v, s.now())
}

func (s *service) SetStatus(ctx context.Context, actor, id uuid.UUID, status api.RecordStatus) (api.HtxDetail, error) {
	if !status.Valid() {
		return api.HtxDetail{}, httpx.InvalidField("status", "Trạng thái không hợp lệ")
	}
	return s.repo.setStatus(ctx, actor, id, status, s.now())
}

func (s *service) Get(ctx context.Context, actor, id uuid.UUID) (api.HtxDetail, error) {
	d, err := s.repo.get(ctx, s.repo.pool, id)
	if err != nil {
		return d, err
	}
	if err := auditlog.Access(ctx, s.repo.pool, actor, &id, auditlog.ActionView, "htx", id.String(), s.now()); err != nil {
		return api.HtxDetail{}, err
	}
	return d, nil
}

func (s *service) List(ctx context.Context, f Filter) (api.HtxList, error) {
	page, size := httpx.Paging(f.Page, f.PageSize)
	return s.repo.list(ctx, f.Status, httpx.LikePattern(f.Q), page, size)
}

func (s *service) Info(ctx context.Context, id uuid.UUID) (*Info, error) {
	return s.repo.info(ctx, id)
}

func (s *service) IDsByRegistration(ctx context.Context) (map[string]uuid.UUID, error) {
	return s.repo.idsByRegistration(ctx)
}

// RegistrationOption là một HTX trong danh sách chọn Mã HTX.
type RegistrationOption struct {
	Code string
	Name string
}

func (s *service) RegistrationOptions(ctx context.Context) ([]RegistrationOption, error) {
	return s.repo.registrationOptions(ctx)
}

// sortModules sắp module theo thứ tự hiển thị của shared.json.
func sortModules(in []string) []api.ModuleKey {
	order := shared.Modules()
	out := make([]api.ModuleKey, 0, len(in))
	for _, m := range order {
		if slices.Contains(in, string(m)) {
			out = append(out, api.ModuleKey(m))
		}
	}
	return out
}

func (s *service) ManagerIDs(ctx context.Context, htxID uuid.UUID) ([]uuid.UUID, error) {
	return s.repo.managerIDs(ctx, htxID)
}
