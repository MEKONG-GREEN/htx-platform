package admindata

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/pii"
)

// lateDays: kế hoạch "Chậm lịch" khi có bước đến hạn quá 7 ngày chưa xác nhận (G8-05).
const lateDays = 7

// inSeason là điều kiện ngày nằm trong khung mùa của HTX (khung HTX chọn, không có thì khung chuẩn); $n nil là mọi mùa.
func inSeason(htxCol, dateCol, n string) string {
	return fmt.Sprintf(`(%[3]s::uuid IS NULL OR %[2]s BETWEEN
  COALESCE((SELECT hs.starts_on FROM htx_season hs WHERE hs.htx_id = %[1]s AND hs.season_id = %[3]s), (SELECT se.starts_on FROM season se WHERE se.id = %[3]s))
  AND COALESCE((SELECT hs.ends_on FROM htx_season hs WHERE hs.htx_id = %[1]s AND hs.season_id = %[3]s), (SELECT se.ends_on FROM season se WHERE se.id = %[3]s)))`,
		htxCol, dateCol, n)
}

// collect chạy truy vấn và dựng dòng bằng scan.
func collect(ctx context.Context, s *service, what, sql string, args []any, scan func(pgx.Rows) (row, error)) ([]row, error) {
	rs, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("admindata: đọc %s: %w", what, err)
	}
	defer rs.Close()
	var out []row
	for rs.Next() {
		r, err := scan(rs)
		if err != nil {
			return nil, fmt.Errorf("admindata: đọc %s: %w", what, err)
		}
		out = append(out, r)
	}
	if err := rs.Err(); err != nil {
		return nil, fmt.Errorf("admindata: đọc %s: %w", what, err)
	}
	return out, nil
}

var htxCol = col{key: "htx_name", label: "HTX", kind: kText}

