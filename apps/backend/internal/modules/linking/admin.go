package linking

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// AdminList: WebLienKet (FN-27 B1). Tab Chờ Admin duyệt, Chờ HTX đồng ý (gồm yêu cầu xin thêm), Đang liên kết,
// Đã đóng (từ chối, thu hồi, hết hạn).
func (s *service) AdminList(ctx context.Context, f Filter) (api.AdminLinkList, error) {
	page, size := httpx.Paging(f.Page, f.PageSize)
	out := api.AdminLinkList{Items: []api.Link{}, Page: page, PageSize: size}
	like := httpx.LikePattern(f.Q)
	const scope = `l.status <> 'merged' AND ($3 = '' OR search_fold(vh.name) LIKE search_fold($3) OR search_fold(oh.name) LIKE search_fold($3))`
	conds := map[api.AdminLinkTab]string{
		api.AdminLinkTabPendingAdmin: `l.eff = 'pending_admin'`,
		api.AdminLinkTabPendingOwner: `l.eff = 'pending_owner'`,
		api.AdminLinkTabActive:       `l.parent_id IS NULL AND l.eff = 'active'`,
		api.AdminLinkTabClosed:       `l.eff IN ('rejected', 'expired', 'revoked')`,
	}
	if err := s.repo.pool.QueryRow(ctx, `
SELECT count(*) FILTER (WHERE `+conds[api.AdminLinkTabPendingAdmin]+`), count(*) FILTER (WHERE `+conds[api.AdminLinkTabPendingOwner]+`),
       count(*) FILTER (WHERE `+conds[api.AdminLinkTabActive]+`), count(*) FILTER (WHERE `+conds[api.AdminLinkTabClosed]+`)
FROM (SELECT k.*, CASE WHEN k.status = 'active' AND k.parent_id IS NULL AND k.ends_on < $1 THEN 'expired' ELSE k.status END AS eff
      FROM htx_link k) l
JOIN htx vh ON vh.id = l.viewer_htx_id JOIN htx oh ON oh.id = l.owner_htx_id
WHERE $2::uuid IS NOT NULL AND `+scope, s.today(), uuid.Nil, like).Scan(&out.Counts.PendingAdmin, &out.Counts.PendingOwner,
		&out.Counts.Active, &out.Counts.Closed); err != nil {
		return out, fmt.Errorf("linking: đếm liên kết: %w", err)
	}
	tab := api.AdminLinkTabPendingAdmin
	if f.AdminTab != nil {
		tab = *f.AdminTab
	}
	out.Total = map[api.AdminLinkTab]int{api.AdminLinkTabPendingAdmin: out.Counts.PendingAdmin, api.AdminLinkTabPendingOwner: out.Counts.PendingOwner,
		api.AdminLinkTabActive: out.Counts.Active, api.AdminLinkTabClosed: out.Counts.Closed}[tab]
	rows, err := list(ctx, s.repo.pool, s.today(), uuid.Nil, `WHERE `+scope+` AND `+conds[tab]+`
ORDER BY COALESCE(l.owner_decided_at, l.requested_at) DESC, l.id LIMIT $4 OFFSET $5`, like, size, (page-1)*size)
	if err != nil {
		return out, err
	}
	for _, r := range rows {
		out.Items = append(out.Items, s.toAPI(r, uuid.Nil, Actor{}))
	}
	return out, nil
}

func (s *service) AdminGet(ctx context.Context, id uuid.UUID) (api.Link, error) {
	r, err := load(ctx, s.repo.pool, uuid.Nil, s.today(), uuid.Nil, id, false)
	if err != nil {
		return api.Link{}, err
	}
	return s.toAPI(r, uuid.Nil, Actor{}), nil
}

