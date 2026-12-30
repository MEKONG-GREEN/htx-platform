package linking

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// Actor là người gọi phía HTX: Manager là Quản lý HTX (G7-20).
type Actor struct {
	ID      uuid.UUID
	Manager bool
}

// Filter lọc DSLienKet, WebLienKet.
type Filter struct {
	Q              *string
	Tab            *api.LinkTab
	AdminTab       *api.AdminLinkTab
	Page, PageSize *int
}

// Service là nghiệp vụ liên kết HTX. Hàm phía HTX nhận htxID đã qua access.Guard (module linking); hàm Admin nhận
// actor đã qua access.RequirePlatformAdmin.
type Service interface {
	List(ctx context.Context, htxID uuid.UUID, a Actor, f Filter) (api.LinkList, error)
	Options(ctx context.Context, htxID uuid.UUID, q *string) (api.LinkHtxOptionList, error)
	Get(ctx context.Context, htxID uuid.UUID, a Actor, id uuid.UUID) (api.Link, error)
	Create(ctx context.Context, htxID uuid.UUID, a Actor, in api.LinkInput) (api.Link, error)
	Decide(ctx context.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.LinkDecisionInput) (api.Link, error)
	View(ctx context.Context, htxID uuid.UUID, a Actor, id uuid.UUID, typ api.LinkDataType) (api.LinkView, error)

	AdminList(ctx context.Context, f Filter) (api.AdminLinkList, error)
	AdminGet(ctx context.Context, id uuid.UUID) (api.Link, error)
	AdminCreate(ctx context.Context, actor uuid.UUID, in api.AdminLinkInput) (api.Link, error)
	AdminDecide(ctx context.Context, actor, id uuid.UUID, in api.LinkDecisionInput) (api.Link, error)
	AdminRevoke(ctx context.Context, actor, id uuid.UUID, in api.ReasonInput) (api.Link, error)

	// FN-07 B4 cho module tài khoản: HTX mà viewerHtxID đang được xem; HTX đã chọn cho từng người dùng; lưu lựa chọn.
	Viewable(ctx context.Context, viewerHtxID uuid.UUID) (api.HtxRefList, error)
	Grants(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID][]api.HtxRef, error)
	CheckGrants(ctx context.Context, userID uuid.UUID, viewerHtxID *uuid.UUID, ownerIDs []uuid.UUID) error
	SetGrants(ctx context.Context, actor, userID uuid.UUID, viewerHtxID *uuid.UUID, ownerIDs []uuid.UUID) error
}

type service struct {
	repo      *repository
	managers  Managers
	plans     Plans
	materials Materials
	sales     Sales
	lots      Lots
	notify    Notifier
	logger    *slog.Logger
	now       func() time.Time
	web       string
}

var _ Service = (*service)(nil)

var vnZone = time.FixedZone("ICT", 7*3600)