var sections = map[api.AdminDataSectionKey]section{
	api.AdminDataSectionKeyPlans: {
		module: shared.ModulePlan, seasonal: true,
		tabs: []tabDef{{"all", "plans", ""}, {"in_progress", "plans", "in_progress"}, {"starting", "plans", "starting"}, {"late", "plans", "late"}},
		views: map[string]view{"plans": {cols: []col{htxCol, {key: "crop", label: "Cây, vật nuôi", kind: kText},
			{key: "variety", label: "Giống", kind: kText}, {key: "area_ha", label: "Diện tích (ha)", kind: kQty},
			{key: "head_count", label: "Số con", kind: kQty},
			{key: "starts_on", label: "Gieo từ", kind: kDate}, {key: "ends_on", label: "Đến", kind: kDate},
			{key: "process", label: "Quy trình", kind: kText}, {key: "expected_yield", label: "Sản lượng dự kiến", kind: kQty},
			{key: "yield_unit", label: "Đơn vị", kind: kStatus}, {key: "diary", label: "Nhật ký (bước)", kind: kRatio},
			{key: "progress", label: "Tiến độ", kind: kStatus}}, load: loadPlans}},
	},
	api.AdminDataSectionKeyDiary: {
		module: shared.ModuleDiary, seasonal: true,
		tabs: []tabDef{{"confirmed", "steps", ""}, {"deviation", "steps", "deviation"}, {"missing_photo", "steps", "missing_photo"}, {"harvest", "harvest", ""}},
		views: map[string]view{
			"steps": {cols: []col{htxCol, {key: "plan", label: "Kế hoạch", kind: kText}, {key: "step", label: "Bước", kind: kText},
				{key: "done_on", label: "Ngày làm", kind: kDate}, {key: "confirmed_by", label: "Người xác nhận", kind: kText},
				{key: "photos", label: "Ảnh", kind: kCount}, {key: "check", label: "Kiểm tra", kind: kStatus},
				{key: "plan_id", label: "Mã kế hoạch", kind: kText, exportOnly: true}}, load: loadSteps},
			"harvest": {cols: []col{htxCol, {key: "plan", label: "Kế hoạch", kind: kText},
				{key: "harvested_on", label: "Ngày thu", kind: kDate}, {key: "area_ha", label: "Diện tích (ha)", kind: kQty},
				{key: "head_count", label: "Số con", kind: kQty},
				{key: "quantity", label: "Sản lượng", kind: kQty}, {key: "unit", label: "Đơn vị", kind: kStatus},
				{key: "moisture_pct", label: "Độ ẩm (%)", kind: kQty}, {key: "adjusted", label: "Điều chỉnh sau chốt", kind: kStatus},
				{key: "plan_id", label: "Mã kế hoạch", kind: kText, exportOnly: true}}, load: loadHarvests},
		},
	},
	api.AdminDataSectionKeyContracts: {
		module: shared.ModuleSales,
		tabs:   []tabDef{{"all", "contracts", ""}, {"signed", "contracts", "signed"}, {"pending", "contracts", "pending"}, {"completed", "contracts", "completed"}},
		views: map[string]view{"contracts": {cols: []col{htxCol, {key: "code", label: "Hợp đồng", kind: kText},
			{key: "buyer", label: "Đơn vị mua", kind: kText}, {key: "product", label: "Sản phẩm", kind: kText},
			{key: "qty", label: "Số lượng", kind: kQty}, {key: "unit", label: "Đơn vị", kind: kStatus},
			{key: "amount", label: "Giá trị (đ)", kind: kMoney}, {key: "signed", label: "Ký xác nhận", kind: kRatio},
			{key: "qr", label: "Mã QR", kind: kStatus}, {key: "status", label: "Trạng thái", kind: kStatus}}, load: loadContracts}},
	},
	api.AdminDataSectionKeyInventory: {
		module: shared.ModuleInventory, seasonal: true,
		tabs: []tabDef{{"stock", "stock", ""}, {"receipts", "receipts", ""}, {"issues", "issues", ""}, {"consumption", "consumption", ""}},
		views: map[string]view{
			"stock": {cols: []col{htxCol, {key: "material", label: "Vật tư", kind: kText}, {key: "group", label: "Nhóm", kind: kStatus},
				{key: "on_hand", label: "Tồn hiện tại", kind: kQty}, {key: "unit", label: "Đơn vị", kind: kText},
				{key: "received", label: "Nhập trong vụ", kind: kQty}, {key: "issued", label: "Xuất trong vụ", kind: kQty},
				{key: "alert", label: "Cảnh báo", kind: kStatus}}, load: loadStock},
			"receipts": {cols: []col{htxCol, {key: "code", label: "Phiếu", kind: kText}, {key: "received_on", label: "Ngày nhập", kind: kDate},
				{key: "source", label: "Nguồn", kind: kStatus}, {key: "supplier", label: "Nhà cung cấp", kind: kText},
				{key: "total", label: "Thành tiền (đ)", kind: kMoney}, {key: "status", label: "Trạng thái", kind: kStatus}}, load: loadReceipts},
			"issues": {cols: []col{htxCol, {key: "code", label: "Phiếu", kind: kText}, {key: "issued_on", label: "Ngày xuất", kind: kDate},
				{key: "purpose", label: "Mục đích", kind: kStatus}, {key: "target", label: "Cấp cho", kind: kText},
				{key: "total", label: "Thành tiền (đ)", kind: kMoney}, {key: "status", label: "Trạng thái", kind: kStatus}}, load: loadIssues},
			"consumption": {cols: []col{htxCol, {key: "plan", label: "Kế hoạch", kind: kText}, {key: "material", label: "Vật tư", kind: kText},
				{key: "unit", label: "Đơn vị", kind: kText}, {key: "issued", label: "Đã xuất cho kế hoạch", kind: kQty},
				{key: "used", label: "Đã dùng theo nhật ký", kind: kQty}}, load: loadConsumption},
		},
	},
	api.AdminDataSectionKeyServices: {
		module: shared.ModuleService, seasonal: true,
		tabs: []tabDef{{"all", "services", ""}, {"unpaid", "services", "unpaid"}, {"paid", "services", "paid"}},
		views: map[string]view{"services": {cols: []col{htxCol, {key: "code", label: "Phiếu", kind: kText},
			{key: "service", label: "Dịch vụ", kind: kText},
			{key: "recipient", label: "Thành viên HTX", kind: kText}, {key: "work_on", label: "Ngày làm", kind: kDate},
			{key: "amount", label: "Thành tiền (đ)", kind: kMoney}, {key: "payment", label: "Thanh toán", kind: kStatus}}, load: loadServices}},
	},
	api.AdminDataSectionKeyTasks: {
		module: shared.ModuleTask,
		tabs:   []tabDef{{"in_progress", "tasks", "in_progress"}, {"submitted", "tasks", "submitted"}, {"overdue", "tasks", "overdue"}, {"done", "tasks", "done"}},
		views: map[string]view{"tasks": {cols: []col{htxCol, {key: "title", label: "Việc", kind: kText},
			{key: "recipient", label: "Người nhận", kind: kText}, {key: "plan", label: "Kế hoạch", kind: kText},
			{key: "due_on", label: "Hạn", kind: kDate}, {key: "result", label: "Kết quả", kind: kText},
			{key: "status", label: "Trạng thái", kind: kStatus}}, load: loadTasks}},
	},
	api.AdminDataSectionKeyStaff: {
		module: shared.ModuleStaff, seasonal: true, htxTabs: true,
		tabs: []tabDef{{"all", "staff", ""}},
		views: map[string]view{"staff": {cols: []col{htxCol, {key: "full_name", label: "Tên", kind: kText},
			{key: "phone", label: "SĐT", kind: kMasked}, {key: "hamlet", label: "Ấp, xã", kind: kText},
			{key: "crop_area_ha", label: "Diện tích (ha)", kind: kQty}, {key: "crops", label: "Cây trồng, vật nuôi", kind: kText},
			{key: "debt", label: "Còn nợ (đ)", kind: kMoney},
			{key: "national_id", label: "CCCD", kind: kMasked, exportOnly: true}}, load: loadStaff}},
	},
}