// AdminCreate: WebTaoLienKet, hiệu lực từ hôm nay.
func (s *service) AdminCreate(ctx context.Context, actor uuid.UUID, in api.AdminLinkInput) (api.Link, error) {
	ts, err := checkTypes(in.DataTypes)
	if err != nil {
		return api.Link{}, err
	}
	if err := checkMonths(in.Months); err != nil {
		return api.Link{}, err
	}
	reason := httpx.OptionalText(in.Reason)
	var errs []api.FieldError
	if reason != nil && len([]rune(*reason)) > 500 {
		errs = append(errs, api.FieldError{Path: "reason", Message: "Lý do tối đa 500 ký tự"})
	}
	for path, id := range map[string]uuid.UUID{"viewerHtxId": in.ViewerHtxId, "ownerHtxId": in.OwnerHtxId} {
		h, usable, err := htxRef(ctx, s.repo.pool, id)
		if err != nil {
			return api.Link{}, err
		}
		if h == nil || !usable {
			errs = append(errs, api.FieldError{Path: path, Message: "Chọn HTX đang hoạt động đã bật Liên kết HTX"})
		}
	}
	if in.ViewerHtxId == in.OwnerHtxId {
		errs = append(errs, api.FieldError{Path: "ownerHtxId", Message: "Chọn hai HTX khác nhau"})
	}
	if len(errs) > 0 {
		slices.SortFunc(errs, func(a, b api.FieldError) int { return compare(a.Path, b.Path) })
		return api.Link{}, httpx.Invalid(errs...)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return api.Link{}, fmt.Errorf("linking: tạo id: %w", err)
	}
	now, today := s.now(), s.today()
	err = s.repo.inTx(ctx, func(tx pgx.Tx) error {
		if err := lockPair(ctx, tx, in.ViewerHtxId, in.OwnerHtxId); err != nil {
			return err
		}
		if err := expirePair(ctx, tx, in.ViewerHtxId, in.OwnerHtxId, today, now); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(ctx, `
SELECT count(*) FROM htx_link WHERE viewer_htx_id = $1 AND owner_htx_id = $2 AND parent_id IS NULL
  AND status IN ('pending_owner', 'pending_admin', 'active')`, in.ViewerHtxId, in.OwnerHtxId).Scan(&n); err != nil {
			return fmt.Errorf("linking: kiểm liên kết trùng: %w", err)
		}
		if n > 0 {
			return httpx.InvalidField("ownerHtxId", "Hai HTX này đã có liên kết đang chờ hoặc đang chạy")
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO htx_link (id, viewer_htx_id, owner_htx_id, requested_types, data_types, months, reason, status, by_admin,
                      requested_by, requested_at, admin_decided_by, admin_decided_at, starts_on, ends_on, updated_at)
VALUES ($1, $2, $3, $4, $4, $5, $6, 'active', true, $7, $8, $7, $8, $9, $10, $8)`,
			id, in.ViewerHtxId, in.OwnerHtxId, ts, int(in.Months), reason, actor, now, today, endsOn(today, int(in.Months))); err != nil {
			return fmt.Errorf("linking: tạo liên kết: %w", err)
		}
		return audit(ctx, tx, in.OwnerHtxId, actor, "link.admin_create", id, reason,
			map[string]any{"viewerHtxId": in.ViewerHtxId, "dataTypes": ts, "months": in.Months}, now)
	})
	if err != nil {
		return api.Link{}, err
	}
	r, err := load(ctx, s.repo.pool, uuid.Nil, today, uuid.Nil, id, false)
	if err != nil {
		return api.Link{}, err
	}
	until := "đến " + dmy(*r.endsOn)
	s.tell(ctx, r.viewer.Id, actor, notification.Draft{Type: api.NotificationTypeLinkResult,
		Title: "Admin đã tạo liên kết với " + r.owner.Name, Body: "Bạn xem được dữ liệu " + until, Link: "m/linking"})
	s.tell(ctx, r.owner.Id, actor, notification.Draft{Type: api.NotificationTypeLinkResult,
		Title: "Admin đã cho " + r.viewer.Name + " xem dữ liệu", Body: "Liên kết " + until, Link: "m/linking"})
	return s.toAPI(r, uuid.Nil, Actor{}), nil
}

func compare(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// AdminDecide: nút gửi của WebDuyetLienKet, duyệt các loại cho xem hoặc từ chối cả yêu cầu (FN-27 B2-B3).
func (s *service) AdminDecide(ctx context.Context, actor, id uuid.UUID, in api.LinkDecisionInput) (api.Link, error) {
	if !in.Decision.Valid() {
		return api.Link{}, httpx.InvalidField("decision", "Chọn Duyệt hoặc Từ chối")
	}
	reason := httpx.OptionalText(in.Reason)
	switch {
	case in.Decision == api.LinkDecisionReject && reason == nil:
		return api.Link{}, httpx.InvalidField("reason", "Từ chối thì cần ghi lý do để hai HTX biết")
	case reason != nil && len([]rune(*reason)) > 500:
		return api.Link{}, httpx.InvalidField("reason", "Lý do tối đa 500 ký tự")
	}
	now, today := s.now(), s.today()
	err := s.repo.inTx(ctx, func(tx pgx.Tx) error {
		r, err := load(ctx, tx, uuid.Nil, today, uuid.Nil, id, true)
		if err != nil {
			return err
		}
		if r.eff != string(api.LinkStatusPendingAdmin) {
			return apperr.New(shared.CodeLinkStatus)
		}
		if in.Decision == api.LinkDecisionReject {
			if _, err := tx.Exec(ctx, `
UPDATE htx_link SET status = 'rejected', reject_reason = $2, rejected_by_admin = true, admin_decided_by = $3, admin_decided_at = $4,
       updated_at = $4 WHERE id = $1`, id, reason, actor, now); err != nil {
				return fmt.Errorf("linking: Admin từ chối: %w", err)
			}
			return audit(ctx, tx, r.owner.Id, actor, "link.admin_reject", id, reason, map[string]any{"status": "rejected"}, now)
		}
		ts, err := subset(in.DataTypes, r.types)
		if err != nil {
			return err
		}
		if r.parentID != nil {
			return s.mergeExtra(ctx, tx, r, ts, actor)
		}
		months := r.months
		if in.Months != nil {
			if err := checkMonths(*in.Months); err != nil {
				return err
			}
			months = int(*in.Months)
		}
		if _, err := tx.Exec(ctx, `
UPDATE htx_link SET status = 'active', data_types = $2, months = $3, starts_on = $4, ends_on = $5, admin_decided_by = $6,
       admin_decided_at = $7, updated_at = $7 WHERE id = $1`, id, ts, months, today, endsOn(today, months), actor, now); err != nil {
			return fmt.Errorf("linking: Admin duyệt: %w", err)
		}
		return audit(ctx, tx, r.owner.Id, actor, "link.admin_approve", id, nil, map[string]any{"dataTypes": ts, "months": months}, now)
	})
	if err != nil {
		return api.Link{}, err
	}
	r, err := load(ctx, s.repo.pool, uuid.Nil, today, uuid.Nil, id, false)
	if err != nil {
		return api.Link{}, err
	}
	s.tellResult(ctx, actor, r)
	return s.toAPI(r, uuid.Nil, Actor{}), nil
}

// mergeExtra gộp yêu cầu xin thêm vào liên kết cha đang chạy, giữ thời hạn cũ (G7-16).
func (s *service) mergeExtra(ctx context.Context, tx pgx.Tx, r row, ts []string, actor uuid.UUID) error {
	now := s.now()
	p, err := load(ctx, tx, uuid.Nil, s.today(), uuid.Nil, *r.parentID, true)
	if err != nil {
		return err
	}
	if p.eff != string(api.LinkStatusActive) {
		return apperr.New(shared.CodeLinkStatus)
	}
	merged := slices.Clone(p.types)
	for _, t := range ts {
		if !slices.Contains(merged, t) {
			merged = append(merged, t)
		}
	}
	ordered := make([]string, 0, len(merged))
	for _, t := range shared.LinkDataTypeValues() {
		if slices.Contains(merged, string(t)) {
			ordered = append(ordered, string(t))
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE htx_link SET data_types = $2, updated_at = $3 WHERE id = $1`, p.id, ordered, now); err != nil {
		return fmt.Errorf("linking: gộp dữ liệu xin thêm: %w", err)
	}
	if _, err := tx.Exec(ctx, `
UPDATE htx_link SET status = 'merged', data_types = $2, admin_decided_by = $3, admin_decided_at = $4, updated_at = $4 WHERE id = $1`,
		r.id, ts, actor, now); err != nil {
		return fmt.Errorf("linking: duyệt xin thêm: %w", err)
	}
	return audit(ctx, tx, r.owner.Id, actor, "link.admin_merge", p.id, nil, map[string]any{"extraId": r.id, "dataTypes": ordered}, now)
}

// dataTypeNames là tên loại dữ liệu trong thông báo, như vi.link.dataType của app.
var dataTypeNames = map[shared.LinkDataType]string{
	shared.LinkDataTypePlanCalendar:  "Kế hoạch và lịch vụ",
	shared.LinkDataTypeDiary:         "Nhật ký sản xuất",
	shared.LinkDataTypeYield:         "Sản lượng",
	shared.LinkDataTypeMaterialPrice: "Giá vật tư",
	shared.LinkDataTypeSalePrice:     "Giá bán",
	shared.LinkDataTypeQrTrace:       "Truy xuất QR",
}

// refusedNames là tên các loại đã xin mà HTX kia hoặc Admin không cho xem; rỗng khi được đủ.
func refusedNames(requested, granted []string) string {
	var names []string
	for _, t := range shared.LinkDataTypeValues() {
		if slices.Contains(requested, string(t)) && !slices.Contains(granted, string(t)) {
			names = append(names, dataTypeNames[t])
		}
	}
	return strings.Join(names, ", ")
}

// tellResult báo kết quả Admin cho Quản lý hai HTX.
func (s *service) tellResult(ctx context.Context, actor uuid.UUID, r row) {
	var vt, ot, body string
	viewLink := "m/linking"
	switch r.eff {
	case string(api.LinkStatusRejected):
		vt, ot = "Admin từ chối liên kết với "+r.owner.Name, "Admin từ chối liên kết với "+r.viewer.Name
		if r.rejectReason != nil {
			body = *r.rejectReason
		}
	case string(api.LinkStatusRevoked):
		vt, ot, body = "Admin đã thu hồi liên kết với "+r.owner.Name, "Admin đã thu hồi liên kết với "+r.viewer.Name, "Không còn xem được dữ liệu"
	default:
		vt, ot = "Đã duyệt liên kết với "+r.owner.Name, "Admin đã duyệt cho "+r.viewer.Name+" xem dữ liệu"
		viewLink = "XemLienKet?id=" + r.id.String()
		if r.parentID != nil {
			viewLink = "XemLienKet?id=" + r.parentID.String()
		}
		if r.endsOn != nil {
			body = "Liên kết đến " + dmy(*r.endsOn)
		}
		if refused := refusedNames(r.requested, r.types); refused != "" {
			body = strings.TrimPrefix(body+". Không cho xem: "+refused, ". ")
		}
	}
	if body == "" {
		body = "Mở mục Liên kết HTX để xem"
	}
	s.tell(ctx, r.viewer.Id, actor, notification.Draft{Type: api.NotificationTypeLinkResult, Title: vt, Body: body, Link: viewLink})
	s.tell(ctx, r.owner.Id, actor, notification.Draft{Type: api.NotificationTypeLinkResult, Title: ot, Body: body, Link: "m/linking"})
}

// AdminRevoke: "Thu hồi liên kết" (FN-27 AC-01); yêu cầu xin thêm đang chờ cũng đóng theo.
func (s *service) AdminRevoke(ctx context.Context, actor, id uuid.UUID, in api.ReasonInput) (api.Link, error) {
	reason := httpx.OptionalText(in.Reason)
	now, today := s.now(), s.today()
	err := s.repo.inTx(ctx, func(tx pgx.Tx) error {
		r, err := load(ctx, tx, uuid.Nil, today, uuid.Nil, id, true)
		if err != nil {
			return err
		}
		if r.parentID != nil || r.eff != string(api.LinkStatusActive) {
			return apperr.New(shared.CodeLinkStatus)
		}
		if _, err := tx.Exec(ctx, `
UPDATE htx_link SET status = 'revoked', revoked_by = $2, revoked_at = $3, revoke_reason = $4, updated_at = $3
WHERE id = $1 OR (parent_id = $1 AND status IN ('pending_owner', 'pending_admin'))`, id, actor, now, reason); err != nil {
			return fmt.Errorf("linking: thu hồi: %w", err)
		}
		return audit(ctx, tx, r.owner.Id, actor, "link.revoke", id, reason, map[string]any{"status": "revoked"}, now)
	})
	if err != nil {
		return api.Link{}, err
	}
	r, err := load(ctx, s.repo.pool, uuid.Nil, today, uuid.Nil, id, false)
	if err != nil {
		return api.Link{}, err
	}
	s.tellResult(ctx, actor, r)
	return s.toAPI(r, uuid.Nil, Actor{}), nil
}

// Viewable: HTX mà viewerHtxID đang được xem qua liên kết đang chạy, chưa hết hạn.
func (s *service) Viewable(ctx context.Context, viewerHtxID uuid.UUID) (api.HtxRefList, error) {
	out := api.HtxRefList{Items: []api.HtxRef{}}
	rows, err := s.repo.pool.Query(ctx, `
SELECT h.id, h.name, p.name FROM htx_link l JOIN htx h ON h.id = l.owner_htx_id LEFT JOIN adm_unit p ON p.code = h.province_code
WHERE l.viewer_htx_id = $1 AND l.parent_id IS NULL AND l.status = 'active' AND l.ends_on >= $2
ORDER BY lower(h.name), h.id`, viewerHtxID, s.today())
	if err != nil {
		return out, fmt.Errorf("linking: đọc HTX được xem: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (api.HtxRef, error) {
		var h api.HtxRef
		return h, r.Scan(&h.Id, &h.Name, &h.ProvinceName)
	})
	if err != nil {
		return out, fmt.Errorf("linking: đọc HTX được xem: %w", err)
	}
	out.Items = append(out.Items, items...)
	return out, nil
}

// Grants: HTX đã được Admin chọn cho từng người dùng (cột "Xem dữ liệu HTX", FN-07 B4).
func (s *service) Grants(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID][]api.HtxRef, error) {
	out := map[uuid.UUID][]api.HtxRef{}
	if len(userIDs) == 0 {
		return out, nil
	}
	rows, err := s.repo.pool.Query(ctx, `
SELECT g.user_id, h.id, h.name, p.name FROM htx_link_user g JOIN htx h ON h.id = g.owner_htx_id
LEFT JOIN adm_unit p ON p.code = h.province_code
WHERE g.user_id = ANY($1) ORDER BY g.user_id, lower(h.name), h.id`, userIDs)
	if err != nil {
		return nil, fmt.Errorf("linking: đọc quyền xem HTX: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			u uuid.UUID
			h api.HtxRef
		)
		if err := rows.Scan(&u, &h.Id, &h.Name, &h.ProvinceName); err != nil {
			return nil, fmt.Errorf("linking: đọc quyền xem HTX: %w", err)
		}
		out[u] = append(out[u], h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("linking: đọc quyền xem HTX: %w", err)
	}
	return out, nil
}

// CheckGrants kiểm lựa chọn "Được xem dữ liệu của HTX": HTX mới chọn phải đang có liên kết chạy với HTX của người
// dùng; HTX đã chọn từ trước được giữ dù liên kết đã hết. Người không thuộc HTX nào (Admin) không chọn được.
func (s *service) CheckGrants(ctx context.Context, userID uuid.UUID, viewerHtxID *uuid.UUID, ownerIDs []uuid.UUID) error {
	if len(ownerIDs) == 0 {
		return nil
	}
	if viewerHtxID == nil {
		return httpx.InvalidField("viewHtxIds", "Tài khoản Admin không cần chọn HTX được xem")
	}
	viewable, err := s.Viewable(ctx, *viewerHtxID)
	if err != nil {
		return err
	}
	old, err := s.Grants(ctx, []uuid.UUID{userID})
	if err != nil {
		return err
	}
	for _, id := range ownerIDs {
		ok := slices.ContainsFunc(viewable.Items, func(h api.HtxRef) bool { return h.Id == id }) ||
			slices.ContainsFunc(old[userID], func(h api.HtxRef) bool { return h.Id == id })
		if !ok {
			return httpx.InvalidField("viewHtxIds", "HTX này chưa có liên kết đang chạy với HTX của người dùng")
		}
	}
	return nil
}

// SetGrants thay lựa chọn của người dùng (đã qua CheckGrants) và ghi nhật ký.
func (s *service) SetGrants(ctx context.Context, actor, userID uuid.UUID, viewerHtxID *uuid.UUID, ownerIDs []uuid.UUID) error {
	if err := s.CheckGrants(ctx, userID, viewerHtxID, ownerIDs); err != nil {
		return err
	}
	now := s.now()
	if ownerIDs == nil {
		ownerIDs = []uuid.UUID{}
	}
	return s.repo.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM htx_link_user WHERE user_id = $1 AND NOT (owner_htx_id = ANY($2))`, userID, ownerIDs); err != nil {
			return fmt.Errorf("linking: bỏ quyền xem HTX: %w", err)
		}
		for _, id := range ownerIDs {
			if _, err := tx.Exec(ctx, `
INSERT INTO htx_link_user (user_id, viewer_htx_id, owner_htx_id, created_by, created_at) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT DO NOTHING`, userID, *viewerHtxID, id, actor, now); err != nil {
				return fmt.Errorf("linking: lưu quyền xem HTX: %w", err)
			}
		}
		if viewerHtxID == nil {
			return nil
		}
		return audit(ctx, tx, *viewerHtxID, actor, "link.grant", userID, nil, map[string]any{"ownerHtxIds": ownerIDs}, now)
	})
}
