package htx

import (
	"context"
	"fmt"
	"math/big"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	platformauth "github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// Phần HTX tự khai (BRD v1.8 FN-12): điều khoản, hồ sơ, diện tích sản xuất theo nhóm cây. Route ở /v1/htx, HTX lấy
// từ header X-Htx-Id đã qua access.Guard; mọi truy vấn lọc theo htxID.

// ProfileStatus là trạng thái khai báo HTX cho trang chủ (FN-28), bước tiếp theo trên app và vị trí trụ sở cho
// thời tiết (FN-29). HqLat, HqLng là chuỗi số thập phân, nil khi chưa có vị trí.
type ProfileStatus struct {
	Name          string
	TermsAccepted bool
	Declared      bool
	HqLat, HqLng  *string
}

var (
	// areaRe: diện tích (ha) dạng chuỗi, tối đa 3 chữ số lẻ, dấu chấm (khớp Quantity trong openapi.yaml).
	areaRe = regexp.MustCompile(`^\d{1,9}(\.\d{1,3})?$`)
	// coordRe: vĩ độ, kinh độ dạng chuỗi, tối đa 6 chữ số lẻ.
	coordRe = regexp.MustCompile(`^-?\d{1,3}(\.\d{1,6})?$`)
	// maxTotalArea: tổng diện tích lớn nhất cột htx_land_version.total_area_ha (NUMERIC(12,3)) lưu được.
	maxTotalArea, _ = new(big.Rat).SetString("999999999.999")
)

// parseArea đọc diện tích lớn hơn 0; ok = false khi sai dạng hoặc bằng 0.
func parseArea(s string) (*big.Rat, bool) {
	s = strings.TrimSpace(s)
	if !areaRe.MatchString(s) {
		return nil, false
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok || r.Sign() <= 0 {
		return nil, false
	}
	return r, true
}

// parseGPS đọc cặp vĩ độ, kinh độ: cả hai trống là chưa có; chỉ một bên, sai dạng hoặc ngoài khoảng thì lỗi.
func parseGPS(fe *httpx.FieldErrors, latPath, lngPath string, lat, lng *string) (*string, *string) {
	la, lo := httpx.OptionalText(lat), httpx.OptionalText(lng)
	if la == nil && lo == nil {
		return nil, nil
	}
	check := func(path string, v *string, limit int64) bool {
		if v == nil || !coordRe.MatchString(*v) {
			fe.Add(path, "Tọa độ không hợp lệ")
			return false
		}
		r, _ := new(big.Rat).SetString(*v)
		if r.Cmp(new(big.Rat).SetInt64(limit)) > 0 || r.Cmp(new(big.Rat).SetInt64(-limit)) < 0 {
			fe.Add(path, "Tọa độ không hợp lệ")
			return false
		}
		return true
	}
	okLat, okLng := check(latPath, la, 90), check(lngPath, lo, 180)
	if !okLat || !okLng {
		return nil, nil
	}
	return la, lo
}

// formatArea viết big.Rat thành chuỗi thập phân gọn ("86.5", "123").
func formatArea(r *big.Rat) string {
	return trimZeros(r.FloatString(3))
}

// trimZeros bỏ số 0 thừa sau dấu chấm ("35.000" → "35", "0.350" → "0.35").
func trimZeros(s string) string {
	if !strings.Contains(s, ".") {
		return s
	}
	return strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
}

// profileValues là HtxProfileInput đã kiểm.
type profileValues struct {
	regNo, representative, phone string
	province, commune            string
	hamlet, street               *string
	households                   *int
	lat, lng                     *string
	// areas là diện tích theo cây trồng (theo thứ tự gửi lên); area là tổng của chúng.
	areas []landUse
	area  *big.Rat
}

// landUse là một dòng diện tích sản xuất đã kiểm dạng; cây có trong danh mục kiểm sau (checkCrops).
type landUse struct {
	crop uuid.UUID
	area *big.Rat
}

// checkProfile kiểm "Lưu khai báo" (FN-12 B2, B3, ngoại lệ).
func checkProfile(in api.HtxProfileInput) (profileValues, error) {
	var fe httpx.FieldErrors
	v := profileValues{
		regNo:          httpx.CleanText(in.RegistrationNo),
		representative: httpx.CleanText(in.Representative),
		phone:          platformauth.NormalizePhone(in.RepresentativePhone),
		province:       httpx.CleanText(in.ProvinceCode),
		commune:        httpx.CleanText(in.CommuneCode),
		hamlet:         httpx.OptionalText(in.Hamlet),
		street:         httpx.OptionalText(in.StreetAddress),
		households:     in.HouseholdCount,
	}
	switch {
	case v.regNo == "":
		fe.Add("registrationNo", "Nhập số ĐKKD")
	case tooLong(v.regNo, 50):
		fe.Add("registrationNo", "Số ĐKKD tối đa 50 ký tự")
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
	switch {
	case v.representative == "":
		fe.Add("representative", "Nhập người đại diện")
	case tooLong(v.representative, 200):
		fe.Add("representative", "Tên người đại diện tối đa 200 ký tự")
	}
	// Ngoại lệ FN-12: SĐT sai định dạng thì chặn.
	if !platformauth.ValidPhone(v.phone) {
		fe.Add("representativePhone", "Số điện thoại phải đủ 10 số")
	}
	if v.households != nil && (*v.households < 0 || *v.households > 1_000_000) {
		fe.Add("householdCount", "Số nông hộ không hợp lệ")
	}
	v.lat, v.lng = parseGPS(&fe, "hqLat", "hqLng", in.HqLat, in.HqLng)

	v.areas, v.area = checkAreas(&fe, in.Areas)
	return v, fe.Err()
}

// checkAreas kiểm diện tích theo cây trồng: ít nhất một dòng, mỗi cây một dòng, diện tích lớn hơn 0.
func checkAreas(fe *httpx.FieldErrors, in []api.LandUseAreaInput) ([]landUse, *big.Rat) {
	if len(in) == 0 {
		// Ngoại lệ FN-12: chưa nhập diện tích thì chặn (KhaiBaoHTXLoi).
		fe.Add("areas", "Nhập diện tích ít nhất một loại")
		return nil, nil
	}
	out := make([]landUse, 0, len(in))
	total := new(big.Rat)
	seen := map[uuid.UUID]bool{}
	for i, a := range in {
		path := fmt.Sprintf("areas.%d.areaHa", i)
		if seen[a.CropId] {
			fe.Add(fmt.Sprintf("areas.%d.cropId", i), "Cây này đã có ở dòng trên")
			continue
		}
		seen[a.CropId] = true
		r, ok := parseArea(a.AreaHa)
		switch {
		case ok:
			out = append(out, landUse{crop: a.CropId, area: r})
			total.Add(total, r)
		case strings.TrimSpace(a.AreaHa) == "":
			fe.Add(path, "Nhập diện tích")
		default:
			fe.Add(path, "Diện tích phải là số lớn hơn 0, tối đa 3 chữ số lẻ")
		}
	}
	if total.Cmp(maxTotalArea) > 0 {
		// htx_land_version.total_area_ha là NUMERIC(12,3): tổng vượt thì báo lỗi nhập, không để Postgres báo tràn số.
		fe.Add("areas", "Tổng diện tích tối đa 999999999.999 ha")
	}
	return out, total
}

// sameArea so diện tích theo cây trồng mới với phiên bản hiện hành; giống hết thì không lưu phiên bản mới.
func sameArea(cur api.HtxProfile, next []landUse) bool {
	if cur.LandEffectiveOn == nil || len(cur.Areas) != len(next) {
		return false
	}
	have := make(map[uuid.UUID]string, len(cur.Areas))
	for _, a := range cur.Areas {
		have[a.CropId] = a.AreaHa
	}
	for _, n := range next {
		r, ok := new(big.Rat).SetString(have[n.crop])
		if !ok || r.Cmp(n.area) != 0 {
			return false
		}
	}
	return true
}

// Profile trả hồ sơ HTX; canEdit là người xem là Quản lý HTX (BR-02, AC-03).
func (s *service) Profile(ctx context.Context, htxID uuid.UUID, canEdit bool) (api.HtxProfile, error) {
	p, err := s.repo.profile(ctx, s.repo.pool, htxID)
	if err != nil {
		return p, err
	}
	p.CanEdit = canEdit
	return p, nil
}

// SaveProfile lưu khai báo (FN-12 B2, B3, B5). Diện tích đổi thì lưu phiên bản mới ngày hiệu lực hôm nay (BR-03).
// Đọc hồ sơ hiện hành, kiểm cây trồng và so diện tích làm trong transaction sau khi khóa dòng HTX (saveProfile), để
// hai lần lưu đồng thời không cùng dựa trên một bản cũ.
func (s *service) SaveProfile(ctx context.Context, htxID, actor uuid.UUID, in api.HtxProfileInput) (api.HtxProfile, error) {
	v, err := checkProfile(in)
	if err != nil {
		return api.HtxProfile{}, err
	}
	if ok, err := s.repo.validAddress(ctx, v.province, v.commune, today(s.now())); err != nil {
		return api.HtxProfile{}, err
	} else if !ok {
		return api.HtxProfile{}, httpx.InvalidField("communeCode", "Xã/phường không thuộc tỉnh đã chọn hoặc đã hết hiệu lực")
	}
	// Ngoại lệ FN-12: trùng ĐKKD với HTX khác thì chặn.
	if err := s.checkRegistration(ctx, v.regNo, &htxID); err != nil {
		return api.HtxProfile{}, err
	}
	out, err := s.repo.saveProfile(ctx, htxID, actor, v, s.now())
	if err != nil {
		return out, err
	}
	out.CanEdit = true
	return out, nil
}

// cropFieldPath là đường dẫn trường cây trồng của dòng diện tích thứ i (lỗi trả cho app).
func cropFieldPath(i int) string { return fmt.Sprintf("areas.%d.cropId", i) }

// checkCrops kiểm cây của từng dòng diện tích có trong danh mục cây trồng (hidden: cây có trong danh mục kèm cờ ẩn)
// và đang hiện; cây đã ẩn vẫn nhận nếu đã có trong phiên bản hiện hành (HTX lưu lại hồ sơ không bị chặn vì Admin ẩn
// cây sau đó).
func checkCrops(before api.HtxProfile, areas []landUse, hidden map[uuid.UUID]bool) error {
	kept := make(map[uuid.UUID]bool, len(before.Areas))
	for _, a := range before.Areas {
		kept[a.CropId] = true
	}
	var fe httpx.FieldErrors
	for i, a := range areas {
		h, ok := hidden[a.crop]
		if !ok || (h && !kept[a.crop]) {
			fe.Add(cropFieldPath(i), "Cây trồng không có trong danh mục")
		}
	}
	return fe.Err()
}

// ProfileStatus trả đã đồng ý điều khoản và đã khai báo chưa.
func (s *service) ProfileStatus(ctx context.Context, htxID uuid.UUID) (ProfileStatus, error) {
	return s.repo.profileStatus(ctx, htxID)
}

// LandAreaHistory trả các phiên bản diện tích, mới nhất trước (FN-12 luồng phụ).
func (s *service) LandAreaHistory(ctx context.Context, htxID uuid.UUID) (api.LandAreaHistory, error) {
	items, err := s.repo.landHistory(ctx, htxID)
	if err != nil {
		return api.LandAreaHistory{}, err
	}
	return api.LandAreaHistory{Items: items}, nil
}

// Terms trả điều khoản hiện hành và lần HTX đã đồng ý (FN-12 B1, BR-05).
func (s *service) Terms(ctx context.Context, htxID uuid.UUID) (api.Terms, error) {
	return s.repo.terms(ctx, htxID)
}

// AcceptTerms lưu phiên bản và thời điểm Quản lý HTX đồng ý (BR-05); phiên bản cũ thì CONFLICT để app tải lại.
func (s *service) AcceptTerms(ctx context.Context, htxID, actor uuid.UUID, in api.AcceptTermsInput) (api.Terms, error) {
	cur, err := s.repo.terms(ctx, htxID)
	if err != nil {
		return cur, err
	}
	if strings.TrimSpace(in.Version) != cur.Version {
		return api.Terms{}, apperr.New(shared.CodeConflict)
	}
	if err := s.repo.acceptTerms(ctx, htxID, actor, cur.Version, s.now()); err != nil {
		return api.Terms{}, err
	}
	return s.repo.terms(ctx, htxID)
}