func loadPlans(ctx context.Context, s *service, q query) ([]row, error) {
	return collect(ctx, s, "kế hoạch", `
SELECT p.id, p.htx_id, h.name, h.registration_no, p.crop_name, p.variety_name, p.area_ha::text, p.head_count, p.starts_on, p.ends_on,
       p.process_code, p.process_version, p.expected_yield::text, p.yield_unit, p.status,
       (SELECT count(*) FROM diary_step d WHERE d.htx_id = p.htx_id AND d.plan_id = p.id AND d.status = 'confirmed'),
       (SELECT count(*) FROM diary_step d WHERE d.htx_id = p.htx_id AND d.plan_id = p.id),
       EXISTS (SELECT 1 FROM diary_step d WHERE d.htx_id = p.htx_id AND d.plan_id = p.id AND d.status = 'pending' AND d.due_until < $4)
FROM plan p JOIN htx h ON h.id = p.htx_id
WHERE ($1::uuid IS NULL OR p.htx_id = $1) AND ($2::uuid IS NULL OR p.season_id = $2) AND ($3::uuid IS NULL OR p.crop_id = $3)
  AND ($5::uuid IS NULL OR p.livestock_id = $5)
ORDER BY h.name, p.starts_on, p.id`, []any{q.HtxID, q.seasonID(), q.CropID, q.today.AddDate(0, 0, -lateDays), q.LivestockID},
		func(rs pgx.Rows) (row, error) {
			var (
				r                     row
				name                  string
				crop, variety, area   string
				starts, ends          time.Time
				code, yield, unit, st string
				version               int
				done, total           int64
				late                  bool
				heads                 *int64
			)
			if err := rs.Scan(&r.id, &r.htxID, &name, &r.htxReg, &crop, &variety, &area, &heads, &starts, &ends, &code, &version,
				&yield, &unit, &st, &done, &total, &late); err != nil {
				return r, err
			}
			progress := "in_progress"
			switch {
			case st == "closed":
				progress = "closed"
			case done == 0:
				progress = "starting"
			case late:
				progress = "late"
			}
			r.tags = []string{progress}
			area, head := livestockAmount(&area, heads)
			r.cells = map[string]string{"crop": crop, "variety": variety, "area_ha": area, "head_count": head, "starts_on": ymd(&starts),
				"ends_on": ymd(&ends), "process": code + " · " + strconv.Itoa(version), "expected_yield": fmtQty(rat(yield)),
				"yield_unit": unit, "diary": itoa(done) + "/" + itoa(total), "progress": progress}
			withHtx(&r, name)
			return r, nil
		})
}

// livestockAmount trả ô diện tích và ô số con: kế hoạch, đợt xuất chuồng của vật nuôi có số con, không có diện tích.
// Đợt thu không ghi diện tích thì ô diện tích trống.
func livestockAmount(area *string, heads *int64) (string, string) {
	switch {
	case heads != nil:
		return "", itoa(*heads)
	case area == nil:
		return "", ""
	}
	return fmtQty(rat(*area)), ""
}

// withHtx ghi tên HTX vào ô htx_name.
func withHtx(r *row, name string) {
	if r.cells == nil {
		r.cells = map[string]string{}
	}
	r.cells["htx_name"] = name
}

