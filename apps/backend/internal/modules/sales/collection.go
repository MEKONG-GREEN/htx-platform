package sales

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/production"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/doccode"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// FN-23 Thu gom rơm: phiếu CT-TG theo thửa, 6 bước (B3), tiến độ = số bước Xong / 6 (BR-06).

const (
	stepWeigh = 5 // Cân mẫu và kiểm tra: tự Xong khi lô được duyệt Đạt.
	stepStock = 6 // Nhập kho: mở khi bước 5 Xong (AC-01).
)

// strawSetup là loại phụ phẩm Rơm và thông số hiệu lực hôm nay; nil khi chưa sẵn sàng (điều kiện tiên quyết FN-23).
func (s *service) strawSetup(ctx context.Context, on time.Time) (*api.ByproductParam, error) {
	b, err := s.straw(ctx)
	if err != nil || b == nil {
		return nil, err
	}
	return s.strawParamAt(ctx, b, on)
}

// parcelOption là thửa có rơm của một kế hoạch lúa đã gặt, có cán bộ phụ trách.
type parcelOption struct {
	api.CollectionParcelOption
}

// collectionParcels trả thửa có rơm trong vụ đang chạy (G6-20): kế hoạch lúa đã có đợt thu (thửa đã gặt), thửa có cán bộ
// phụ trách (FN-13), dự báo theo BR-03.
func (s *service) collectionParcels(ctx context.Context, htxID uuid.UUID, param *api.ByproductParam) ([]parcelOption, *api.SeasonWindow, error) {
	season, err := s.plans.CurrentSeason(ctx, htxID)
	if err != nil {
		return nil, nil, err
	}
	plans, err := s.plans.SalesPlans(ctx, htxID)
	if err != nil {
		return nil, nil, err
	}
	var rice []production.SalesPlan
	var vids []uuid.UUID
	for _, p := range plans {
		if p.CropGroup != api.CropGroupRice || p.LastHarvest == nil {
			continue
		}
		if season != nil && (p.SeasonKind != season.Kind || p.SeasonYear != season.Year) {
			continue
		}
		rice, vids = append(rice, p), append(vids, p.VarietyID)
	}
	if len(rice) == 0 {
		return []parcelOption{}, season, nil
	}
	varieties, err := s.cat.VarietiesByID(ctx, vids)
	if err != nil {
		return nil, nil, err
	}
	parcels, err := s.staff.ParcelOptions(ctx, htxID)
	if err != nil {
		return nil, nil, err
	}
	byID := map[uuid.UUID]api.StaffParcelOption{}
	for _, p := range parcels.Items {
		byID[p.Id] = p
	}
	var kg *string
	if param != nil {
		kg = param.AvgKgPerUnit
	}
	out := []parcelOption{}
	for _, p := range rice {
		harvested := date(*p.LastHarvest)
		for _, pid := range p.ParcelIDs {
			pc, ok := byID[pid]
			if !ok || pc.StaffId == nil || pc.StaffName == nil {
				continue
			}
			rolls, ton := strawForecast(pc.AreaHa, varieties[p.VarietyID].StrawTonPerHa, kg)
			out = append(out, parcelOption{api.CollectionParcelOption{
				PlanId: p.ID, PlanName: p.CropName + " " + p.VarietyName, SeasonKind: p.SeasonKind, SeasonYear: p.SeasonYear,
				ParcelId: pc.Id, ParcelCode: pc.Code, ParcelName: pc.Name, AreaHa: pc.AreaHa, StaffId: *pc.StaffId, StaffName: *pc.StaffName,
				HarvestedOn: &harvested, ForecastRolls: rolls, ForecastTon: ton,
			}})
		}
	}
	return out, season, nil
}

func (s *service) CollectionOptions(ctx context.Context, htxID uuid.UUID) (api.CollectionOptions, error) {
	param, err := s.strawSetup(ctx, vnToday(s.now()))
	if err != nil {
		return api.CollectionOptions{}, err
	}
	opts, _, err := s.collectionParcels(ctx, htxID, param)
	if err != nil {
		return api.CollectionOptions{}, err
	}
	out := api.CollectionOptions{Parcels: make([]api.CollectionParcelOption, 0, len(opts)),
		StrawReady: param != nil && param.AvgKgPerUnit != nil && param.MinSamples != nil}
	for _, o := range opts {
		out.Parcels = append(out.Parcels, o.CollectionParcelOption)
	}
	return out, nil
}

