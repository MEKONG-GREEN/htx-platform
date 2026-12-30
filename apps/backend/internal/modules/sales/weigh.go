package sales

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/doccode"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// FN-23 B4, B5: phiếu cân & lô CT-PCK (các phiếu thu gom cùng điểm tập kết, G6-15), cuộn mẫu, duyệt lô.

const (
	maxBatchPhotos = 5
	urlTTL         = 15 * time.Minute
)

// PhotoKind là loại ảnh của phiếu cân: ảnh cuộn mẫu hoặc ảnh hiện trường khi duyệt.
type PhotoKind string

const (
	PhotoSample PhotoKind = "sample"
	PhotoBatch  PhotoKind = "batch"
)

// SamplePassed: cuộn đạt chuẩn khi khối lượng trong khoảng cuộn chuẩn và bó chặt = Có (BR-01; AC-02: 14,6 kg với 15–25 kg là
// Không chuẩn).
func SamplePassed(weightKg, minKg, maxKg string, tight bool) bool {
	w := rat(weightKg)
	return tight && w.Cmp(rat(minKg)) >= 0 && w.Cmp(rat(maxKg)) <= 0
}

// suggestRolls gợi ý n số cuộn ngẫu nhiên, không trùng, từ 1 tới total (G6-16).
func suggestRolls(n, total int) ([]int32, error) {
	pool := make([]int32, total)
	for i := range pool {
		pool[i] = int32(i + 1)
	}
	for i := 0; i < n; i++ {
		j, err := rand.Int(rand.Reader, big.NewInt(int64(total-i)))
		if err != nil {
			return nil, fmt.Errorf("sales: gợi ý cuộn: %w", err)
		}
		k := i + int(j.Int64())
		pool[i], pool[k] = pool[k], pool[i]
	}
	return pool[:n], nil
}