func loadSteps(ctx context.Context, s *service, q query) ([]row, error) {
	return collect(ctx, s, "nhật ký", `
SELECT d.id, d.htx_id, h.name, h.registration_no, p.id, p.crop_name || ' · ' || p.variety_name, d.position, d.name, d.done_on,
       COALESCE(u.full_name, ''), d.photo_required, d.deviation, d.adjusted_after_close,
       (SELECT count(*) FROM diary_photo f WHERE f.htx_id = d.htx_id AND f.step_id = d.id)
FROM diary_step d JOIN plan p ON p.id = d.plan_id AND p.htx_id = d.htx_id JOIN htx h ON h.id = d.htx_id
LEFT JOIN "user" u ON u.id = d.confirmed_by
WHERE d.status = 'confirmed' AND ($1::uuid IS NULL OR d.htx_id = $1) AND ($2::uuid IS NULL OR p.season_id = $2)
  AND ($3::uuid IS NULL OR d.plan_id = $3) AND ($4::date IS NULL OR d.done_on >= $4) AND ($5::date IS NULL OR d.done_on <= $5)
  AND ($6::uuid IS NULL OR p.crop_id = $6) AND ($7::uuid IS NULL OR p.livestock_id = $7)
ORDER BY d.done_on DESC, h.name, d.position`, []any{q.HtxID, q.seasonID(), q.PlanID, q.From, q.To, q.CropID, q.LivestockID},
		func(rs pgx.Rows) (row, error) {
			var (
				r                        row
				name, plan, step, by     string
				planID                   uuid.UUID
				pos                      int
				done                     time.Time
				required, deviation, adj bool
				photos                   int64
			)
			if err := rs.Scan(&r.id, &r.htxID, &name, &r.htxReg, &planID, &plan, &pos, &step, &done, &by, &required, &deviation,
				&adj, &photos); err != nil {
				return r, err
			}
			check := "ok"
			if adj {
				r.tags, check = append(r.tags, "adjusted"), "adjusted"
			}
			if deviation {
				r.tags, check = append(r.tags, "deviation"), "deviation"
			}
			if required && photos == 0 {
				r.tags, check = append(r.tags, "missing_photo"), "missing_photo"
			}
			r.cells = map[string]string{"plan": plan, "step": strconv.Itoa(pos) + " · " + step, "done_on": ymd(&done),
				"confirmed_by": by, "photos": itoa(photos), "check": check, "plan_id": planID.String()}
			withHtx(&r, name)
			return r, nil
		})
}

func loadHarvests(ctx context.Context, s *service, q query) ([]row, error) {
	return collect(ctx, s, "đợt thu", `
SELECT b.id, b.htx_id, h.name, h.registration_no, p.id, p.crop_name || ' · ' || p.variety_name, b.harvested_on, b.area_ha::text,
       b.head_count, b.quantity::text, b.unit, b.moisture_pct::text, b.adjusted_after_close
FROM harvest_batch b JOIN plan p ON p.id = b.plan_id AND p.htx_id = b.htx_id JOIN htx h ON h.id = b.htx_id
WHERE b.deleted_at IS NULL AND ($1::uuid IS NULL OR b.htx_id = $1) AND ($2::uuid IS NULL OR p.season_id = $2)
  AND ($3::uuid IS NULL OR b.plan_id = $3) AND ($4::date IS NULL OR b.harvested_on >= $4) AND ($5::date IS NULL OR b.harvested_on <= $5)
  AND ($6::uuid IS NULL OR p.crop_id = $6) AND ($7::uuid IS NULL OR p.livestock_id = $7)
ORDER BY b.harvested_on DESC, h.name`, []any{q.HtxID, q.seasonID(), q.PlanID, q.From, q.To, q.CropID, q.LivestockID},
		func(rs pgx.Rows) (row, error) {
			var (
				r                row
				name, plan, unit string
				planID           uuid.UUID
				on               time.Time
				qty              string
				area, moisture   *string
				adj              bool
				heads            *int64
			)
			if err := rs.Scan(&r.id, &r.htxID, &name, &r.htxReg, &planID, &plan, &on, &area, &heads, &qty, &unit, &moisture, &adj); err != nil {
				return r, err
			}
			adjusted := ""
			if adj {
				adjusted = "adjusted"
				r.tags = []string{"adjusted"}
			}
			m := ""
			if moisture != nil {
				m = fmtQty(rat(*moisture))
			}
			areaCell, head := livestockAmount(area, heads)
			r.cells = map[string]string{"plan": plan, "harvested_on": ymd(&on), "area_ha": areaCell, "head_count": head, "quantity": fmtQty(rat(qty)),
				"unit": unit, "moisture_pct": m, "adjusted": adjusted, "plan_id": planID.String()}
			withHtx(&r, name)
			return r, nil
		})
}

