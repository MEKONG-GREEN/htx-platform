package qr

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

// Service là nghiệp vụ QR. htxID đã qua access.Guard (module qr); Trace không cần đăng nhập.
type Service interface {
	List(ctx context.Context, htxID uuid.UUID, q *string) (api.QrContractList, error)
	Create(ctx context.Context, htxID, actor, contractID uuid.UUID) (api.QrLabel, error)
	Label(ctx context.Context, htxID, contractID uuid.UUID) (api.QrLabel, error)
	Trace(ctx context.Context, code string) (api.PublicTrace, error)
	// ActiveContracts cho module hợp đồng: hợp đồng nào đã có mã đang hiệu lực.
	ActiveContracts(ctx context.Context, htxID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]bool, error)
}

type service struct {
	pool      *pgxpool.Pool
	contracts Contracts
	plans     Plans
	htx       Htx
	store     Storage
	web       string
	now       func() time.Time
}

var _ Service = (*service)(nil)

const photoTTL = time.Hour

type active struct {
	id        uuid.UUID
	code      string
	scans     int64
	createdAt time.Time
}

func (s *service) activeCodes(ctx context.Context, htxID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]active, error) {
	rows, err := s.pool.Query(ctx, `
SELECT contract_id, id, code, scan_count, created_at FROM qr_code WHERE htx_id = $1 AND contract_id = ANY($2) AND revoked_at IS NULL`, htxID, ids)
	if err != nil {
		return nil, fmt.Errorf("qr: đọc mã: %w", err)
	}
	defer rows.Close()
	out := map[uuid.UUID]active{}
	for rows.Next() {
		var (
			cid uuid.UUID
			a   active
		)
		if err := rows.Scan(&cid, &a.id, &a.code, &a.scans, &a.createdAt); err != nil {
			return nil, fmt.Errorf("qr: đọc mã: %w", err)
		}
		out[cid] = a
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("qr: đọc mã: %w", err)
	}
	return out, nil
}

func (s *service) ActiveContracts(ctx context.Context, htxID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	codes, err := s.activeCodes(ctx, htxID, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]bool, len(codes))
	for id := range codes {
		out[id] = true
	}
	return out, nil
}

func signed(st api.ContractStatus) bool {
	return st == api.ContractStatusSigned || st == api.ContractStatusCompleted
}