// WeighCandidates: phiếu đã xong bước Gom cuộn, đang Chờ cân, chưa thuộc lô Nháp/Chờ duyệt/Đạt nào (G6-15).
func (s *service) WeighCandidates(ctx context.Context, htxID uuid.UUID) (api.CollectionList, error) {
	rows, err := s.repo.pool.Query(ctx, ticketCols+`
WHERE t.htx_id = $1 AND t.status = 'waiting_weigh'
  AND EXISTS (SELECT 1 FROM collection_step st WHERE st.htx_id = t.htx_id AND st.ticket_id = t.id AND st.step_no = 4)
  AND NOT EXISTS (SELECT 1 FROM weigh_batch_ticket bt JOIN weigh_batch wb ON wb.id = bt.batch_id
                  WHERE bt.htx_id = t.htx_id AND bt.ticket_id = t.id AND wb.status IN ('draft', 'waiting_review', 'passed'))
ORDER BY t.appointment_on, t.code`, htxID)
	if err != nil {
		return api.CollectionList{}, fmt.Errorf("sales: đọc phiếu chờ cân: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.CollectionTicket, error) { return scanTicket(row) })
	if err != nil {
		return api.CollectionList{}, fmt.Errorf("sales: đọc phiếu chờ cân: %w", err)
	}
	items, err := s.fillTickets(ctx, htxID, list)
	if err != nil {
		return api.CollectionList{}, err
	}
	n := len(items)
	return api.CollectionList{Items: items, Page: 1, PageSize: n, Total: n,
		Counts: api.CollectionCounts{All: n, WaitingWeigh: n}}, nil
}

// CreateBatch: "Lập phiếu cân" (B4). Thông số rơm hiệu lực ngày lập (BR-05) được chụp lại trên lô.
func (s *service) CreateBatch(ctx context.Context, htxID uuid.UUID, actor Actor, in api.WeighBatchInput) (api.WeighBatch, error) {
	var fe httpx.FieldErrors
	point := httpx.CleanText(in.CollectionPoint)
	switch {
	case point == "":
		fe.Add("collectionPoint", "Nhập điểm tập kết")
	case len([]rune(point)) > 200:
		fe.Add("collectionPoint", "Điểm tập kết tối đa 200 ký tự")
	}
	if len(in.TicketIds) == 0 {
		fe.Add("ticketIds", "Chọn phiếu thu gom")
	}
	if in.Id == uuid.Nil {
		fe.Add("id", "Thiếu id phiếu cân")
	}
	today := vnToday(s.now())
	param, err := s.strawSetup(ctx, today)
	if err != nil {
		return api.WeighBatch{}, err
	}
	if param == nil || param.MinSamples == nil {
		fe.Add("ticketIds", "Chưa có thông số kiểm mẫu rơm (FN-04), liên hệ Admin")
	}
	if err := fe.Err(); err != nil {
		return api.WeighBatch{}, err
	}
	cands, err := s.WeighCandidates(ctx, htxID)
	if err != nil {
		return api.WeighBatch{}, err
	}
	ok := map[uuid.UUID]int{}
	for _, c := range cands.Items {
		ok[c.Id] = c.ExpectedRolls
	}
	total := 0
	seen := map[uuid.UUID]bool{}
	for _, id := range in.TicketIds {
		rolls, found := ok[id]
		if !found || seen[id] {
			return api.WeighBatch{}, httpx.InvalidField("ticketIds", "Chỉ chọn phiếu đã gom cuộn về điểm tập kết, đang chờ cân")
		}
		seen[id] = true
		total += rolls
	}
	minSamples := min(*param.MinSamples, total)
	suggested, err := suggestRolls(minSamples, total)
	if err != nil {
		return api.WeighBatch{}, err
	}
	now := s.now()
	err = s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM weigh_batch WHERE htx_id = $1 AND id = $2)`, htxID, in.Id).Scan(&exists); err != nil {
			return fmt.Errorf("sales: kiểm id phiếu cân: %w", err)
		}
		if exists {
			return apperr.New(shared.CodeConflict)
		}
		// Kiểm lại trong khóa: phiếu chưa bị lô khác lấy.
		var taken bool
		if err := tx.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM weigh_batch_ticket bt JOIN weigh_batch wb ON wb.id = bt.batch_id
               WHERE bt.htx_id = $1 AND bt.ticket_id = ANY($2) AND wb.status IN ('draft', 'waiting_review', 'passed'))`,
			htxID, in.TicketIds).Scan(&taken); err != nil {
			return fmt.Errorf("sales: kiểm phiếu trong lô: %w", err)
		}
		if taken {
			return apperr.New(shared.CodeConflict)
		}
		code, err := doccode.Next(ctx, tx, htxID, doccode.Weigh, today.Year())
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO weigh_batch (id, htx_id, code, collection_point, total_rolls, min_samples, min_kg, max_kg, suggested_rolls, weighed_on,
  weighed_by, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $12)`, in.Id, htxID, code, point, total, minSamples,
			param.UnitWeightMinKg, param.UnitWeightMaxKg, suggested, today, actor.ID, now); err != nil {
			if idTaken(err, "weigh_batch_pkey") {
				return apperr.New(shared.CodeConflict).Wrap(err)
			}
			return fmt.Errorf("sales: lưu phiếu cân: %w", err)
		}
		for _, tid := range in.TicketIds {
			if _, err := tx.Exec(ctx, `INSERT INTO weigh_batch_ticket (batch_id, ticket_id, htx_id) VALUES ($1, $2, $3)`, in.Id, tid, htxID); err != nil {
				return fmt.Errorf("sales: gắn phiếu vào lô: %w", err)
			}
		}
		return audit(ctx, tx, htxID, &actor.ID, "weigh.create", "weigh_batch", in.Id, nil, nil,
			map[string]any{"code": code, "tickets": in.TicketIds, "totalRolls": total, "minSamples": minSamples}, now)
	})
	if err != nil {
		return api.WeighBatch{}, err
	}
	return s.Batch(ctx, htxID, in.Id)
}

func sampleKey(htxID, batchID, id uuid.UUID) string {
	return fmt.Sprintf("htx/%s/weigh/%s/sample-%s.jpg", htxID, batchID, id)
}

func batchPhotoKey(htxID, batchID, id uuid.UUID) string {
	return fmt.Sprintf("htx/%s/weigh/%s/site-%s.jpg", htxID, batchID, id)
}

type batchRow struct {
	api.WeighBatch
	weighedBy  uuid.UUID
	reviewedBy *uuid.UUID
}

func (s *service) loadBatch(ctx context.Context, q querier, htxID, id uuid.UUID, lock bool) (batchRow, error) {
	var (
		b        batchRow
		status   string
		weighed  time.Time
		suggest  []int32
		sqlQuery = `
SELECT id, code, collection_point, total_rolls, min_samples, min_kg::text, max_kg::text, suggested_rolls, status, weighed_on, weighed_by,
       review_note, reviewed_by, reviewed_at, updated_at
FROM weigh_batch WHERE htx_id = $1 AND id = $2`
	)
	if lock {
		sqlQuery += ` FOR UPDATE`
	}
	err := q.QueryRow(ctx, sqlQuery, htxID, id).Scan(&b.Id, &b.Code, &b.CollectionPoint, &b.TotalRolls, &b.MinSamples, &b.MinKg, &b.MaxKg,
		&suggest, &status, &weighed, &b.weighedBy, &b.ReviewNote, &b.reviewedBy, &b.ReviewedAt, &b.UpdatedAt)
	if err != nil {
		return b, notFound(err, "phiếu cân")
	}
	b.Status, b.WeighedOn = api.WeighBatchStatus(status), date(weighed)
	b.MinKg, b.MaxKg = fmtQty(rat(b.MinKg)), fmtQty(rat(b.MaxKg))
	b.SuggestedRolls = make([]int, len(suggest))
	for i, v := range suggest {
		b.SuggestedRolls[i] = int(v)
	}
	return b, nil
}

func (s *service) photoURL(ctx context.Context, key string, uploaded bool) (*string, error) {
	if !uploaded || s.store == nil {
		return nil, nil
	}
	u, err := s.store.PresignGet(ctx, key, urlTTL)
	if err != nil {
		return nil, apperr.New(shared.CodePhotoStorageUnavailable).Wrap(err)
	}
	return &u, nil
}

// Batch trả lô đầy đủ: phiếu, cuộn mẫu, ảnh (CanMau, DuyetLo).
func (s *service) Batch(ctx context.Context, htxID, id uuid.UUID) (api.WeighBatch, error) {
	b, err := s.loadBatch(ctx, s.repo.pool, htxID, id, false)
	if err != nil {
		return api.WeighBatch{}, err
	}
	out := b.WeighBatch
	rows, err := s.repo.pool.Query(ctx, `
SELECT t.id, t.code, t.staff_name, t.expected_rolls FROM weigh_batch_ticket bt JOIN collection_ticket t ON t.id = bt.ticket_id
WHERE bt.htx_id = $1 AND bt.batch_id = $2 ORDER BY t.code`, htxID, id)
	if err != nil {
		return out, fmt.Errorf("sales: đọc phiếu của lô: %w", err)
	}
	out.Tickets, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.WeighBatchTicket, error) {
		var t api.WeighBatchTicket
		err := row.Scan(&t.Id, &t.Code, &t.StaffName, &t.ExpectedRolls)
		return t, err
	})
	if err != nil {
		return out, fmt.Errorf("sales: đọc phiếu của lô: %w", err)
	}
	rows, err = s.repo.pool.Query(ctx, `
SELECT id, roll_no, weight_kg::text, tight, passed, photo_key, photo_uploaded_at IS NOT NULL FROM weigh_sample
WHERE htx_id = $1 AND batch_id = $2 ORDER BY created_at, roll_no`, htxID, id)
	if err != nil {
		return out, fmt.Errorf("sales: đọc cuộn mẫu: %w", err)
	}
	type sampleRow struct {
		api.WeighSample
		key string
	}
	samples, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (sampleRow, error) {
		var sr sampleRow
		err := row.Scan(&sr.Id, &sr.RollNo, &sr.WeightKg, &sr.Tight, &sr.Passed, &sr.key, &sr.Photo.Uploaded)
		return sr, err
	})
	if err != nil {
		return out, fmt.Errorf("sales: đọc cuộn mẫu: %w", err)
	}
	out.Samples = make([]api.WeighSample, 0, len(samples))
	sum := new(big.Rat)
	for _, sr := range samples {
		sr.WeightKg = fmtQty(rat(sr.WeightKg))
		sr.Photo.Id = sr.Id
		if sr.Photo.Url, err = s.photoURL(ctx, sr.key, sr.Photo.Uploaded); err != nil {
			return out, err
		}
		if sr.Passed {
			out.PassedCount++
		}
		sum.Add(sum, rat(sr.WeightKg))
		out.Samples = append(out.Samples, sr.WeighSample)
	}
	if len(samples) > 0 {
		a := fmtQty(new(big.Rat).Quo(sum, big.NewRat(int64(len(samples)), 1)))
		out.AvgKg = &a
	}
	rows, err = s.repo.pool.Query(ctx, `
SELECT id, object_key, uploaded_at IS NOT NULL FROM weigh_batch_photo WHERE htx_id = $1 AND batch_id = $2 ORDER BY created_at`, htxID, id)
	if err != nil {
		return out, fmt.Errorf("sales: đọc ảnh hiện trường: %w", err)
	}
	type photoRow struct {
		api.WeighPhoto
		key string
	}
	photos, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (photoRow, error) {
		var p photoRow
		err := row.Scan(&p.Id, &p.key, &p.Uploaded)
		return p, err
	})
	if err != nil {
		return out, fmt.Errorf("sales: đọc ảnh hiện trường: %w", err)
	}
	out.Photos = make([]api.WeighPhoto, 0, len(photos))
	for _, p := range photos {
		if p.Url, err = s.photoURL(ctx, p.key, p.Uploaded); err != nil {
			return out, err
		}
		out.Photos = append(out.Photos, p.WeighPhoto)
	}
	users := []uuid.UUID{b.weighedBy}
	if b.reviewedBy != nil {
		users = append(users, *b.reviewedBy)
	}
	names, err := userNames(ctx, s.repo.pool, users)
	if err != nil {
		return out, err
	}
	out.WeighedByName = names[b.weighedBy]
	if b.reviewedBy != nil {
		n := names[*b.reviewedBy]
		out.ReviewedByName = &n
	}
	return out, nil
}

var weightPattern = regexp.MustCompile(`^\d{1,3}(\.\d)?$`)

// AddSample: "Lưu, cân tiếp" (B4). Ảnh bắt buộc; người cân tự cân lại cùng số cuộn khi lô còn Nháp thì
// thay kết quả cũ, cuộn người khác đã cân thì giữ bản máy chủ (rollTaken). Đủ số cuộn kiểm
// tối thiểu thì lô chuyển Chờ duyệt, phiếu thu gom Chờ duyệt, Quản lý HTX nhận thông báo.
func (s *service) AddSample(ctx context.Context, htxID uuid.UUID, actor Actor, batchID uuid.UUID, in api.WeighSampleInput) (api.WeighBatch, error) {
	var fe httpx.FieldErrors
	if in.Id == uuid.Nil {
		fe.Add("id", "Thiếu id cuộn mẫu")
	}
	if in.Photo == nil {
		fe.Add("photo", "Chụp ảnh cuộn trước khi lưu")
	}
	if !weightPattern.MatchString(in.WeightKg) || rat(in.WeightKg).Sign() <= 0 {
		fe.Add("weightKg", "Nhập khối lượng cân thực tế, lẻ 0,1 kg")
	}
	if err := fe.Err(); err != nil {
		return api.WeighBatch{}, err
	}
	toReview := false
	var code string
	err := s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		now := s.now() // sau khi khóa: so được với giờ cân, giờ trả lại đang lưu
		b, err := s.loadBatch(ctx, tx, htxID, batchID, true)
		if err != nil {
			return err
		}
		code = b.Code
		var owner uuid.UUID
		err = tx.QueryRow(ctx, `SELECT batch_id FROM weigh_sample WHERE htx_id = $1 AND id = $2`, htxID, in.Id).Scan(&owner)
		if err == nil {
			if owner != batchID {
				return apperr.New(shared.CodeConflict)
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("sales: đọc cuộn mẫu: %w", err)
		}
		if b.Status != api.WeighBatchStatusDraft {
			return s.closedToSamples(ctx, tx, htxID, b, actor.ID, in.RollNo)
		}
		if in.RollNo < 1 || in.RollNo > b.TotalRolls {
			return httpx.InvalidField("rollNo", fmt.Sprintf("Số cuộn từ 1 đến %d", b.TotalRolls))
		}
		if err := s.checkReweigh(ctx, tx, htxID, b, actor.ID, in); err != nil {
			return err
		}
		passed := SamplePassed(in.WeightKg, b.MinKg, b.MaxKg, in.Tight)
		if _, err := tx.Exec(ctx, `DELETE FROM weigh_sample WHERE htx_id = $1 AND batch_id = $2 AND roll_no = $3`, htxID, batchID, in.RollNo); err != nil {
			return fmt.Errorf("sales: thay cuộn mẫu: %w", err)
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO weigh_sample (id, htx_id, batch_id, roll_no, weight_kg, tight, passed, photo_key, created_by, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`, in.Id, htxID, batchID, in.RollNo, in.WeightKg, in.Tight, passed,
			sampleKey(htxID, batchID, in.Id), actor.ID, now); err != nil {
			if idTaken(err, "weigh_sample_pkey") {
				return apperr.New(shared.CodeConflict).Wrap(err)
			}
			return fmt.Errorf("sales: lưu cuộn mẫu: %w", err)
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM weigh_sample WHERE htx_id = $1 AND batch_id = $2`, htxID, batchID).Scan(&n); err != nil {
			return fmt.Errorf("sales: đếm cuộn mẫu: %w", err)
		}
		if n >= b.MinSamples {
			toReview = true
			if _, err := tx.Exec(ctx, `UPDATE weigh_batch SET status = 'waiting_review', updated_at = $3 WHERE htx_id = $1 AND id = $2`,
				htxID, batchID, now); err != nil {
				return fmt.Errorf("sales: chuyển lô chờ duyệt: %w", err)
			}
			if err := setTickets(ctx, tx, htxID, batchID, api.CollectionStatusWaitingReview, actor.ID, now); err != nil {
				return err
			}
		}
		return audit(ctx, tx, htxID, &actor.ID, "weigh.sample", "weigh_batch", batchID, nil, nil,
			map[string]any{"rollNo": in.RollNo, "weightKg": in.WeightKg, "tight": in.Tight, "passed": passed}, now)
	})
	if err != nil {
		return api.WeighBatch{}, err
	}
	if toReview {
		s.notifyManagers(ctx, htxID, notification.Draft{Type: api.NotificationTypeWeighReview, Title: "Lô rơm chờ duyệt · " + code,
			Body: "Đã cân đủ cuộn mẫu, mở để duyệt kết quả lô", Link: "DuyetLo?id=" + batchID.String()})
	}
	return s.Batch(ctx, htxID, batchID)
}

func setTickets(ctx context.Context, tx pgx.Tx, htxID, batchID uuid.UUID, status api.CollectionStatus, actor uuid.UUID, now time.Time) error {
	if _, err := tx.Exec(ctx, `
UPDATE collection_ticket SET status = $3, updated_by = $4, updated_at = $5
WHERE htx_id = $1 AND id IN (SELECT ticket_id FROM weigh_batch_ticket WHERE htx_id = $1 AND batch_id = $2)`,
		htxID, batchID, string(status), actor, now); err != nil {
		return fmt.Errorf("sales: đổi trạng thái phiếu thu gom: %w", err)
	}
	return nil
}

// AddBatchPhoto khai báo ảnh hiện trường khi duyệt lô, tối đa 5 ảnh.
func (s *service) AddBatchPhoto(ctx context.Context, htxID uuid.UUID, actor Actor, batchID uuid.UUID, in api.PhotoInput) (api.WeighPhoto, error) {
	if in.Id == uuid.Nil {
		return api.WeighPhoto{}, httpx.InvalidField("id", "Thiếu id ảnh")
	}
	now := s.now()
	err := s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		if _, err := s.loadBatch(ctx, tx, htxID, batchID, true); err != nil {
			return err
		}
		var owner uuid.UUID
		err := tx.QueryRow(ctx, `SELECT batch_id FROM weigh_batch_photo WHERE htx_id = $1 AND id = $2`, htxID, in.Id).Scan(&owner)
		if err == nil {
			if owner != batchID {
				return apperr.New(shared.CodeConflict)
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("sales: đọc ảnh hiện trường: %w", err)
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM weigh_batch_photo WHERE htx_id = $1 AND batch_id = $2`, htxID, batchID).Scan(&n); err != nil {
			return fmt.Errorf("sales: đếm ảnh hiện trường: %w", err)
		}
		if n >= maxBatchPhotos {
			return httpx.InvalidField("id", fmt.Sprintf("Mỗi lô tối đa %d ảnh", maxBatchPhotos))
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO weigh_batch_photo (id, htx_id, batch_id, object_key, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6)`,
			in.Id, htxID, batchID, batchPhotoKey(htxID, batchID, in.Id), actor.ID, now); err != nil {
			if idTaken(err, "weigh_batch_photo_pkey") {
				return apperr.New(shared.CodeConflict).Wrap(err)
			}
			return fmt.Errorf("sales: lưu ảnh hiện trường: %w", err)
		}
		return audit(ctx, tx, htxID, &actor.ID, "weigh.photo", "weigh_batch", batchID, nil, nil, map[string]uuid.UUID{"photoId": in.Id}, now)
	})
	if err != nil {
		return api.WeighPhoto{}, err
	}
	p, _, err := s.photo(ctx, htxID, PhotoBatch, in.Id)
	return p, err
}

// photo đọc ảnh theo loại; trả cả khóa trên kho ảnh.
func (s *service) photo(ctx context.Context, htxID uuid.UUID, kind PhotoKind, id uuid.UUID) (api.WeighPhoto, string, error) {
	p := api.WeighPhoto{Id: id}
	var key string
	sql := `SELECT object_key, uploaded_at IS NOT NULL FROM weigh_batch_photo WHERE htx_id = $1 AND id = $2`
	if kind == PhotoSample {
		sql = `SELECT photo_key, photo_uploaded_at IS NOT NULL FROM weigh_sample WHERE htx_id = $1 AND id = $2`
	}
	if err := s.repo.pool.QueryRow(ctx, sql, htxID, id).Scan(&key, &p.Uploaded); err != nil {
		return p, key, notFound(err, "ảnh")
	}
	u, err := s.photoURL(ctx, key, p.Uploaded)
	p.Url = u
	return p, key, err
}

func (s *service) PhotoUploadURL(ctx context.Context, htxID uuid.UUID, kind PhotoKind, id uuid.UUID) (api.WeighPhotoUpload, error) {
	p, key, err := s.photo(ctx, htxID, kind, id)
	if err != nil {
		return api.WeighPhotoUpload{}, err
	}
	if s.store == nil {
		return api.WeighPhotoUpload{}, apperr.New(shared.CodePhotoStorageUnavailable)
	}
	u, err := s.store.PresignPut(ctx, key, urlTTL)
	if err != nil {
		return api.WeighPhotoUpload{}, apperr.New(shared.CodePhotoStorageUnavailable).Wrap(err)
	}
	return api.WeighPhotoUpload{Photo: p, UploadUrl: u, ExpiresAt: s.now().Add(urlTTL)}, nil
}

func (s *service) PhotoUploaded(ctx context.Context, htxID uuid.UUID, kind PhotoKind, id uuid.UUID) (api.WeighPhoto, error) {
	p, key, err := s.photo(ctx, htxID, kind, id)
	if err != nil {
		return p, err
	}
	if s.store == nil {
		return p, apperr.New(shared.CodePhotoStorageUnavailable)
	}
	if p.Uploaded {
		return p, nil
	}
	ok, err := s.store.Exists(ctx, key)
	if err != nil {
		return p, apperr.New(shared.CodePhotoStorageUnavailable).Wrap(err)
	}
	if !ok {
		return p, httpx.InvalidField("id", "Ảnh chưa lên kho, vui lòng tải lại")
	}
	sql := `UPDATE weigh_batch_photo SET uploaded_at = $3 WHERE htx_id = $1 AND id = $2`
	if kind == PhotoSample {
		sql = `UPDATE weigh_sample SET photo_uploaded_at = $3 WHERE htx_id = $1 AND id = $2`
	}
	if _, err := s.repo.pool.Exec(ctx, sql, htxID, id, s.now()); err != nil {
		return p, fmt.Errorf("sales: đánh dấu ảnh đã lên kho: %w", err)
	}
	p, _, err = s.photo(ctx, htxID, kind, id)
	return p, err
}

func tooFewSamples(done, need int) string {
	return fmt.Sprintf("Chưa đủ số cuộn kiểm tối thiểu (%d/%d cuộn)", done, need)
}

// notWaitingReview là lỗi khi duyệt lô chưa ở Chờ duyệt: lô Nháp vì chưa đủ cuộn kiểm thì nói rõ còn thiếu mấy cuộn, thay
// vì báo xung đột chung chung.
func (s *service) notWaitingReview(ctx context.Context, tx pgx.Tx, htxID uuid.UUID, b batchRow) error {
	if b.Status != api.WeighBatchStatusDraft {
		return apperr.New(shared.CodeConflict)
	}
	var done int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM weigh_sample WHERE htx_id = $1 AND batch_id = $2`, htxID, b.Id).Scan(&done); err != nil {
		return fmt.Errorf("sales: đếm cuộn mẫu: %w", err)
	}
	if done >= b.MinSamples {
		return apperr.New(shared.CodeConflict)
	}
	return httpx.InvalidField("result", tooFewSamples(done, b.MinSamples))
}