func loadContracts(ctx context.Context, s *service, q query) ([]row, error) {
	return collect(ctx, s, "hợp đồng", `
SELECT c.id, c.htx_id, h.name, h.registration_no, c.code, c.buyer_name, c.product_name, c.qty::text, c.unit, c.amount, c.status,
       (c.seller_signed_at IS NOT NULL)::int + (c.buyer_signed_at IS NOT NULL)::int,
       EXISTS (SELECT 1 FROM htx_module hm WHERE hm.htx_id = c.htx_id AND hm.module = 'qr' AND hm.enabled),
       (SELECT sum(qr.scan_count) FROM qr_code qr WHERE qr.htx_id = c.htx_id AND qr.contract_id = c.id AND qr.revoked_at IS NULL)
FROM sales_contract c JOIN htx h ON h.id = c.htx_id
WHERE ($1::uuid IS NULL OR c.htx_id = $1)
  AND ($2::uuid IS NULL OR EXISTS (SELECT 1 FROM plan p WHERE p.id = c.plan_id AND p.htx_id = c.htx_id AND p.season_id = $2))
  AND ($3::date IS NULL OR (c.created_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date >= $3)
  AND ($4::date IS NULL OR (c.created_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date <= $4)
ORDER BY c.created_at DESC, c.code`, []any{q.HtxID, q.seasonID(), q.From, q.To},
		func(rs pgx.Rows) (row, error) {
			var (
				r                                   row
				name, code, buyer, product, qty, un string
				status                              string
				amount                              int64
				signed                              int
				qrOn                                bool
				scans                               *int64
			)
			if err := rs.Scan(&r.id, &r.htxID, &name, &r.htxReg, &code, &buyer, &product, &qty, &un, &amount, &status, &signed,
				&qrOn, &scans); err != nil {
				return r, err
			}
			qr := "none"
			switch {
			case !qrOn:
				qr = "module_off"
			case scans != nil:
				qr = itoa(*scans)
			}
			r.tags = []string{status}
			r.cells = map[string]string{"code": code, "buyer": buyer, "product": product, "qty": fmtQty(rat(qty)), "unit": un,
				"amount": itoa(amount), "signed": strconv.Itoa(signed) + "/2", "qr": qr, "status": status}
			withHtx(&r, name)
			return r, nil
		})
}

func loadStock(ctx context.Context, s *service, q query) ([]row, error) {
	return collect(ctx, s, "tồn kho", `
SELECT m.material_id, m.htx_id, h.name, h.registration_no, mt.name, mt.material_group, mt.unit, sum(m.qty)::text,
       COALESCE(sum(m.qty) FILTER (WHERE m.kind = 'receipt' AND `+inSeason("m.htx_id", "m.moved_on", "$2")+`), 0)::text,
       COALESCE(-sum(m.qty) FILTER (WHERE m.kind = 'issue' AND `+inSeason("m.htx_id", "m.moved_on", "$2")+`), 0)::text,
       COALESCE(o.min_qty, mt.min_stock)::text
FROM stock_movement m JOIN material mt ON mt.id = m.material_id JOIN htx h ON h.id = m.htx_id
LEFT JOIN stock_min_override o ON o.htx_id = m.htx_id AND o.material_id = m.material_id
WHERE ($1::uuid IS NULL OR m.htx_id = $1) AND ($3::text IS NULL OR mt.material_group = $3)
GROUP BY m.material_id, m.htx_id, h.name, h.registration_no, mt.name, mt.material_group, mt.unit, o.min_qty, mt.min_stock
ORDER BY h.name, mt.name`, []any{q.HtxID, q.seasonID(), q.Group},
		func(rs pgx.Rows) (row, error) {
			var (
				r                           row
				name, material, group, unit string
				onHand, received, issued    string
				minimum                     *string
			)
			if err := rs.Scan(&r.id, &r.htxID, &name, &r.htxReg, &material, &group, &unit, &onHand, &received, &issued, &minimum); err != nil {
				return r, err
			}
			stock := rat(onHand)
			alert := "ok"
			switch {
			case stock.Sign() <= 0:
				alert = "out"
			case minimum != nil && stock.Cmp(rat(*minimum)) <= 0:
				alert = "low"
			}
			r.tags = []string{alert}
			r.cells = map[string]string{"material": material, "group": group, "on_hand": fmtQty(stock), "unit": unit,
				"received": fmtQty(rat(received)), "issued": fmtQty(rat(issued)), "alert": alert}
			withHtx(&r, name)
			return r, nil
		})
}