// List: DSLoQR (FN-22 B1).
func (s *service) List(ctx context.Context, htxID uuid.UUID, q *string) (api.QrContractList, error) {
	out := api.QrContractList{Items: []api.QrContract{}}
	list, err := s.contracts.ContractsForQr(ctx, htxID, q)
	if err != nil {
		return out, err
	}
	ids := make([]uuid.UUID, 0, len(list))
	for _, c := range list {
		ids = append(ids, c.Id)
	}
	codes, err := s.activeCodes(ctx, htxID, ids)
	if err != nil {
		return out, err
	}
	for _, c := range list {
		item := api.QrContract{ContractId: c.Id, ContractCode: c.Code, ContractStatus: c.Status, BuyerName: c.BuyerName,
			DistributorName: c.DistributorName, ProductName: c.ProductName, Qty: c.Qty, Unit: c.Unit, Signed: signed(c.Status)}
		if a, ok := codes[c.Id]; ok {
			code, at := a.code, a.createdAt
			item.QrCode, item.QrCreatedAt = &code, &at
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// Initials lấy chữ đầu tên HTX, bỏ chữ "HTX"/"Hợp tác xã" đứng đầu và dấu tiếng Việt (G6-12: HTX-CT-HD0045).
func Initials(name string) string {
	words := strings.Fields(name)
	if len(words) > 0 && strings.EqualFold(words[0], "HTX") {
		words = words[1:]
	} else if len(words) >= 3 && strings.EqualFold(strings.Join(words[:3], " "), "Hợp tác xã") {
		words = words[3:]
	}
	var b strings.Builder
	for _, w := range words {
		c := fold([]rune(w)[0])
		if c > unicode.MaxASCII || (!unicode.IsLetter(c) && !unicode.IsDigit(c)) {
			continue
		}
		b.WriteRune(unicode.ToUpper(c))
		if b.Len() >= 6 {
			break
		}
	}
	if b.Len() == 0 {
		return "X"
	}
	return b.String()
}

// vietBase là chữ cái gốc của các nguyên âm có dấu và chữ đ.
var vietBase = func() map[rune]rune {
	m := map[rune]rune{'đ': 'd', 'Đ': 'D'}
	for base, group := range map[rune]string{
		'a': "àáảãạăằắẳẵặâầấẩẫậ", 'e': "èéẻẽẹêềếểễệ", 'i': "ìíỉĩị", 'o': "òóỏõọôồốổỗộơờớởỡợ", 'u': "ùúủũụưừứửữự", 'y': "ỳýỷỹỵ",
	} {
		for _, r := range group {
			m[r] = base
			m[unicode.ToUpper(r)] = unicode.ToUpper(base)
		}
	}
	return m
}()

func fold(r rune) rune {
	if b, ok := vietBase[r]; ok {
		return b
	}
	return r
}

// Create: "Tạo QR" / "Tạo lại QR" (B2). Chỉ hợp đồng đã ký đủ 2 bên (AC-01); mã cũ hết hiệu lực ngay (BR-01).
func (s *service) Create(ctx context.Context, htxID, actor, contractID uuid.UUID) (api.QrLabel, error) {
	c, err := s.contracts.Contract(ctx, htxID, contractID)
	if err != nil {
		return api.QrLabel{}, err
	}
	if !signed(c.Status) {
		return api.QrLabel{}, apperr.New(shared.CodeContractNotSigned)
	}
	profile, err := s.htx.Profile(ctx, htxID, false)
	if err != nil {
		return api.QrLabel{}, err
	}
	base := "HTX-" + Initials(profile.Name) + "-" + strings.ReplaceAll(c.Code, "-", "")
	now := s.now()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return api.QrLabel{}, fmt.Errorf("qr: mở transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('qr'), hashtext($1::text))`, base); err != nil {
		return api.QrLabel{}, fmt.Errorf("qr: khóa: %w", err)
	}
	var old *string
	if err := tx.QueryRow(ctx, `
UPDATE qr_code SET revoked_at = $3 WHERE htx_id = $1 AND contract_id = $2 AND revoked_at IS NULL RETURNING code`, htxID, contractID, now).
		Scan(&old); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return api.QrLabel{}, fmt.Errorf("qr: thu hồi mã cũ: %w", err)
	}
	code, err := freeCode(ctx, tx, base)
	if err != nil {
		return api.QrLabel{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return api.QrLabel{}, fmt.Errorf("qr: sinh id: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO qr_code (id, htx_id, contract_id, code, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6)`,
		id, htxID, contractID, code, actor, now); err != nil {
		return api.QrLabel{}, fmt.Errorf("qr: lưu mã: %w", err)
	}
	before, _ := json.Marshal(map[string]*string{"code": old})
	after, _ := json.Marshal(map[string]string{"code": code})
	if _, err := tx.Exec(ctx, `
INSERT INTO audit_log (htx_id, user_id, action, entity, entity_id, before, after, created_at)
VALUES ($1, $2, 'qr.create', 'sales_contract', $3, $4, $5, $6)`, htxID, actor, contractID.String(), before, after, now); err != nil {
		return api.QrLabel{}, fmt.Errorf("qr: ghi audit_log: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return api.QrLabel{}, fmt.Errorf("qr: commit: %w", err)
	}
	return s.Label(ctx, htxID, contractID)
}

// codeAlphabet là Crockford base32: chữ hoa, bỏ I, L, O, U để in tem và đọc lại không nhầm.
const codeAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// suffixLen ký tự × 5 bit = 65 bit ngẫu nhiên: mã công khai không dò được từ số hợp đồng tăng dần.
const suffixLen = 13

// maxCodeTries: trùng 65 bit ngẫu nhiên gần như không xảy ra; vài lần thử là đủ.
const maxCodeTries = 5

// randomSuffix sinh phần ngẫu nhiên của mã QR từ crypto/rand (256 chia hết cho 32 nên mỗi ký tự phân bố đều).
func randomSuffix() (string, error) {
	b := make([]byte, suffixLen)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("qr: sinh mã ngẫu nhiên: %w", err)
	}
	for i := range b {
		b[i] = codeAlphabet[b[i]&31]
	}
	return string(b), nil
}

// freeCode trả mã chưa dùng: phần đọc được + "-" + phần ngẫu nhiên (HTX-AB-HD20260001-7K3Q9X2M4PZRT).
func freeCode(ctx context.Context, tx pgx.Tx, base string) (string, error) {
	for range maxCodeTries {
		suffix, err := randomSuffix()
		if err != nil {
			return "", err
		}
		code := base + "-" + suffix
		var taken bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM qr_code WHERE code = $1)`, code).Scan(&taken); err != nil {
			return "", fmt.Errorf("qr: kiểm mã: %w", err)
		}
		if !taken {
			return code, nil
		}
	}
	return "", errors.New("qr: không sinh được mã chưa dùng")
}

// origin là nguồn gốc in trên tem và trang công khai: kế hoạch, vùng trồng, thu hoạch. Kế hoạch vật nuôi: planName là
// tên vật nuôi và giống, headCount là số con, from/to là ngày xuất chuồng.
type origin struct {
	kind                  api.PlanKind
	headCount             *int
	planName, processCode string
	seasonKind            api.SeasonKind
	seasonYear            int
	areaHa                string
	address               *string
	lat, lng              *string
	from, to              *openapi_types.Date
	htxName, registration string
}

func (s *service) origin(ctx context.Context, htxID, planID uuid.UUID) (origin, error) {
	var o origin
	p, err := s.plans.SalesPlan(ctx, htxID, planID)
	if err != nil {
		return o, err
	}
	profile, err := s.htx.Profile(ctx, htxID, false)
	if err != nil {
		return o, err
	}
	o.planName, o.processCode, o.seasonKind, o.seasonYear, o.areaHa = p.CropName+" "+p.VarietyName, p.ProcessCode, p.SeasonKind, p.SeasonYear, p.AreaHa
	o.kind, o.headCount = p.Kind, p.HeadCount
	o.htxName, o.registration = profile.Name, profile.RegistrationNo
	if profile.Address != "" {
		a := profile.Address
		o.address = &a
	}
	if p.FirstHarvest != nil {
		d := openapi_types.Date{Time: *p.FirstHarvest}
		o.from = &d
	}
	if p.LastHarvest != nil {
		d := openapi_types.Date{Time: *p.LastHarvest}
		o.to = &d
	}
	// GPS vùng trồng: trụ sở HTX (hệ thống không quản lý thửa, đổi 09/12).
	o.lat, o.lng = profile.HqLat, profile.HqLng
	return o, nil
}

// Label: TemQR (B3).
func (s *service) Label(ctx context.Context, htxID, contractID uuid.UUID) (api.QrLabel, error) {
	c, err := s.contracts.Contract(ctx, htxID, contractID)
	if err != nil {
		return api.QrLabel{}, err
	}
	codes, err := s.activeCodes(ctx, htxID, []uuid.UUID{contractID})
	if err != nil {
		return api.QrLabel{}, err
	}
	a, ok := codes[contractID]
	if !ok {
		return api.QrLabel{}, apperr.New(shared.CodeNotFound)
	}
	o, err := s.origin(ctx, htxID, c.PlanId)
	if err != nil {
		return api.QrLabel{}, err
	}
	return api.QrLabel{Code: a.code, CreatedAt: a.createdAt, ScanCount: int(a.scans), Url: s.web + "/t/" + a.code,
		ContractId: c.Id, ContractCode: c.Code, ProductName: c.ProductName, Qty: c.Qty, Unit: c.Unit, BuyerName: c.BuyerName,
		DistributorName: c.DistributorName, PlanName: o.planName, ProcessCode: o.processCode, SeasonKind: o.seasonKind, SeasonYear: o.seasonYear,
		HarvestFrom: o.from, HarvestTo: o.to, HtxName: o.htxName, RegistrationNo: o.registration, Address: o.address, AreaHa: o.areaHa,
		Lat: o.lat, Lng: o.lng, Kind: o.kind, HeadCount: o.headCount}, nil
}

// Trace: TruyXuatCongKhai. Mỗi lần gọi đếm một lượt quét (BR-03). Mã đã bị thay hoặc hợp đồng đã hủy: QR_EXPIRED.
func (s *service) Trace(ctx context.Context, code string) (api.PublicTrace, error) {
	if code == "" || len(code) > 64 {
		return api.PublicTrace{}, apperr.New(shared.CodeNotFound)
	}
	var (
		htxID, contractID uuid.UUID
		revoked           *time.Time
	)
	err := s.pool.QueryRow(ctx, `SELECT htx_id, contract_id, revoked_at FROM qr_code WHERE code = $1`, code).Scan(&htxID, &contractID, &revoked)
	if errors.Is(err, pgx.ErrNoRows) {
		return api.PublicTrace{}, apperr.New(shared.CodeNotFound)
	}
	if err != nil {
		return api.PublicTrace{}, fmt.Errorf("qr: đọc mã: %w", err)
	}
	if revoked != nil {
		return api.PublicTrace{}, apperr.New(shared.CodeQrExpired)
	}
	c, err := s.contracts.Contract(ctx, htxID, contractID)
	if err != nil {
		return api.PublicTrace{}, err
	}
	if !signed(c.Status) {
		return api.PublicTrace{}, apperr.New(shared.CodeQrExpired)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE qr_code SET scan_count = scan_count + 1 WHERE htx_id = $1 AND code = $2`, htxID, code); err != nil {
		return api.PublicTrace{}, fmt.Errorf("qr: đếm lượt quét: %w", err)
	}
	o, err := s.origin(ctx, htxID, c.PlanId)
	if err != nil {
		return api.PublicTrace{}, err
	}
	steps, err := s.plans.TraceDiary(ctx, htxID, c.PlanId)
	if err != nil {
		return api.PublicTrace{}, err
	}
	reg := o.registration
	out := api.PublicTrace{Code: code, ProductName: c.ProductName, HtxName: o.htxName, RegistrationNo: &reg, Address: o.address,
		AreaHa: o.areaHa, Lat: o.lat, Lng: o.lng, PlanName: o.planName, SeasonKind: o.seasonKind, SeasonYear: o.seasonYear,
		BuyerName: c.BuyerName, DistributorName: c.DistributorName, HarvestFrom: o.from, HarvestTo: o.to, Steps: make([]api.TraceStep, 0, len(steps)),
		Kind: o.kind, HeadCount: o.headCount}
	for _, st := range steps {
		t := api.TraceStep{Name: st.Name, DoneOn: openapi_types.Date{Time: st.DoneOn}, Materials: st.Materials, Note: st.Note, Photos: []string{}}
		if t.Materials == nil {
			t.Materials = []string{}
		}
		if s.store != nil {
			for _, k := range st.PhotoKeys {
				u, err := s.store.PresignGet(ctx, k, photoTTL)
				if err != nil {
					return api.PublicTrace{}, apperr.New(shared.CodePhotoStorageUnavailable).Wrap(err)
				}
				t.Photos = append(t.Photos, u)
			}
		}
		out.Steps = append(out.Steps, t)
	}
	return out, nil
}