// ReviewBatch: DuyetLo, chỉ Quản lý HTX (B5, BR-04). Đạt: bước Cân mẫu tự Xong, mở Nhập kho (AC-01); Không đạt: phiếu
// Kết thúc – không nhập kho; Trả lại để sửa: lô về Nháp, phiếu về Chờ cân. Duyệt chặn khi thiếu số cuộn kiểm tối thiểu
// (BR-02) hoặc có cuộn không chuẩn mà thiếu ý kiến (AC-03).
func (s *service) ReviewBatch(ctx context.Context, htxID uuid.UUID, actor Actor, batchID uuid.UUID, in api.WeighReviewInput) (api.WeighBatch, error) {
	if !actor.Manager {
		return api.WeighBatch{}, apperr.New(shared.CodeForbidden)
	}
	if !in.Result.Valid() {
		return api.WeighBatch{}, httpx.InvalidField("result", "Chọn kết quả lô")
	}
	note := httpx.OptionalText(in.Note)
	if note != nil && len([]rune(*note)) > 1000 {
		return api.WeighBatch{}, httpx.InvalidField("note", "Ý kiến tối đa 1000 ký tự")
	}
	err := s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		now := s.now() // sau khi khóa: giờ trả lại phải sau giờ cân của mọi cuộn đang lưu
		b, err := s.loadBatch(ctx, tx, htxID, batchID, true)
		if err != nil {
			return err
		}
		if b.Status != api.WeighBatchStatusWaitingReview {
			return s.notWaitingReview(ctx, tx, htxID, b)
		}
		if in.Result == api.WeighReviewInputResultReturned {
			if _, err := tx.Exec(ctx, `
UPDATE weigh_batch SET status = 'draft', review_note = $3, reviewed_by = $4, reviewed_at = $5, updated_at = $5 WHERE htx_id = $1 AND id = $2`,
				htxID, batchID, note, actor.ID, now); err != nil {
				return fmt.Errorf("sales: trả lại lô: %w", err)
			}
			if err := setTickets(ctx, tx, htxID, batchID, api.CollectionStatusWaitingWeigh, actor.ID, now); err != nil {
				return err
			}
			return audit(ctx, tx, htxID, &actor.ID, "weigh.return", "weigh_batch", batchID, note, nil, nil, now)
		}
		var total, failed int
		if err := tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE NOT passed) FROM weigh_sample WHERE htx_id = $1 AND batch_id = $2`,
			htxID, batchID).Scan(&total, &failed); err != nil {
			return fmt.Errorf("sales: đếm cuộn mẫu: %w", err)
		}
		var fe httpx.FieldErrors
		if total < b.MinSamples {
			fe.Add("result", tooFewSamples(total, b.MinSamples))
		}
		if failed > 0 && note == nil {
			fe.Add("note", "Nhập ý kiến, lý do khi có cuộn không chuẩn")
		}
		if err := fe.Err(); err != nil {
			return err
		}
		status, ticket := "passed", api.CollectionStatusWaitingReview
		if in.Result == api.WeighReviewInputResultFailed {
			status, ticket = "failed", api.CollectionStatusEnded
		}
		if _, err := tx.Exec(ctx, `