func loadReceipts(ctx context.Context, s *service, q query) ([]row, error) {
	return collect(ctx, s, "phiếu nhập", `
SELECT r.id, r.htx_id, h.name, h.registration_no, r.code, r.received_on, r.source, COALESCE(r.supplier_name, ''), r.total,
       r.cancelled_at IS NOT NULL
FROM stock_receipt r JOIN htx h ON h.id = r.htx_id
WHERE ($1::uuid IS NULL OR r.htx_id = $1) AND `+inSeason("r.htx_id", "r.received_on", "$2")+`
ORDER BY r.received_on DESC, r.code DESC`, []any{q.HtxID, q.seasonID()},
		func(rs pgx.Rows) (row, error) {
			var (
				r                        row
				name, code, source, supp string
				on                       time.Time
				total                    int64
				cancelled                bool
			)
			if err := rs.Scan(&r.id, &r.htxID, &name, &r.htxReg, &code, &on, &source, &supp, &total, &cancelled); err != nil {
				return r, err
			}
			r.cells = map[string]string{"code": code, "received_on": ymd(&on), "source": source, "supplier": supp,
				"total": itoa(total), "status": status(cancelled)}
			withHtx(&r, name)
			return r, nil
		})
}

func status(cancelled bool) string {
	if cancelled {
		return "cancelled"
	}
	return "active"
}

func loadIssues(ctx context.Context, s *service, q query) ([]row, error) {
	return collect(ctx, s, "phiếu xuất", `
SELECT i.id, i.htx_id, h.name, h.registration_no, i.code, i.issued_on, i.purpose,
       CASE WHEN i.purpose = 'plan' THEN COALESCE(i.plan_name, '') ELSE i.staff_name END,
       COALESCE(i.total, (SELECT COALESCE(sum(l.amount), 0) FROM stock_issue_line l WHERE l.htx_id = i.htx_id AND l.issue_id = i.id)),
       i.cancelled_at IS NOT NULL
FROM stock_issue i JOIN htx h ON h.id = i.htx_id
WHERE ($1::uuid IS NULL OR i.htx_id = $1) AND `+inSeason("i.htx_id", "i.issued_on", "$2")+`
ORDER BY i.issued_on DESC, i.code DESC`, []any{q.HtxID, q.seasonID()},
		func(rs pgx.Rows) (row, error) {
			var (
				r                           row
				name, code, purpose, target string
				on                          time.Time
				total                       int64
				cancelled                   bool
			)
			if err := rs.Scan(&r.id, &r.htxID, &name, &r.htxReg, &code, &on, &purpose, &target, &total, &cancelled); err != nil {
				return r, err
			}
			r.cells = map[string]string{"code": code, "issued_on": ymd(&on), "purpose": purpose, "target": target,
				"total": itoa(total), "status": status(cancelled)}
			withHtx(&r, name)
			return r, nil
		})
}

func loadConsumption(ctx context.Context, s *service, q query) ([]row, error) {
	return collect(ctx, s, "tiêu thụ theo kế hoạch", `
WITH issued AS (
  SELECT i.htx_id, i.plan_id, l.material_id, max(l.material_name) AS name, max(l.unit) AS unit, sum(l.qty) AS qty
  FROM stock_issue i JOIN stock_issue_line l ON l.htx_id = i.htx_id AND l.issue_id = i.id
  WHERE i.purpose = 'plan' AND i.cancelled_at IS NULL GROUP BY i.htx_id, i.plan_id, l.material_id
), used AS (
  SELECT d.htx_id, d.plan_id, m.material_id, max(m.material_name) AS name, max(m.unit) AS unit, sum(m.qty) AS qty
  FROM diary_step d JOIN diary_material m ON m.htx_id = d.htx_id AND m.step_id = d.id
  WHERE d.status = 'confirmed' GROUP BY d.htx_id, d.plan_id, m.material_id
), pm AS (
  SELECT COALESCE(a.htx_id, b.htx_id) AS htx_id, COALESCE(a.plan_id, b.plan_id) AS plan_id,
         COALESCE(a.material_id, b.material_id) AS material_id, COALESCE(a.name, b.name) AS name,
         COALESCE(a.unit, b.unit) AS unit, COALESCE(a.qty, 0) AS issued, COALESCE(b.qty, 0) AS used
  FROM issued a FULL JOIN used b ON a.htx_id = b.htx_id AND a.plan_id = b.plan_id AND a.material_id = b.material_id
)
SELECT p.id, p.htx_id, h.name, h.registration_no, p.crop_name || ' · ' || p.variety_name, pm.name, pm.unit,
       pm.issued::text, pm.used::text
FROM pm JOIN plan p ON p.id = pm.plan_id AND p.htx_id = pm.htx_id JOIN htx h ON h.id = p.htx_id
JOIN material mt ON mt.id = pm.material_id
WHERE ($1::uuid IS NULL OR p.htx_id = $1) AND ($2::uuid IS NULL OR p.season_id = $2) AND ($3::text IS NULL OR mt.material_group = $3)
ORDER BY h.name, p.starts_on, p.id, pm.name`, []any{q.HtxID, q.seasonID(), q.Group},
		func(rs pgx.Rows) (row, error) {
			var (
				r                                   row
				name, plan, material, unit, iss, us string
			)
			if err := rs.Scan(&r.id, &r.htxID, &name, &r.htxReg, &plan, &material, &unit, &iss, &us); err != nil {
				return r, err
			}
			r.cells = map[string]string{"plan": plan, "material": material, "unit": unit, "issued": fmtQty(rat(iss)), "used": fmtQty(rat(us))}
			withHtx(&r, name)
			return r, nil
		})
}

