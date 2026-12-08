package staff

import (
	"context"
	"math/big"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auditlog"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// Actor là người thao tác. Quản lý HTX được sửa SĐT, CCCD của người khác, ngừng cán bộ, sửa tổ (BR-07, G5-05, G5-20).
type Actor struct {
	ID      uuid.UUID
	Manager bool
}

// Filter là bộ lọc danh sách (FN-13 B2).
type Filter struct {
	Q, Hamlet      *string
	Status         *api.RecordStatus
	Page, PageSize *int
}

// Service là nghiệp vụ Cán bộ HTX. htxID đã qua access.Guard (module staff).
type Service interface {
	List(ctx context.Context, htxID uuid.UUID, f Filter) (api.StaffProfileList, error)
	Get(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID) (api.StaffProfile, error)
	Create(ctx context.Context, htxID uuid.UUID, actor Actor, in api.StaffInput) (api.StaffProfile, error)
	Update(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.StaffInput) (api.StaffProfile, error)
	SetStatus(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, status api.RecordStatus) (api.StaffProfile, error)
	ParcelOptions(ctx context.Context, htxID uuid.UUID) (api.StaffParcelOptionList, error)
	Teams(ctx context.Context, htxID uuid.UUID) (api.TeamList, error)
	CreateTeam(ctx context.Context, htxID uuid.UUID, actor Actor, in api.TeamInput) (api.Team, error)
	UpdateTeam(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.TeamInput) (api.Team, error)

	// Cho module khác (kho vật tư): cán bộ đang làm việc để chọn ở phiếu mới (AC-02).
	Options(ctx context.Context, htxID uuid.UUID) (api.StaffOptionList, error)
	// Active trả cán bộ đang làm việc; ngừng hoặc không thuộc HTX thì NOT_FOUND.
	Active(ctx context.Context, htxID, id uuid.UUID) (api.StaffOption, error)
	// UserIDs trả tài khoản app của cán bộ (để gửi thông báo, G6); cán bộ không có tài khoản thì không có trong map.
	UserIDs(ctx context.Context, htxID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]uuid.UUID, error)
}

type service struct {
	repo  *repository
	htx   Htx
	plans Plans
	now   func() time.Time
}

var _ Service = (*service)(nil)

func (s *service) List(ctx context.Context, htxID uuid.UUID, f Filter) (api.StaffProfileList, error) {
	page, size := httpx.Paging(f.Page, f.PageSize)
	out, err := s.repo.list(ctx, htxID, f, page, size)
	if err != nil {
		return out, err
	}
	prof, err := s.htx.Profile(ctx, htxID, false)
	if err != nil {
		return out, err
	}
	out.DeclaredCount = prof.HouseholdCount
	return out, nil
}

// Get trả hồ sơ đầy đủ và ghi nhật ký truy cập vì có SĐT, CCCD (BR-04).
func (s *service) Get(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID) (api.StaffProfile, error) {
	p, err := s.detail(ctx, htxID, actor, id)
	if err != nil {
		return p, err
	}
	if err := auditlog.Access(ctx, s.repo.pool, actor.ID, &htxID, auditlog.ActionView, "staff_profile", id.String(), s.now()); err != nil {
		return api.StaffProfile{}, err
	}
	return p, nil
}