UPDATE weigh_batch SET status = $3, review_note = $4, reviewed_by = $5, reviewed_at = $6, updated_at = $6 WHERE htx_id = $1 AND id = $2`,
			htxID, batchID, status, note, actor.ID, now); err != nil {
			return fmt.Errorf("sales: duyệt lô: %w", err)
		}
		if err := setTickets(ctx, tx, htxID, batchID, ticket, actor.ID, now); err != nil {
			return err
		}
		if status == "passed" {
			if _, err := tx.Exec(ctx, `
INSERT INTO collection_step (ticket_id, htx_id, step_no, done_on, done_by, done_at)
SELECT ticket_id, htx_id, 5, $3, $4, $5 FROM weigh_batch_ticket WHERE htx_id = $1 AND batch_id = $2
ON CONFLICT (ticket_id, step_no) DO NOTHING`, htxID, batchID, vnToday(now), actor.ID, now); err != nil {
				return fmt.Errorf("sales: xong bước cân mẫu: %w", err)
			}
		}
		return audit(ctx, tx, htxID, &actor.ID, "weigh.review", "weigh_batch", batchID, note, map[string]any{"status": b.Status},
			map[string]any{"status": status}, now)
	})
	if err != nil {
		return api.WeighBatch{}, err
	}
	return s.Batch(ctx, htxID, batchID)
}