// serviceKindNames là tên loại dịch vụ như trên app (vi.service.kind trong packages/shared/src/i18n/vi.ts, sửa thì sửa cả hai); phiếu thuê máy không chọn loại máy thì không có tên nào khác để hiện.
var serviceKindNames = map[string]string{
	"material": "Bán vật tư", "plow": "Thuê máy cày", "pump": "Thuê máy bơm", "harvest": "Gặt lúa", "custom": "Loại tự tạo",
}

func loadServices(ctx context.Context, s *service, q query) ([]row, error) {
	return collect(ctx, s, "phiếu dịch vụ", `
SELECT t.id, t.htx_id, h.name, h.registration_no, t.code,
       COALESCE(t.custom_name, t.material_name, t.machine_type_name, ''), t.kind, t.recipient_name, t.work_on, t.amount, t.payment,
       (SELECT COALESCE(sum(p.amount), 0) FROM service_payment p WHERE p.htx_id = t.htx_id AND p.service_id = t.id),
       t.cancelled_at IS NOT NULL
FROM service_ticket t JOIN htx h ON h.id = t.htx_id
WHERE ($1::uuid IS NULL OR t.htx_id = $1) AND `+inSeason("t.htx_id", "t.work_on", "$2")+`
  AND ($3::date IS NULL OR t.work_on >= $3) AND ($4::date IS NULL OR t.work_on <= $4)
ORDER BY t.work_on DESC, t.code DESC`, []any{q.HtxID, q.seasonID(), q.From, q.To},
		func(rs pgx.Rows) (row, error) {
			var (
				r                                         row
				name, code, svc, kind, recipient, payment string
				on                                        time.Time
				amount, paid                              int64
				cancelled                                 bool
			)
			if err := rs.Scan(&r.id, &r.htxID, &name, &r.htxReg, &code, &svc, &kind, &recipient, &on, &amount, &payment, &paid,
				&cancelled); err != nil {
				return r, err
			}
			pay := "unpaid"
			switch {
			case cancelled:
				pay = "cancelled"
			case payment == "paid" || paid >= amount:
				pay = "paid"
			}
			r.tags = []string{pay}
			if svc == "" {
				svc = serviceKindNames[kind]
			}
			r.cells = map[string]string{"code": code, "service": svc, "recipient": recipient, "work_on": ymd(&on),
				"amount": itoa(amount), "payment": pay}
			withHtx(&r, name)
			return r, nil
		})
}