func (s *service) detail(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID) (api.StaffProfile, error) {
	p, err := s.repo.get(ctx, s.repo.pool, htxID, id)
	if err != nil {
		return api.StaffProfile{}, err
	}
	out := p.StaffProfile
	out.CanEditIdentity = actor.Manager || (p.userID != nil && *p.userID == actor.ID)
	assigned, err := s.repo.openAssignments(ctx, htxID, id)
	if err != nil {
		return out, err
	}
	out.Parcels = []api.StaffParcel{}
	ids := make([]uuid.UUID, 0, len(assigned))
	if len(assigned) > 0 {
		parcels, err := s.parcels(ctx, htxID, nil)
		if err != nil {
			return out, err
		}
		for _, a := range assigned {
			if pc, ok := parcels[a.parcelID]; ok {
				out.Parcels = append(out.Parcels, api.StaffParcel{Id: pc.Id, Code: pc.Code, Name: pc.Name, AreaHa: pc.AreaHa, FromOn: date(a.from)})
				ids = append(ids, pc.Id)
			}
		}
	}
	if out.Plans, err = s.plans.PlansOnParcels(ctx, htxID, ids); err != nil {
		return out, err
	}
	seasons := map[string]bool{}
	for _, pl := range out.Plans {
		seasons[string(pl.SeasonKind)+"/"+itoa(pl.SeasonYear)] = true
	}
	out.SeasonCount = len(seasons)
	if out.Teams, err = s.repo.teamsOf(ctx, htxID, id); err != nil {
		return out, err
	}
	return out, nil
}

// parcels trả thửa của HTX theo id (status nil là mọi thửa).
func (s *service) parcels(ctx context.Context, htxID uuid.UUID, status *api.RecordStatus) (map[uuid.UUID]api.Parcel, error) {
	list, err := s.htx.ListParcels(ctx, htxID, status)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]api.Parcel, len(list.Items))
	for _, p := range list.Items {
		out[p.Id] = p
	}
	return out, nil
}

// values là hồ sơ đã kiểm và chuẩn hóa.
type values struct {
	fullName            string
	contact, hamlet     *string
	phone, nationalID   *string
	cropArea, livestock *string
	joinedOn            *time.Time
	parcelIDs           []uuid.UUID
	transfer            bool
}

var (
	nationalIDRe = regexp.MustCompile(`^\d{12}$`)
	areaRe       = regexp.MustCompile(`^\d{1,11}(\.\d{1,3})?$`)
)

// validate kiểm form ThemHo, SuaHo (G5-02): Họ tên*, SĐT*, CCCD* 12 số; diện tích, thửa không bắt buộc.
func (s *service) validate(ctx context.Context, htxID uuid.UUID, in api.StaffInput) (values, error) {
	var fe httpx.FieldErrors
	v := values{fullName: httpx.CleanText(in.FullName), contact: httpx.OptionalText(in.ContactPerson), hamlet: httpx.OptionalText(in.Hamlet)}
	switch n := len([]rune(v.fullName)); {
	case n == 0:
		fe.Add("fullName", "Nhập họ tên")
	case n > 120:
		fe.Add("fullName", "Họ tên tối đa 120 ký tự")
	}
	if v.contact != nil && len([]rune(*v.contact)) > 120 {
		fe.Add("contactPerson", "Người liên hệ tối đa 120 ký tự")
	}
	if v.hamlet != nil && len([]rune(*v.hamlet)) > 120 {
		fe.Add("hamlet", "Ấp tối đa 120 ký tự")
	}
	if in.Phone == nil || strings.TrimSpace(*in.Phone) == "" {
		fe.Add("phone", "Nhập số điện thoại")
	} else if p := auth.NormalizePhone(*in.Phone); !auth.ValidPhone(p) {
		fe.Add("phone", "Số điện thoại phải đủ 10 số")
	} else {
		v.phone = &p
	}
	if in.NationalId == nil || strings.TrimSpace(*in.NationalId) == "" {
		fe.Add("nationalId", "Nhập số CCCD")
	} else if n := strings.Join(strings.Fields(*in.NationalId), ""); !nationalIDRe.MatchString(n) {
		fe.Add("nationalId", "CCCD phải đủ 12 số")
	} else {
		v.nationalID = &n
	}
	area := func(field string, in *string) *string {
		if in == nil || strings.TrimSpace(*in) == "" {
			return nil
		}
		a := strings.TrimSpace(*in)
		if !areaRe.MatchString(a) {
			fe.Add(field, "Diện tích không hợp lệ")
			return nil
		}
		r, _ := new(big.Rat).SetString(a)
		f := fmtQty(r)
		return &f
	}
	v.cropArea, v.livestock = area("cropAreaHa", in.CropAreaHa), area("livestockAreaHa", in.LivestockAreaHa)
	if in.JoinedOn != nil {
		t := in.JoinedOn.Time
		v.joinedOn = &t
	}
	if in.TransferParcels != nil {
		v.transfer = *in.TransferParcels
	}
	seen := map[uuid.UUID]bool{}
	if len(in.ParcelIds) > 0 {
		active := api.RecordStatusActive
		parcels, err := s.parcels(ctx, htxID, &active)
		if err != nil {
			return v, err
		}
		for _, id := range in.ParcelIds {
			if seen[id] {
				continue
			}
			seen[id] = true
			if _, ok := parcels[id]; !ok {
				fe.Add("parcelIds", "Thửa không hợp lệ")
				break
			}
			v.parcelIDs = append(v.parcelIDs, id)
		}
	}
	return v, fe.Err()
}