// CreateCollection: "Tạo phiếu" (FN-23 B2). Số cuộn vượt dự báo của thửa thì chặn (quyết định 08/12).
func (s *service) CreateCollection(ctx context.Context, htxID uuid.UUID, actor Actor, in api.CollectionInput) (api.CollectionTicket, error) {
	today := vnToday(s.now())
	param, err := s.strawSetup(ctx, today)
	if err != nil {
		return api.CollectionTicket{}, err
	}
	opts, _, err := s.collectionParcels(ctx, htxID, param)
	if err != nil {
		return api.CollectionTicket{}, err
	}
	var fe httpx.FieldErrors
	var opt *parcelOption
	for i := range opts {
		if opts[i].PlanId == in.PlanId && opts[i].ParcelId == in.ParcelId {
			opt = &opts[i]
		}
	}
	switch {
	case param == nil || param.AvgKgPerUnit == nil:
		fe.Add("parcelId", "Chưa có thông số quy đổi rơm (FN-04), liên hệ Admin")
	case opt == nil:
		fe.Add("parcelId", "Chọn thửa ruộng có rơm")
	}
	switch {
	case in.ExpectedRolls <= 0:
		fe.Add("expectedRolls", "Nhập số cuộn dự kiến")
	case opt != nil && opt.ForecastRolls != nil && in.ExpectedRolls > *opt.ForecastRolls:
		fe.Add("expectedRolls", fmt.Sprintf("Vượt dự báo của thửa (khoảng %s cuộn với %s ha). Kiểm tra lại.",
			vnMoney(int64(*opt.ForecastRolls)), vnQty(opt.AreaHa)))
	}
	if in.AppointmentOn.IsZero() {
		fe.Add("appointmentOn", "Chọn ngày hẹn thu")
	}
	if !in.Vehicle.Valid() {
		fe.Add("vehicle", "Chọn xe thu gom")
	}
	if in.Id == uuid.Nil {
		fe.Add("id", "Thiếu id phiếu")
	}
	if err := fe.Err(); err != nil {
		return api.CollectionTicket{}, err
	}
	now := s.now()
	err = s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM collection_ticket WHERE id = $1)`, in.Id).Scan(&exists); err != nil {
			return fmt.Errorf("sales: kiểm id phiếu: %w", err)
		}
		if exists {
			return apperr.New(shared.CodeConflict)
		}
		code, err := doccode.Next(ctx, tx, htxID, doccode.Collection, today.Year())
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO collection_ticket (id, htx_id, code, plan_id, parcel_id, parcel_name, staff_id, staff_name, area_ha, expected_rolls,
  appointment_on, vehicle, created_by, created_at, updated_by, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $13, $14)`,
			in.Id, htxID, code, opt.PlanId, opt.ParcelId, opt.ParcelName, opt.StaffId, opt.StaffName, opt.AreaHa, in.ExpectedRolls,
			day(in.AppointmentOn.Time), string(in.Vehicle), actor.ID, now); err != nil {
			return fmt.Errorf("sales: lưu phiếu thu gom: %w", err)
		}
		return audit(ctx, tx, htxID, &actor.ID, "collection.create", "collection_ticket", in.Id, nil, nil,
			map[string]any{"code": code, "parcelId": opt.ParcelId, "expectedRolls": in.ExpectedRolls}, now)
	})
	if err != nil {
		return api.CollectionTicket{}, err
	}
	out, err := s.Collection(ctx, htxID, in.Id)
	if err != nil {
		return out, err
	}
	// B2: cán bộ phụ trách nhận thông báo lịch hẹn.
	if users, err := s.staff.UserIDs(ctx, htxID, []uuid.UUID{out.StaffId}); err != nil {
		s.logger.ErrorContext(ctx, "đọc tài khoản cán bộ để thông báo thất bại", "err", err)
	} else if u, ok := users[out.StaffId]; ok {
		s.notifyUsers(ctx, htxID, []uuid.UUID{u}, notification.Draft{Type: api.NotificationTypeCollectionAppointment,
			Title: "Lịch hẹn thu rơm · " + out.Code,
			Body:  out.ParcelName + " · " + vnMoney(int64(out.ExpectedRolls)) + " cuộn · hẹn thu " + vnDate(out.AppointmentOn.Time),
			Link:  "PhieuThuGom?id=" + out.Id.String()})
	}
	return out, nil
}

// --- đọc ---