func loadTasks(ctx context.Context, s *service, q query) ([]row, error) {
	return collect(ctx, s, "công việc", `
SELECT t.id, t.htx_id, h.name, h.registration_no, t.title, t.recipient_name,
       COALESCE((SELECT p.crop_name || ' · ' || p.variety_name FROM plan p WHERE p.id = t.plan_id AND p.htx_id = t.htx_id), ''),
       t.due_on, COALESCE(t.result_value, ''), t.status
FROM task t JOIN htx h ON h.id = t.htx_id
WHERE ($1::uuid IS NULL OR t.htx_id = $1) AND ($2::uuid IS NULL OR t.plan_id = $2)
  AND ($3::uuid IS NULL OR EXISTS (SELECT 1 FROM plan p WHERE p.id = t.plan_id AND p.htx_id = t.htx_id AND p.season_id = $3))
ORDER BY t.due_on, h.name, t.title`, []any{q.HtxID, q.PlanID, q.SeasonID},
		func(rs pgx.Rows) (row, error) {
			var (
				r                                    row
				name, title, recipient, plan, result string
				st                                   string
				due                                  time.Time
			)
			if err := rs.Scan(&r.id, &r.htxID, &name, &r.htxReg, &title, &recipient, &plan, &due, &result, &st); err != nil {
				return r, err
			}
			switch st {
			case "new", "received", "in_progress":
				if due.Before(q.today) {
					r.tags = []string{"overdue"}
				} else {
					r.tags = []string{"in_progress"}
				}
			case "submitted":
				r.tags = []string{"submitted"}
			case "approved":
				r.tags = []string{"done"}
			}
			r.cells = map[string]string{"title": title, "recipient": recipient, "plan": plan, "due_on": ymd(&due),
				"result": result, "status": st}
			withHtx(&r, name)
			return r, nil
		})
}

func loadStaff(ctx context.Context, s *service, q query) ([]row, error) {
	return collect(ctx, s, "Thành viên HTX", `
WITH crops AS (
  SELECT m.htx_id, m.staff_id, p.crop_id, p.livestock_id, p.crop_name
  FROM plan p JOIN plan_member m ON m.plan_id = p.id AND m.htx_id = p.htx_id
  WHERE ($2::uuid IS NULL OR p.season_id = $2)
)
SELECT sp.id, sp.htx_id, h.name, h.registration_no, sp.full_name, COALESCE(sp.phone, ''), COALESCE(sp.hamlet, ''),
       sp.crop_area_ha::text, COALESCE(sp.national_id, ''),
       COALESCE((SELECT string_agg(DISTINCT c.crop_name, ', ') FROM crops c WHERE c.htx_id = sp.htx_id AND c.staff_id = sp.id), ''),
       (SELECT COALESCE(sum(GREATEST(i.total - (SELECT COALESCE(sum(dp.amount), 0) FROM debt_payment dp
                 WHERE dp.htx_id = i.htx_id AND dp.issue_id = i.id), 0)), 0)
        FROM stock_issue i WHERE i.htx_id = sp.htx_id AND i.staff_id = sp.id AND i.purpose = 'sale' AND i.payment = 'debt'
          AND i.cancelled_at IS NULL)
     + (SELECT COALESCE(sum(GREATEST(t.amount - (SELECT COALESCE(sum(sp2.amount), 0) FROM service_payment sp2
                 WHERE sp2.htx_id = t.htx_id AND sp2.service_id = t.id), 0)), 0)
        FROM service_ticket t WHERE t.htx_id = sp.htx_id AND t.staff_id = sp.id AND t.payment = 'debt' AND t.issue_id IS NULL
          AND t.cancelled_at IS NULL)
FROM staff_profile sp JOIN htx h ON h.id = sp.htx_id
WHERE ($1::uuid IS NULL OR sp.htx_id = $1)
  AND ($3::uuid IS NULL OR EXISTS (SELECT 1 FROM crops c WHERE c.htx_id = sp.htx_id AND c.staff_id = sp.id AND c.crop_id = $3))
  AND ($4::uuid IS NULL OR EXISTS (SELECT 1 FROM crops c WHERE c.htx_id = sp.htx_id AND c.staff_id = sp.id AND c.livestock_id = $4))
ORDER BY h.name, sp.full_name`, []any{q.HtxID, q.seasonID(), q.CropID, q.LivestockID},
		func(rs pgx.Rows) (row, error) {
			var (
				r                                     row
				name, full, phone, hamlet, nid, crops string
				area                                  *string
				debt                                  int64
			)
			if err := rs.Scan(&r.id, &r.htxID, &name, &r.htxReg, &full, &phone, &hamlet, &area, &nid, &crops, &debt); err != nil {
				return r, err
			}
			r.tags = []string{"htx:" + r.htxID.String()}
			if debt > 0 {
				r.tags = append(r.tags, "debt")
			}
			a := ""
			if area != nil {
				a = fmtQty(rat(*area))
			}
			r.cells = map[string]string{"full_name": full, "phone": pii.MaskPhone(phone), "hamlet": hamlet, "crop_area_ha": a,
				"crops": crops, "debt": itoa(debt), "national_id": pii.MaskCitizenID(nid)}
			withHtx(&r, name)
			return r, nil
		})
}