func (s *service) Create(ctx context.Context, htxID uuid.UUID, actor Actor, in api.StaffInput) (api.StaffProfile, error) {
	if in.Id == nil || *in.Id == uuid.Nil {
		return api.StaffProfile{}, httpx.InvalidField("id", "Thiếu id hồ sơ")
	}
	v, err := s.validate(ctx, htxID, in)
	if err != nil {
		return api.StaffProfile{}, err
	}
	now, today := s.now(), vnToday(s.now())
	err = s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		if err := s.repo.checkUnique(ctx, tx, htxID, *in.Id, v); err != nil {
			return err
		}
		if err := s.repo.insert(ctx, tx, htxID, actor.ID, *in.Id, v, now); err != nil {
			return err
		}
		if err := s.repo.assign(ctx, tx, htxID, actor.ID, *in.Id, v.parcelIDs, v.transfer, today, now); err != nil {
			return err
		}
		return audit(ctx, tx, htxID, actor.ID, "staff.create", "staff_profile", *in.Id, nil, auditView(v), now)
	})
	if err != nil {
		return api.StaffProfile{}, err
	}
	return s.detail(ctx, htxID, actor, *in.Id)
}

func (s *service) Update(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.StaffInput) (api.StaffProfile, error) {
	v, err := s.validate(ctx, htxID, in)
	if err != nil {
		return api.StaffProfile{}, err
	}
	now, today := s.now(), vnToday(s.now())
	err = s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		before, err := s.repo.get(ctx, tx, htxID, id)
		if err != nil {
			return err
		}
		own := before.userID != nil && *before.userID == actor.ID
		if !actor.Manager && !own && (!same(before.Phone, v.phone) || !same(before.NationalId, v.nationalID)) {
			// BR-07: chỉ Quản lý HTX sửa CCCD, SĐT của cán bộ khác.
			var fe httpx.FieldErrors
			if !same(before.Phone, v.phone) {
				fe.Add("phone", "Chỉ Quản lý HTX sửa được số điện thoại của cán bộ khác")
			}
			if !same(before.NationalId, v.nationalID) {
				fe.Add("nationalId", "Chỉ Quản lý HTX sửa được CCCD của cán bộ khác")
			}
			return fe.Err()
		}
		if err := s.repo.checkUnique(ctx, tx, htxID, id, v); err != nil {
			return err
		}
		if err := s.repo.update(ctx, tx, htxID, actor.ID, id, v, before.userID == nil, now); err != nil {
			return err
		}
		if err := s.repo.assign(ctx, tx, htxID, actor.ID, id, v.parcelIDs, v.transfer, today, now); err != nil {
			return err
		}
		b := auditView(values{fullName: before.FullName, contact: before.ContactPerson, hamlet: before.Hamlet,
			cropArea: before.CropAreaHa, livestock: before.LivestockAreaHa})
		a := auditView(v)
		a["identityChanged"] = !same(before.Phone, v.phone) || !same(before.NationalId, v.nationalID)
		return audit(ctx, tx, htxID, actor.ID, "staff.update", "staff_profile", id, b, a, now)
	})
	if err != nil {
		return api.StaffProfile{}, err
	}
	return s.detail(ctx, htxID, actor, id)
}