const ticketCols = `
SELECT t.id, t.code, t.plan_id, t.parcel_id, t.parcel_name, t.staff_id, t.staff_name, t.area_ha::text, t.expected_rolls,
       t.appointment_on, t.vehicle, t.status, t.received_rolls, t.created_at,
       b.id, b.code, b.status, b.weighed_on,
       (SELECT avg(ws.weight_kg)::numeric(10,3)::text FROM weigh_sample ws WHERE ws.htx_id = t.htx_id AND ws.batch_id = b.id)
FROM collection_ticket t
LEFT JOIN LATERAL (SELECT wb.id, wb.code, wb.status, wb.weighed_on FROM weigh_batch_ticket bt JOIN weigh_batch wb ON wb.id = bt.batch_id
                   WHERE bt.htx_id = t.htx_id AND bt.ticket_id = t.id ORDER BY wb.created_at DESC LIMIT 1) b ON true`

func scanTicket(row pgx.Row) (api.CollectionTicket, error) {
	var (
		t           api.CollectionTicket
		appt        time.Time
		vehicle     string
		status      string
		batchStatus *string
		weighed     *time.Time
	)
	err := row.Scan(&t.Id, &t.Code, &t.PlanId, &t.ParcelId, &t.ParcelName, &t.StaffId, &t.StaffName, &t.AreaHa, &t.ExpectedRolls,
		&appt, &vehicle, &status, &t.ReceivedRolls, &t.CreatedAt, &t.BatchId, &t.BatchCode, &batchStatus, &weighed, &t.AvgKg)
	if err != nil {
		return t, err
	}
	t.AppointmentOn, t.Vehicle, t.Status = date(appt), api.CollectionVehicle(vehicle), api.CollectionStatus(status)
	t.AreaHa = fmtQty(rat(t.AreaHa))
	if batchStatus != nil {
		bs := api.WeighBatchStatus(*batchStatus)
		t.BatchStatus = &bs
	}
	if weighed != nil {
		d := date(*weighed)
		t.WeighedOn = &d
	}
	if t.AvgKg != nil {
		a := fmtQty(rat(*t.AvgKg))
		t.AvgKg = &a
	}
	t.Steps = []api.CollectionStep{}
	return t, nil
}

// fillTickets thêm 6 bước, kế hoạch, ngày gặt, dự báo.
func (s *service) fillTickets(ctx context.Context, htxID uuid.UUID, list []api.CollectionTicket) ([]api.CollectionTicket, error) {
	if len(list) == 0 {
		return []api.CollectionTicket{}, nil
	}
	ids := make([]uuid.UUID, 0, len(list))
	for _, t := range list {
		ids = append(ids, t.Id)
	}
	rows, err := s.repo.pool.Query(ctx, `
SELECT s.ticket_id, s.step_no, s.done_on, s.lat::text, s.lng::text, u.full_name FROM collection_step s LEFT JOIN "user" u ON u.id = s.done_by
WHERE s.htx_id = $1 AND s.ticket_id = ANY($2)`, htxID, ids)
	if err != nil {
		return nil, fmt.Errorf("sales: đọc bước thu gom: %w", err)
	}
	steps := map[uuid.UUID]map[int]api.CollectionStep{}
	for rows.Next() {
		var (
			tid uuid.UUID
			st  api.CollectionStep
			on  time.Time
		)
		if err := rows.Scan(&tid, &st.No, &on, &st.Lat, &st.Lng, &st.DoneByName); err != nil {
			rows.Close()
			return nil, fmt.Errorf("sales: đọc bước thu gom: %w", err)
		}
		d := date(on)
		st.Done, st.DoneOn = true, &d
		if steps[tid] == nil {
			steps[tid] = map[int]api.CollectionStep{}
		}
		steps[tid][st.No] = st
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sales: đọc bước thu gom: %w", err)
	}
	plans, err := s.plans.SalesPlans(ctx, htxID)
	if err != nil {
		return nil, err
	}
	byPlan := map[uuid.UUID]production.SalesPlan{}
	var vids []uuid.UUID
	for _, p := range plans {
		byPlan[p.ID] = p
		vids = append(vids, p.VarietyID)
	}
	varieties, err := s.cat.VarietiesByID(ctx, vids)
	if err != nil {
		return nil, err
	}
	param, err := s.strawSetup(ctx, vnToday(s.now()))
	if err != nil {
		return nil, err
	}
	var kg *string
	if param != nil {
		kg = param.AvgKgPerUnit
	}
	for i := range list {
		t := &list[i]
		for no := 1; no <= 6; no++ {
			st, ok := steps[t.Id][no]
			if !ok {
				st = api.CollectionStep{No: no}
			}
			if st.Done {
				t.DoneCount++
			}
			t.Steps = append(t.Steps, st)
		}
		p := byPlan[t.PlanId]
		t.PlanName, t.SeasonKind, t.SeasonYear = p.CropName+" "+p.VarietyName, p.SeasonKind, p.SeasonYear
		if p.LastHarvest != nil {
			d := date(*p.LastHarvest)
			t.HarvestedOn = &d
		}
		t.ForecastRolls, t.ForecastTon = strawForecast(t.AreaHa, varieties[p.VarietyID].StrawTonPerHa, kg)
	}
	return list, nil
}