// today là ngày hôm nay giờ Việt Nam, dạng ngày UTC 00:00 để so với cột DATE.
func (s *service) today() time.Time {
	t := s.now().In(vnZone)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func dmy(t time.Time) string { return t.Format("02/01/2006") }

const listLimit = 200

// List: tab Đang liên kết (hai chiều, liên kết gốc đang chạy), Chờ duyệt (yêu cầu HTX khác gửi mình, gồm xin thêm),
// Đã gửi (yêu cầu mình gửi chưa chạy hoặc đã kết thúc) (G7-21).
func (s *service) List(ctx context.Context, htxID uuid.UUID, a Actor, f Filter) (api.LinkList, error) {
	out := api.LinkList{Items: []api.Link{}}
	like := httpx.LikePattern(f.Q)
	const scope = `(l.viewer_htx_id = $3 OR l.owner_htx_id = $3) AND l.status <> 'merged'
  AND ($4 = '' OR search_fold(CASE WHEN l.viewer_htx_id = $3 THEN oh.name ELSE vh.name END) LIKE search_fold($4))`
	const active = `l.parent_id IS NULL AND l.eff = 'active'`
	const incoming = `l.owner_htx_id = $3 AND l.eff IN ('pending_owner', 'pending_admin')`
	const sent = `l.viewer_htx_id = $3 AND l.eff IN ('pending_owner', 'pending_admin', 'rejected', 'expired', 'revoked')`
	if err := s.repo.pool.QueryRow(ctx, `
SELECT count(*) FILTER (WHERE `+active+`), count(*) FILTER (WHERE `+incoming+`), count(*) FILTER (WHERE `+sent+`)
FROM (SELECT k.*, CASE WHEN k.status = 'active' AND k.parent_id IS NULL AND k.ends_on < $1 THEN 'expired' ELSE k.status END AS eff
      FROM htx_link k) l
JOIN htx vh ON vh.id = l.viewer_htx_id JOIN htx oh ON oh.id = l.owner_htx_id
WHERE $2::uuid IS NOT NULL AND `+scope, s.today(), a.ID, htxID, like).Scan(&out.Counts.Active, &out.Counts.Incoming, &out.Counts.Sent); err != nil {
		return out, fmt.Errorf("linking: đếm liên kết: %w", err)
	}
	tab := api.LinkTabActive
	if f.Tab != nil {
		tab = *f.Tab
	}
	cond := map[api.LinkTab]string{api.LinkTabActive: active, api.LinkTabIncoming: incoming, api.LinkTabSent: sent}[tab]
	rows, err := list(ctx, s.repo.pool, s.today(), a.ID, fmt.Sprintf(`WHERE %s AND %s ORDER BY l.requested_at DESC, l.id LIMIT %d`,
		scope, cond, listLimit), htxID, like)
	if err != nil {
		return out, err
	}
	for _, r := range rows {
		out.Items = append(out.Items, s.toAPI(r, htxID, a))
	}
	return out, nil
}

// Options: HTX đang hoạt động đã bật module Liên kết HTX, trừ HTX mình (G7-17).
func (s *service) Options(ctx context.Context, htxID uuid.UUID, q *string) (api.LinkHtxOptionList, error) {
	out := api.LinkHtxOptionList{Items: []api.HtxRef{}}
	rows, err := s.repo.pool.Query(ctx, `
SELECT h.id, h.name, p.name FROM htx h LEFT JOIN adm_unit p ON p.code = h.province_code
WHERE h.id <> $1 AND h.status = 'active' AND ($2 = '' OR search_fold(h.name) LIKE search_fold($2))
  AND EXISTS (SELECT 1 FROM htx_module m WHERE m.htx_id = h.id AND m.module = 'linking' AND m.enabled)
ORDER BY lower(h.name), h.id LIMIT 200`, htxID, httpx.LikePattern(q))
	if err != nil {
		return out, fmt.Errorf("linking: đọc HTX chọn được: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (api.HtxRef, error) {
		var h api.HtxRef
		return h, r.Scan(&h.Id, &h.Name, &h.ProvinceName)
	})
	if err != nil {
		return out, fmt.Errorf("linking: đọc HTX chọn được: %w", err)
	}
	out.Items = append(out.Items, items...)
	return out, nil
}

func (s *service) Get(ctx context.Context, htxID uuid.UUID, a Actor, id uuid.UUID) (api.Link, error) {
	r, err := load(ctx, s.repo.pool, htxID, s.today(), a.ID, id, false)
	if err != nil {
		return api.Link{}, err
	}
	return s.toAPI(r, htxID, a), nil
}

// toAPI dựng Link theo người xem; htxID uuid.Nil là Admin.
func (s *service) toAPI(r row, htxID uuid.UUID, a Actor) api.Link {
	l := api.Link{
		Id: r.id, Viewer: r.viewer, Owner: r.owner, Outgoing: htxID != uuid.Nil && r.viewer.Id == htxID,
		DataTypes: types(r.types), RequestedTypes: types(r.requested), Months: api.LinkMonths(r.months), Reason: r.reason,
		Status: api.LinkStatus(r.eff), ByAdmin: r.byAdmin, ParentId: r.parentID, RequestedAt: r.requestedAt.UTC(),
		RequestedByName: r.requestedBy, OwnerDecidedAt: utc(r.ownerDecidedAt), AdminDecidedAt: utc(r.adminDecidedAt),
		RejectReason: r.rejectReason, RejectedByAdmin: r.rejectedByAdmin, StartsOn: date(r.startsOn), EndsOn: date(r.endsOn),
		RevokedAt: utc(r.revokedAt),
	}
	if r.extraID != nil && r.extraStatus != nil {
		l.PendingExtra = &api.LinkExtra{Id: *r.extraID, DataTypes: types(r.extraTypes), Status: api.LinkStatus(*r.extraStatus)}
	}
	if htxID != uuid.Nil {
		root := r.parentID == nil
		l.Actions.Decide = a.Manager && r.owner.Id == htxID && r.eff == string(api.LinkStatusPendingOwner)
		l.Actions.View = root && l.Outgoing && r.eff == string(api.LinkStatusActive) && r.ownerActive && r.ownerModule
		l.Actions.RequestMore = root && l.Outgoing && a.Manager && r.eff == string(api.LinkStatusActive) && l.PendingExtra == nil &&
			len(r.types) < len(shared.LinkDataTypeValues())
	}
	return l
}

func types(v []string) []api.LinkDataType {
	out := make([]api.LinkDataType, 0, len(v))
	for _, t := range v {
		out = append(out, api.LinkDataType(t))
	}
	return out
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func date(t *time.Time) *openapi_types.Date {
	if t == nil {
		return nil
	}
	return &openapi_types.Date{Time: *t}
}

// checkTypes kiểm danh sách loại dữ liệu: ít nhất một, hợp lệ; trả danh sách không trùng theo thứ tự danh mục.
func checkTypes(in []api.LinkDataType) ([]string, error) {
	seen := map[api.LinkDataType]bool{}
	for _, t := range in {
		if !t.Valid() {
			return nil, httpx.InvalidField("dataTypes", "Loại dữ liệu không hợp lệ")
		}
		seen[t] = true
	}
	var out []string
	for _, t := range shared.LinkDataTypeValues() {
		if seen[api.LinkDataType(t)] {
			out = append(out, string(t))
		}
	}
	if len(out) == 0 {
		return nil, httpx.InvalidField("dataTypes", "Chọn ít nhất một loại dữ liệu")
	}
	return out, nil
}

func checkMonths(m api.LinkMonths) error {
	if !m.Valid() {
		return httpx.InvalidField("months", "Chọn thời hạn 3 tháng, 6 tháng hoặc 1 năm")
	}
	return nil
}

// endsOn là ngày cuối còn hiệu lực: từ start, đủ months tháng.
func endsOn(start time.Time, months int) time.Time { return start.AddDate(0, months, -1) }

// Create: "Gửi yêu cầu" (FN-26 B1-B2) hoặc "Xin thêm dữ liệu" (parentId, G7-16).
func (s *service) Create(ctx context.Context, htxID uuid.UUID, a Actor, in api.LinkInput) (api.Link, error) {
	if !a.Manager {
		return api.Link{}, apperr.New(shared.CodeForbidden)
	}
	reason := httpx.OptionalText(in.Reason)
	var errs []api.FieldError
	ts, err := checkTypes(in.DataTypes)
	if err != nil {
		return api.Link{}, err
	}
	if in.ParentId == nil {
		if err := checkMonths(in.Months); err != nil {
			return api.Link{}, err
		}
	}
	if reason != nil && len([]rune(*reason)) > 500 {
		errs = append(errs, api.FieldError{Path: "reason", Message: "Lý do tối đa 500 ký tự"})
	}
	owner, usable, err := htxRef(ctx, s.repo.pool, in.OwnerHtxId)
	if err != nil {
		return api.Link{}, err
	}
	if owner == nil || !usable || in.OwnerHtxId == htxID {
		errs = append(errs, api.FieldError{Path: "ownerHtxId", Message: "Chọn HTX đang hoạt động đã bật Liên kết HTX"})
	}
	if len(errs) > 0 {
		return api.Link{}, httpx.Invalid(errs...)
	}
	now, today := s.now(), s.today()
	err = s.repo.inTx(ctx, func(tx pgx.Tx) error {
		if err := lockPair(ctx, tx, htxID, in.OwnerHtxId); err != nil {
			return err
		}
		if err := expirePair(ctx, tx, htxID, in.OwnerHtxId, today, now); err != nil {
			return err
		}
		months := int(in.Months)
		var parent *uuid.UUID
		if in.ParentId != nil {
			p, err := load(ctx, tx, htxID, today, a.ID, *in.ParentId, true)
			if err != nil {
				return err
			}
			if p.parentID != nil || p.viewer.Id != htxID || p.owner.Id != in.OwnerHtxId || p.eff != string(api.LinkStatusActive) {
				return apperr.New(shared.CodeLinkStatus)
			}
			if p.extraID != nil {
				return httpx.InvalidField("dataTypes", "Đã có yêu cầu xin thêm dữ liệu đang chờ duyệt")
			}
			var extra []string
			for _, t := range ts {
				if !slices.Contains(p.types, t) {
					extra = append(extra, t)
				}
			}
			if len(extra) == 0 {
				return httpx.InvalidField("dataTypes", "Chọn loại dữ liệu chưa có trong liên kết")
			}
			ts, months, parent = extra, p.months, &p.id
		} else {
			var open string
			err := tx.QueryRow(ctx, `
SELECT status FROM htx_link WHERE viewer_htx_id = $1 AND owner_htx_id = $2 AND parent_id IS NULL
  AND status IN ('pending_owner', 'pending_admin', 'active') LIMIT 1`, htxID, in.OwnerHtxId).Scan(&open)
			switch {
			case err == nil && open == string(api.LinkStatusActive):
				return httpx.InvalidField("ownerHtxId", "Đã liên kết với HTX này. Mở liên kết cũ để thêm dữ liệu.")
			case err == nil:
				return httpx.InvalidField("ownerHtxId", "Đã gửi yêu cầu cho HTX này, đang chờ duyệt.")
			case !errors.Is(err, pgx.ErrNoRows):
				return fmt.Errorf("linking: kiểm liên kết trùng: %w", err)
			}
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO htx_link (id, viewer_htx_id, owner_htx_id, parent_id, requested_types, data_types, months, reason, status,
                      requested_by, requested_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $5, $6, $7, 'pending_owner', $8, $9, $9)`,
			in.Id, htxID, in.OwnerHtxId, parent, ts, months, reason, a.ID, now); err != nil {
			if isUnique(err) {
				return apperr.New(shared.CodeConflict)
			}
			return fmt.Errorf("linking: lưu yêu cầu: %w", err)
		}
		return audit(ctx, tx, in.OwnerHtxId, a.ID, "link.request", in.Id, reason,
			map[string]any{"viewerHtxId": htxID, "dataTypes": ts, "months": months, "parentId": parent}, now)
	})
	if err != nil {
		return api.Link{}, err
	}
	r, err := load(ctx, s.repo.pool, htxID, today, a.ID, in.Id, false)
	if err != nil {
		return api.Link{}, err
	}
	title := r.viewer.Name + " xin xem dữ liệu"
	if r.parentID != nil {
		title = r.viewer.Name + " xin thêm dữ liệu"
	}
	s.tell(ctx, r.owner.Id, a.ID, notification.Draft{Type: api.NotificationTypeLinkRequest, Title: title,
		Body: "Mở để chọn dữ liệu cho xem rồi đồng ý hoặc từ chối", Link: "DuyetLienKet?id=" + r.id.String()})
	return s.toAPI(r, htxID, a), nil
}

// subset trả lỗi khi chọn loại ngoài danh sách đang xin (FN-27 BR-04, G7-14); nil là giữ nguyên.
func subset(in *[]api.LinkDataType, current []string) ([]string, error) {
	if in == nil {
		return current, nil
	}
	ts, err := checkTypes(*in)
	if err != nil {
		return nil, err
	}
	for _, t := range ts {
		if !slices.Contains(current, t) {
			return nil, httpx.InvalidField("dataTypes", "Chỉ bớt được loại dữ liệu trong yêu cầu, không thêm loại mới")
		}
	}
	return ts, nil
}

// Decide: DuyetLienKet của HTX có dữ liệu (FN-26 B3).
func (s *service) Decide(ctx context.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.LinkDecisionInput) (api.Link, error) {
	if !a.Manager {
		return api.Link{}, apperr.New(shared.CodeForbidden)
	}
	if !in.Decision.Valid() {
		return api.Link{}, httpx.InvalidField("decision", "Chọn đồng ý hoặc từ chối")
	}
	reason := httpx.OptionalText(in.Reason)
	if reason != nil && len([]rune(*reason)) > 500 {
		return api.Link{}, httpx.InvalidField("reason", "Lý do tối đa 500 ký tự")
	}
	now, today := s.now(), s.today()
	err := s.repo.inTx(ctx, func(tx pgx.Tx) error {
		r, err := load(ctx, tx, htxID, today, a.ID, id, true)
		if err != nil {
			return err
		}
		if r.owner.Id != htxID {
			return apperr.New(shared.CodeForbidden)
		}
		if r.eff != string(api.LinkStatusPendingOwner) {
			return apperr.New(shared.CodeLinkStatus)
		}
		if in.Decision == api.LinkDecisionReject {
			if _, err := tx.Exec(ctx, `
UPDATE htx_link SET status = 'rejected', reject_reason = $2, rejected_by_admin = false, owner_decided_by = $3, owner_decided_at = $4,
       updated_at = $4 WHERE id = $1`, id, reason, a.ID, now); err != nil {
				return fmt.Errorf("linking: từ chối: %w", err)
			}
			return audit(ctx, tx, htxID, a.ID, "link.owner_reject", id, reason, map[string]any{"status": "rejected"}, now)
		}
		ts, err := subset(in.DataTypes, r.types)
		if err != nil {
			return err
		}
		months := r.months
		if in.Months != nil && r.parentID == nil {
			if err := checkMonths(*in.Months); err != nil {
				return err
			}
			months = int(*in.Months)
		}
		if _, err := tx.Exec(ctx, `
UPDATE htx_link SET status = 'pending_admin', data_types = $2, months = $3, owner_decided_by = $4, owner_decided_at = $5, updated_at = $5
WHERE id = $1`, id, ts, months, a.ID, now); err != nil {
			return fmt.Errorf("linking: đồng ý: %w", err)
		}
		return audit(ctx, tx, htxID, a.ID, "link.owner_approve", id, nil, map[string]any{"dataTypes": ts, "months": months}, now)
	})
	if err != nil {
		return api.Link{}, err
	}
	r, err := load(ctx, s.repo.pool, htxID, today, a.ID, id, false)
	if err != nil {
		return api.Link{}, err
	}
	if r.eff == string(api.LinkStatusRejected) {
		body := "Không có lý do"
		if r.rejectReason != nil {
			body = *r.rejectReason
		}
		s.tell(ctx, r.viewer.Id, a.ID, notification.Draft{Type: api.NotificationTypeLinkResult,
			Title: r.owner.Name + " từ chối chia sẻ dữ liệu", Body: body, Link: "m/linking"})
	}
	return s.toAPI(r, htxID, a), nil
}

// tell báo tin cho mọi Quản lý HTX đang hoạt động của htxID, trừ người làm.
func (s *service) tell(ctx context.Context, htxID, actor uuid.UUID, d notification.Draft) {
	if s.notify == nil || s.managers == nil {
		return
	}
	ids, err := s.managers.ManagerIDs(ctx, htxID)
	if err != nil {
		s.logger.ErrorContext(ctx, "đọc Quản lý HTX để báo liên kết thất bại", "err", err)
		return
	}
	for _, u := range ids {
		if u == actor {
			continue
		}
		d.UserID = u
		if _, err := s.notify.Create(ctx, htxID, d); err != nil {
			s.logger.ErrorContext(ctx, "tạo thông báo liên kết thất bại", "type", d.Type, "err", err)
		}
	}
}
