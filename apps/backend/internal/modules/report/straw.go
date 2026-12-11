package report

import (
	"context"
	"fmt"
	"math/big"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

type ticketRow struct {
	Staff    uuid.UUID
	Name     string
	Expected int
	Received int
	Stored   *time.Time
}

// strawData là phiếu thu gom của kế hoạch trong vụ và kg/cuộn dùng để đổi ra tấn.
type strawData struct {
	Tickets []ticketRow
	Kg      *big.Rat
	Passed  int
	Failed  int
	Samples int
	SampOK  int
}

func (s *service) strawData(ctx context.Context, htxID uuid.UUID, sc scope, staff *uuid.UUID) (strawData, error) {
	var d strawData
	ids := sc.planIDs()
	if len(ids) == 0 {
		return d, nil
	}
	rows, err := s.pool.Query(ctx, `
SELECT t.staff_id, t.staff_name, t.expected_rolls, COALESCE(t.received_rolls, 0),
       (SELECT done_on FROM collection_step cs WHERE cs.ticket_id = t.id AND cs.htx_id = t.htx_id AND cs.step_no = 6)
FROM collection_ticket t
WHERE t.htx_id = $1 AND t.plan_id = ANY($2) AND ($3::uuid IS NULL OR t.staff_id = $3)
ORDER BY t.code`, htxID, ids, staff)
	if err != nil {
		return d, fmt.Errorf("report: đọc phiếu thu gom: %w", err)
	}
	for rows.Next() {
		var t ticketRow
		if err := rows.Scan(&t.Staff, &t.Name, &t.Expected, &t.Received, &t.Stored); err != nil {
			rows.Close()
			return d, fmt.Errorf("report: đọc phiếu thu gom: %w", err)
		}
		if t.Stored != nil {
			v := day(*t.Stored)
			t.Stored = &v
		}
		d.Tickets = append(d.Tickets, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return d, fmt.Errorf("report: đọc phiếu thu gom: %w", err)
	}
	var avg *string
	if err := s.pool.QueryRow(ctx, `
WITH b AS (
  SELECT DISTINCT wb.id, wb.status FROM weigh_batch wb
  JOIN weigh_batch_ticket bt ON bt.batch_id = wb.id AND bt.htx_id = wb.htx_id
  JOIN collection_ticket t ON t.id = bt.ticket_id AND t.htx_id = bt.htx_id
  WHERE wb.htx_id = $1 AND t.plan_id = ANY($2) AND ($3::uuid IS NULL OR t.staff_id = $3))
SELECT (SELECT count(*) FROM b WHERE status = 'passed'), (SELECT count(*) FROM b WHERE status = 'failed'),
       count(ws.id), count(ws.id) FILTER (WHERE ws.passed), avg(ws.weight_kg)::text
FROM weigh_sample ws WHERE ws.htx_id = $1 AND ws.batch_id IN (SELECT id FROM b)`, htxID, ids, staff).
		Scan(&d.Passed, &d.Failed, &d.Samples, &d.SampOK, &avg); err != nil {
		return d, fmt.Errorf("report: đọc lô cân: %w", err)
	}
	if avg != nil {
		d.Kg = rat(*avg)
		return d, nil
	}
	kg, err := s.straw.StrawKgPerRoll(ctx, sc.Today)
	if err != nil {
		return d, err
	}
	if kg != nil {
		d.Kg = rat(*kg)
	}
	return d, nil
}

// ton đổi số cuộn ra tấn; chưa có kg/cuộn thì 0.
func (d strawData) ton(rolls int) *big.Rat {
	if d.Kg == nil {
		return zero()
	}
	return kgToTon(mul(big.NewRat(int64(rolls), 1), d.Kg))
}

// Straw là DDThuGom (FN-30 B8, G8-11).
func (s *service) Straw(ctx context.Context, htxID uuid.UUID, f Filter) (api.StrawReport, error) {
	sc, err := s.load(ctx, htxID, Filter{SeasonID: f.SeasonID})
	if err != nil {
		return api.StrawReport{}, err
	}
	d, err := s.strawData(ctx, htxID, sc, f.StaffID)
	if err != nil {
		return api.StrawReport{}, err
	}
	out := api.StrawReport{Season: sc.Season, ByStaff: []api.StrawStaff{}, Weeks: []api.StrawWeek{}, BatchesPassed: d.Passed,
		BatchesFailed: d.Failed, Samples: d.Samples, SamplesPassed: d.SampOK}
	if d.Kg != nil {
		v := fmtQty(d.Kg)
		out.KgPerRoll = &v
	}
	type acc struct{ exp, rec int }
	by := map[uuid.UUID]*acc{}
	weekStart := sc.Today.AddDate(0, 0, -7*8+1)
	weeks := make([]int, 8)
	for _, t := range d.Tickets {
		out.ExpectedRolls += t.Expected
		out.ReceivedRolls += t.Received
		sc.Names[t.Staff] = t.Name
		a := by[t.Staff]
		if a == nil {
			a = &acc{}
			by[t.Staff] = a
		}
		a.exp, a.rec = a.exp+t.Expected, a.rec+t.Received
		if t.Stored != nil && !t.Stored.Before(weekStart) && !t.Stored.After(sc.Today) {
			weeks[int(t.Stored.Sub(weekStart).Hours()/24)/7] += t.Received
		}
	}
	out.ExpectedTon, out.ActualTon = fmtQty(d.ton(out.ExpectedRolls)), fmtQty(d.ton(out.ReceivedRolls))
	keys := make([]uuid.UUID, 0, len(by))
	for k := range by {
		keys = append(keys, k)
	}
	for _, k := range sc.staffOrder(keys) {
		out.ByStaff = append(out.ByStaff, api.StrawStaff{Staff: sc.ref(k), ExpectedTon: fmtQty(d.ton(by[k].exp)), ActualTon: fmtQty(d.ton(by[k].rec))})
	}
	for i, r := range weeks {
		out.Weeks = append(out.Weeks, api.StrawWeek{WeekStart: date(weekStart.AddDate(0, 0, 7*i)), Ton: fmtQty(d.ton(r))})
	}
	return out, nil
}
