package sales

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/mail"
)

// Actor là người thao tác. Manager: vai trò Quản lý HTX (ký phía HTX, "Đã giao đủ", duyệt lô).
type Actor struct {
	ID      uuid.UUID
	Manager bool
}

// ListFilter là bộ lọc danh sách hợp đồng (DSSanPham) và phiếu thu gom (DSThuGom).
type ListFilter struct {
	Q              *string
	Page, PageSize *int
}

// Service là nghiệp vụ Kinh doanh. htxID đã qua access.Guard (module sales); hàm Public* không cần đăng nhập.
type Service interface {
	// RecentPrices: giá hợp đồng đã ký gần nhất cho liên kết HTX (FN-26, G7-12).
	RecentPrices(ctx context.Context, htxID uuid.UUID) ([]SalePrice, error)
	// StrawKgPerRoll: kg bình quân mỗi cuộn rơm theo danh mục Phụ phẩm hiệu lực ngày on (báo cáo G8-11); nil là chưa khai.
	StrawKgPerRoll(ctx context.Context, on time.Time) (*string, error)
	AddContractPayment(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.PaymentInput) (api.Contract, error)
	// FN-21 Hợp đồng bán.
	Partners(ctx context.Context, htxID uuid.UUID, kind *api.PartnerKind, q *string) (api.PartnerList, error)
	ProductOptions(ctx context.Context, htxID uuid.UUID, exclude *uuid.UUID) (api.ContractProductOptionList, error)
	Contracts(ctx context.Context, htxID uuid.UUID, f ListFilter, tab *api.ContractTab) (api.ContractList, error)
	Contract(ctx context.Context, htxID, id uuid.UUID) (api.Contract, error)
	CreateContract(ctx context.Context, htxID uuid.UUID, actor Actor, in api.ContractInput) (api.Contract, error)
	UpdateContract(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.ContractInput) (api.Contract, error)
	SignContract(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.SellerSignInput) (api.Contract, error)
	ResendLink(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID) (api.Contract, error)
	CompleteContract(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID) (api.Contract, error)
	CancelContract(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.CancelInput) (api.Contract, error)

	// Trang bên mua (không đăng nhập, AC-02).
	PublicContract(ctx context.Context, token string) (api.PublicContract, error)
	PublicSendOtp(ctx context.Context, token string) (api.OtpSent, error)
	PublicSign(ctx context.Context, token string, in api.BuyerSignInput) (api.PublicContract, error)
	PublicConfirmCancel(ctx context.Context, token string, in api.BuyerOtpInput) (api.PublicContract, error)

	// FN-23 Thu gom rơm.
	Collections(ctx context.Context, htxID uuid.UUID, f ListFilter, tab *api.CollectionStatus) (api.CollectionList, error)
	CollectionOptions(ctx context.Context, htxID uuid.UUID) (api.CollectionOptions, error)
	Collection(ctx context.Context, htxID, id uuid.UUID) (api.CollectionTicket, error)
	CreateCollection(ctx context.Context, htxID uuid.UUID, actor Actor, in api.CollectionInput) (api.CollectionTicket, error)
	ConfirmStep(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, no int, in api.StepConfirmInput) (api.CollectionTicket, error)
	WeighCandidates(ctx context.Context, htxID uuid.UUID) (api.CollectionList, error)
	CreateBatch(ctx context.Context, htxID uuid.UUID, actor Actor, in api.WeighBatchInput) (api.WeighBatch, error)
	Batch(ctx context.Context, htxID, id uuid.UUID) (api.WeighBatch, error)
	AddSample(ctx context.Context, htxID uuid.UUID, actor Actor, batchID uuid.UUID, in api.WeighSampleInput) (api.WeighBatch, error)
	AddBatchPhoto(ctx context.Context, htxID uuid.UUID, actor Actor, batchID uuid.UUID, in api.PhotoInput) (api.WeighPhoto, error)
	ReviewBatch(ctx context.Context, htxID uuid.UUID, actor Actor, batchID uuid.UUID, in api.WeighReviewInput) (api.WeighBatch, error)
	PhotoUploadURL(ctx context.Context, htxID uuid.UUID, kind PhotoKind, id uuid.UUID) (api.WeighPhotoUpload, error)
	PhotoUploaded(ctx context.Context, htxID uuid.UUID, kind PhotoKind, id uuid.UUID) (api.WeighPhoto, error)

	// FN-24 Bảng giá phụ phẩm.
	Prices(ctx context.Context, htxID uuid.UUID) (api.PriceBoard, error)

	// Cho module QR (FN-22): hợp đồng chưa hủy, mới nhất trước.
	ContractsForQr(ctx context.Context, htxID uuid.UUID, q *string) ([]api.Contract, error)
}

// QrIndex cho biết hợp đồng nào đã có mã QR đang hiệu lực; module qr thỏa. Nil là chưa có module QR.
type QrIndex interface {
	ActiveContracts(ctx context.Context, htxID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]bool, error)
}

type service struct {
	repo     *repository
	plans    Plans
	cat      Catalog
	htx      Htx
	staff    Staff
	notify   Notifier
	mailer   mail.Sender
	store    Storage
	qr       QrIndex
	logger   *slog.Logger
	key      []byte
	web      string
	now      func() time.Time
	dispatch func(func())
}

var _ Service = (*service)(nil)

// sendMailTimeout giới hạn một lần gửi email chạy nền.
const sendMailTimeout = 30 * time.Second

// sendLater gửi email sau khi transaction đã commit (G2: tới khi có outbox). Log chỉ có id hợp đồng, không có địa chỉ,
// mã link, OTP.
func (s *service) sendLater(ctx context.Context, contractID uuid.UUID, msgs ...mail.Message) {
	if s.mailer == nil || !s.mailer.Enabled() {
		s.logger.WarnContext(ctx, "chưa cấu hình SMTP: không gửi email hợp đồng", "contract_id", contractID)
		return
	}
	bg := context.WithoutCancel(ctx)
	s.dispatch(func() {
		for _, m := range msgs {
			ctx, cancel := context.WithTimeout(bg, sendMailTimeout)
			if err := s.mailer.Send(ctx, m); err != nil {
				s.logger.ErrorContext(ctx, "gửi email hợp đồng thất bại", "contract_id", contractID, "err", err)
			}
			cancel()
		}
	})
}

// notifyUsers gửi thông báo trong app; lỗi chỉ ghi log vì nghiệp vụ chính đã lưu.
func (s *service) notifyUsers(ctx context.Context, htxID uuid.UUID, users []uuid.UUID, d notification.Draft) {
	if s.notify == nil {
		return
	}
	seen := map[uuid.UUID]bool{}
	for _, u := range users {
		if seen[u] {
			continue
		}
		seen[u] = true
		d.UserID = u
		if _, err := s.notify.Create(ctx, htxID, d); err != nil {
			s.logger.ErrorContext(ctx, "tạo thông báo thất bại", "type", d.Type, "err", err)
		}
	}
}

func isCode(err error, code shared.ErrorCode) bool {
	var e *apperr.Error
	return errors.As(err, &e) && e.Code == code
}