func (s *service) Collection(ctx context.Context, htxID, id uuid.UUID) (api.CollectionTicket, error) {
	t, err := scanTicket(s.repo.pool.QueryRow(ctx, ticketCols+` WHERE t.htx_id = $1 AND t.id = $2`, htxID, id))
	if err != nil {
		return t, notFound(err, "phiếu thu gom")
	}
	out, err := s.fillTickets(ctx, htxID, []api.CollectionTicket{t})
	if err != nil {
		return t, err
	}
	return out[0], nil
}

func (s *service) Collections(ctx context.Context, htxID uuid.UUID, f ListFilter, tab *api.CollectionStatus) (api.CollectionList, error) {
	page, size := httpx.Paging(f.Page, f.PageSize)
	out := api.CollectionList{Items: []api.CollectionTicket{}, Page: page, PageSize: size}
	season, err := s.plans.CurrentSeason(ctx, htxID)
	if err != nil {
		return out, err
	}
	out.Season = season
	var planIDs []uuid.UUID
	if season != nil {
		plans, err := s.plans.SalesPlans(ctx, htxID)
		if err != nil {
			return out, err
		}
		planIDs = []uuid.UUID{}
		for _, p := range plans {
			if p.SeasonKind == season.Kind && p.SeasonYear == season.Year {
				planIDs = append(planIDs, p.ID)
			}
		}
	}
	like := httpx.LikePattern(f.Q)
	const where = ` WHERE t.htx_id = $1 AND ($2::uuid[] IS NULL OR t.plan_id = ANY($2)) AND ($3 = '' OR t.staff_name ILIKE $3 OR t.code ILIKE $3)`
	if err := s.repo.pool.QueryRow(ctx, `
SELECT count(*), count(*) FILTER (WHERE t.status = 'waiting_weigh'), count(*) FILTER (WHERE t.status = 'waiting_review'),
       count(*) FILTER (WHERE t.status IN ('done', 'ended'))
FROM collection_ticket t`+where, htxID, planIDs, like).Scan(&out.Counts.All, &out.Counts.WaitingWeigh, &out.Counts.WaitingReview,
		&out.Counts.Done); err != nil {
		return out, fmt.Errorf("sales: đếm phiếu thu gom: %w", err)
	}
	// Tab Đã xong gồm cả phiếu Kết thúc – không nhập kho.
	var statuses []string
	out.Total = out.Counts.All
	if tab != nil {
		switch *tab {
		case api.CollectionStatusDone:
			statuses, out.Total = []string{"done", "ended"}, out.Counts.Done
		case api.CollectionStatusWaitingWeigh:
			statuses, out.Total = []string{"waiting_weigh"}, out.Counts.WaitingWeigh
		case api.CollectionStatusWaitingReview:
			statuses, out.Total = []string{"waiting_review"}, out.Counts.WaitingReview
		default:
			statuses = []string{string(*tab)}
		}
	}
	rows, err := s.repo.pool.Query(ctx, ticketCols+where+` AND ($4::text[] IS NULL OR t.status = ANY($4))
ORDER BY t.appointment_on DESC, t.created_at DESC LIMIT $5 OFFSET $6`, htxID, planIDs, like, statuses, size, (page-1)*size)
	if err != nil {
		return out, fmt.Errorf("sales: đọc phiếu thu gom: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.CollectionTicket, error) { return scanTicket(row) })
	if err != nil {
		return out, fmt.Errorf("sales: đọc phiếu thu gom: %w", err)
	}
	if out.Items, err = s.fillTickets(ctx, htxID, list); err != nil {
		return out, err
	}
	return out, nil
}

// --- xác nhận bước (B3) ---

func parseCoord(s *string, limit float64) (*string, bool) {
	if s == nil {
		return nil, true
	}
	f, err := strconv.ParseFloat(*s, 64)
	if err != nil || f < -limit || f > limit {
		return nil, false
	}
	v := strconv.FormatFloat(f, 'f', 6, 64)
	return &v, true
}

// ConfirmStep xác nhận bước no: ghi ngày, GPS, người làm. Bước 5 tự Xong khi lô Đạt; bước 6 khóa tới khi bước 5 Xong
// (AC-01) và ghi số cuộn nhập thực tế (G6-17), phiếu chuyển Đã xong.
func (s *service) ConfirmStep(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, no int, in api.StepConfirmInput) (api.CollectionTicket, error) {
	var fe httpx.FieldErrors
	today := vnToday(s.now())
	if no < 1 || no > 6 {
		return api.CollectionTicket{}, apperr.New(shared.CodeNotFound)
	}
	if no == stepWeigh {
		return api.CollectionTicket{}, httpx.InvalidField("no", "Bước Cân mẫu tự Xong khi lô được duyệt Đạt")
	}
	on := day(in.DoneOn.Time)
	switch {
	case in.DoneOn.IsZero():
		fe.Add("doneOn", "Chọn ngày làm")
	case on.After(today):
		fe.Add("doneOn", "Ngày làm không được sau hôm nay")
	}
	lat, okLat := parseCoord(in.Lat, 90)
	lng, okLng := parseCoord(in.Lng, 180)
	if !okLat || !okLng || (lat == nil) != (lng == nil) {
		fe.Add("lat", "Vị trí GPS không hợp lệ")
	}
	if no == stepStock && (in.ReceivedRolls == nil || *in.ReceivedRolls < 0) {
		fe.Add("receivedRolls", "Nhập số cuộn nhập kho")
	}
	if err := fe.Err(); err != nil {
		return api.CollectionTicket{}, err
	}
	now := s.now()
	err := s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		var status string
		err := tx.QueryRow(ctx, `SELECT status FROM collection_ticket WHERE htx_id = $1 AND id = $2 FOR UPDATE`, htxID, id).Scan(&status)
		if err != nil {
			return notFound(err, "phiếu thu gom")
		}
		var done, weighDone bool
		if err := tx.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM collection_step WHERE htx_id = $1 AND ticket_id = $2 AND step_no = $3),
       EXISTS (SELECT 1 FROM collection_step WHERE htx_id = $1 AND ticket_id = $2 AND step_no = 5)`, htxID, id, no).Scan(&done, &weighDone); err != nil {
			return fmt.Errorf("sales: đọc bước: %w", err)
		}
		if done {
			return nil
		}
		if status == string(api.CollectionStatusDone) || status == string(api.CollectionStatusEnded) {
			return apperr.New(shared.CodeConflict)
		}
		if no == stepStock && !weighDone {
			return apperr.New(shared.CodeStepLocked)
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO collection_step (ticket_id, htx_id, step_no, done_on, lat, lng, done_by, done_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			id, htxID, no, on, lat, lng, actor.ID, now); err != nil {
			return fmt.Errorf("sales: lưu bước: %w", err)
		}
		if no == stepStock {
			if _, err := tx.Exec(ctx, `
UPDATE collection_ticket SET status = 'done', received_rolls = $3, updated_by = $4, updated_at = $5 WHERE htx_id = $1 AND id = $2`,
				htxID, id, *in.ReceivedRolls, actor.ID, now); err != nil {
				return fmt.Errorf("sales: nhập kho rơm: %w", err)
			}
		}
		return audit(ctx, tx, htxID, &actor.ID, "collection.step", "collection_ticket", id, nil, nil, map[string]any{"step": no}, now)
	})
	if err != nil {
		return api.CollectionTicket{}, err
	}
	return s.Collection(ctx, htxID, id)
}

// StrawKgPerRoll là kg bình quân mỗi cuộn rơm theo thông số Phụ phẩm hiệu lực ngày on (FN-04), dùng cho báo cáo thu gom
// khi vụ chưa có cuộn mẫu (G8-11).
func (s *service) StrawKgPerRoll(ctx context.Context, on time.Time) (*string, error) {
	p, err := s.strawSetup(ctx, on)
	if err != nil || p == nil {
		return nil, err
	}
	return p.AvgKgPerUnit, nil
}