// SetStatus "Ngừng làm việc" hoặc làm việc lại; chỉ Quản lý HTX. Ngừng: giữ lịch sử, bỏ thửa đang phụ trách, khóa
// tài khoản liên kết và thu hồi phiên (BR-02).
func (s *service) SetStatus(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, status api.RecordStatus) (api.StaffProfile, error) {
	if !actor.Manager {
		return api.StaffProfile{}, apperr.New(shared.CodeForbidden)
	}
	if !status.Valid() {
		return api.StaffProfile{}, httpx.InvalidField("status", "Trạng thái không hợp lệ")
	}
	now, today := s.now(), vnToday(s.now())
	err := s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		before, err := s.repo.get(ctx, tx, htxID, id)
		if err != nil {
			return err
		}
		if before.Status == status {
			return nil
		}
		if err := s.repo.setStatus(ctx, tx, htxID, actor.ID, id, status, now); err != nil {
			return err
		}
		if status == api.RecordStatusInactive {
			if err := s.repo.assign(ctx, tx, htxID, actor.ID, id, nil, false, today, now); err != nil {
				return err
			}
			if before.userID != nil {
				if err := s.repo.lockAccount(ctx, tx, htxID, actor.ID, *before.userID, now); err != nil {
					return err
				}
			}
		}
		return audit(ctx, tx, htxID, actor.ID, "staff.status", "staff_profile", id,
			map[string]string{"status": string(before.Status)}, map[string]string{"status": string(status)}, now)
	})
	if err != nil {
		return api.StaffProfile{}, err
	}
	return s.detail(ctx, htxID, actor, id)
}

func (s *service) ParcelOptions(ctx context.Context, htxID uuid.UUID) (api.StaffParcelOptionList, error) {
	active := api.RecordStatusActive
	list, err := s.htx.ListParcels(ctx, htxID, &active)
	if err != nil {
		return api.StaffParcelOptionList{}, err
	}
	owners, err := s.repo.parcelOwners(ctx, htxID)
	if err != nil {
		return api.StaffParcelOptionList{}, err
	}
	out := api.StaffParcelOptionList{Items: make([]api.StaffParcelOption, 0, len(list.Items))}
	for _, p := range list.Items {
		o := api.StaffParcelOption{Id: p.Id, Code: p.Code, Name: p.Name, Hamlet: p.Hamlet, AreaHa: p.AreaHa}
		if w, ok := owners[p.Id]; ok {
			o.StaffId, o.StaffName = &w.id, &w.name
		}
		out.Items = append(out.Items, o)
	}
	return out, nil
}

func (s *service) Options(ctx context.Context, htxID uuid.UUID) (api.StaffOptionList, error) {
	items, err := s.repo.options(ctx, htxID, nil)
	return api.StaffOptionList{Items: items}, err
}

func (s *service) Active(ctx context.Context, htxID, id uuid.UUID) (api.StaffOption, error) {
	items, err := s.repo.options(ctx, htxID, &id)
	if err != nil {
		return api.StaffOption{}, err
	}
	if len(items) == 0 {
		return api.StaffOption{}, apperr.New(shared.CodeNotFound)
	}
	return items[0], nil
}

func (s *service) UserIDs(ctx context.Context, htxID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	return s.repo.userIDs(ctx, htxID, ids)
}

// auditView là phần hồ sơ ghi vào audit_log; không ghi SĐT, CCCD (dữ liệu cá nhân).
func auditView(v values) map[string]any {
	return map[string]any{"fullName": v.fullName, "contactPerson": v.contact, "hamlet": v.hamlet,
		"cropAreaHa": v.cropArea, "livestockAreaHa": v.livestock}
}

func same(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
