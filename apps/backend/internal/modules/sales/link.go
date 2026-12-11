package sales

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/mail"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/vnfmt"
)

// Link gửi bên mua (quyết định 08/12): 7 ngày; gửi lại hoặc sửa hợp đồng thì link cũ hết hạn. OTP 6 số về email bên mua,
// 5 phút, một lần; gửi lại sau 60 giây, tối đa 5 mã mỗi giờ, sai 5 lần thì mã hết hiệu lực (như OTP quên mật khẩu).
const (
	LinkTTL        = 7 * 24 * time.Hour
	OTPTTL         = 5 * time.Minute
	OTPResendAfter = 60 * time.Second
	OTPMaxPerHour  = 5
	OTPMaxAttempts = 5

	linkSign   = "sign"
	linkCancel = "cancel"
)

// newLink là link vừa tạo; token chỉ có trong bộ nhớ để gửi email, DB lưu HMAC.
type newLink struct {
	token   string
	purpose string
	expires time.Time
}

var tokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

func (s *service) tokenHash(token string) string {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte("token:"))
	m.Write([]byte(token))
	return hex.EncodeToString(m.Sum(nil))
}

func (s *service) otpHash(linkID uuid.UUID, otp string) string {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte("otp:"))
	m.Write(linkID[:])
	m.Write([]byte(otp))
	return hex.EncodeToString(m.Sum(nil))
}

func (s *service) createLink(ctx context.Context, tx pgx.Tx, htxID, contractID uuid.UUID, purpose string, now time.Time) (*newLink, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return nil, fmt.Errorf("sales: sinh link: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	id, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("sales: sinh id link: %w", err)
	}
	l := &newLink{token: token, purpose: purpose, expires: now.Add(LinkTTL)}
	if _, err := tx.Exec(ctx, `
INSERT INTO contract_link (id, htx_id, contract_id, purpose, token_hash, expires_at, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		id, htxID, contractID, purpose, s.tokenHash(token), l.expires, now); err != nil {
		return nil, fmt.Errorf("sales: lưu link: %w", err)
	}
	return l, nil
}

func revokeLinks(ctx context.Context, tx pgx.Tx, htxID, contractID uuid.UUID, now time.Time) error {
	if _, err := tx.Exec(ctx, `
UPDATE contract_link SET revoked_at = $3 WHERE htx_id = $1 AND contract_id = $2 AND revoked_at IS NULL AND used_at IS NULL`,
		htxID, contractID, now); err != nil {
		return fmt.Errorf("sales: thu hồi link cũ: %w", err)
	}
	return nil
}

func (s *service) linkURL(token string) string { return s.web + "/ky/" + token }

// afterWrite gửi link ký hoặc link xác nhận hủy cho bên mua sau khi commit.
func (s *service) afterWrite(ctx context.Context, htxID uuid.UUID, c api.Contract, m mailOut) {
	if m.link == nil {
		return
	}
	price, err := moneyInt(c.Price)
	if err != nil {
		s.logger.ErrorContext(ctx, "dựng email hợp đồng thất bại", "contract_id", c.Id, "err", err)
		return
	}
	amount, err := moneyInt(c.Amount)
	if err != nil {
		s.logger.ErrorContext(ctx, "dựng email hợp đồng thất bại", "contract_id", c.Id, "err", err)
		return
	}
	htxName := s.htxName(ctx, htxID)
	goods := c.ProductName + " · " + vnQty(c.Qty) + " " + c.Unit + " · " + vnfmt.Int(price) + " " + c.PriceUnit
	var msg mail.Message
	if m.link.purpose == linkCancel {
		reason := ""
		if c.CancelReason != nil {
			reason = *c.CancelReason
		}
		msg = mail.Message{To: c.BuyerEmail, Subject: htxName + " đề nghị hủy hợp đồng " + c.Code,
			Body: "Kính gửi " + c.BuyerName + ",\n\n" + htxName + " đề nghị hủy hợp đồng " + c.Code + " (" + goods + ").\n" +
				"Lý do: " + reason + "\n\n" +
				"Mở đường dẫn sau, nhập mã xác nhận gửi về email này rồi bấm \"Đồng ý hủy\" nếu bạn đồng ý:\n" + s.linkURL(m.link.token) + "\n\n" +
				"Đường dẫn có hiệu lực tới " + vnDate(m.link.expires) + ". Nếu không đồng ý, bạn bỏ qua email này; hợp đồng vẫn giữ hiệu lực.\n"}
	} else {
		msg = mail.Message{To: c.BuyerEmail, Subject: htxName + " gửi hợp đồng " + c.Code + " để ký xác nhận",
			Body: "Kính gửi " + c.BuyerName + ",\n\n" + htxName + " gửi hợp đồng " + c.Code + ": " + goods + ", giá trị " +
				vnfmt.VND(amount) + ", giao từ " + vnDate(c.DeliverFrom.Time) + " đến " + vnDate(c.DeliverTo.Time) + ".\n\n" +
				"Mở đường dẫn sau để xem và ký xác nhận. Bạn không cần tài khoản; khi ký, hệ thống gửi mã xác nhận về email này:\n" +
				s.linkURL(m.link.token) + "\n\nĐường dẫn có hiệu lực tới " + vnDate(m.link.expires) + ".\n"}
	}
	s.sendLater(ctx, m.contractID, msg)
}

// moneyInt đọc số tiền dạng chuỗi số nguyên đồng; chuỗi sai báo lỗi để không in nhầm thành 0.
func moneyInt(s string) (int64, error) {
	n, ok := parseMoney(s)
	if !ok {
		return 0, errors.New("sales: số tiền không phải số nguyên đồng hợp lệ")
	}
	return n, nil
}

func (s *service) htxName(ctx context.Context, htxID uuid.UUID) string {
	p, err := s.htx.Profile(ctx, htxID, false)
	if err != nil {
		s.logger.ErrorContext(ctx, "đọc hồ sơ HTX thất bại", "err", err)
		return "HTX"
	}
	return p.Name
}

// afterSigned: đủ hai chữ ký thì gửi bản PDF có chữ ký cho hai bên và báo Quản lý HTX, người tạo (FN-21 B5).
func (s *service) afterSigned(ctx context.Context, htxID uuid.UUID, c api.Contract) {
	profile, err := s.htx.Profile(ctx, htxID, false)
	if err != nil {
		s.logger.ErrorContext(ctx, "đọc hồ sơ HTX thất bại", "err", err)
	}
	var (
		sellerKey    *string
		buyerKey     *string
		sellerEmail  *string
		createdBy    uuid.UUID
		sellerSigner *uuid.UUID
	)
	if err := s.repo.pool.QueryRow(ctx, `
SELECT c.seller_signature_key, c.buyer_signature_key, c.created_by, c.seller_signer_id, u.email FROM sales_contract c LEFT JOIN "user" u ON u.id = c.seller_signer_id
WHERE c.htx_id = $1 AND c.id = $2`, htxID, c.Id).Scan(&sellerKey, &buyerKey, &createdBy, &sellerSigner, &sellerEmail); err != nil {
		s.logger.ErrorContext(ctx, "đọc hợp đồng để gửi PDF thất bại", "contract_id", c.Id, "err", err)
		return
	}
	eff := ""
	if c.EffectiveOn != nil {
		eff = vnDate(c.EffectiveOn.Time)
	}
	s.notifyManagers(ctx, htxID, notification.Draft{Type: api.NotificationTypeContractSigned, Title: "Hợp đồng đã ký · " + c.Code,
		Body: c.BuyerName + " · có hiệu lực từ " + eff, Link: "SuaDonBan?id=" + c.Id.String()}, createdBy)
	pdf, err := contractPDF(profile, c, s.loadSignature(ctx, sellerKey), s.loadSignature(ctx, buyerKey))
	if err != nil {
		s.logger.ErrorContext(ctx, "tạo PDF hợp đồng thất bại", "contract_id", c.Id, "err", err)
		return
	}
	att := []mail.Attachment{{Name: "hop-dong-" + c.Code + ".pdf", ContentType: "application/pdf", Data: pdf}}
	body := "Hợp đồng " + c.Code + " giữa " + profile.Name + " và " + c.BuyerName + " đã được ký đủ 2 bên, có hiệu lực từ " + eff +
		".\nBản hợp đồng có chữ ký đính kèm email này.\n"
	msgs := []mail.Message{{To: c.BuyerEmail, Subject: "Hợp đồng " + c.Code + " đã ký đủ 2 bên", Body: body, Attachments: att}}
	if sellerEmail != nil && *sellerEmail != "" {
		msgs = append(msgs, mail.Message{To: *sellerEmail, Subject: "Hợp đồng " + c.Code + " đã ký đủ 2 bên", Body: body, Attachments: att})
	}
	s.sendLater(ctx, c.Id, msgs...)
}

// --- trang bên mua (công khai) ---

type linkRow struct {
	id, htxID, contractID uuid.UUID
	purpose               string
	expires               time.Time
	revoked, used         *time.Time
	otpHash               *string
	otpExpires            *time.Time
	otpAttempts           int
	otpSent               int
	otpLast               *time.Time
}

const linkCols = `SELECT id, htx_id, contract_id, purpose, expires_at, revoked_at, used_at, otp_hash, otp_expires_at, otp_attempts,
  otp_sent_count, otp_last_sent_at FROM contract_link`

func scanLink(row pgx.Row) (linkRow, error) {
	var l linkRow
	err := row.Scan(&l.id, &l.htxID, &l.contractID, &l.purpose, &l.expires, &l.revoked, &l.used, &l.otpHash, &l.otpExpires,
		&l.otpAttempts, &l.otpSent, &l.otpLast)
	return l, err
}

// keep bọc lỗi trả cho bên mua nhưng vẫn commit thay đổi trước đó (đếm OTP sai).
type keep struct{ err error }

func (k *keep) Error() string { return k.err.Error() }
func (k *keep) Unwrap() error { return k.err }

// withLink mở transaction cho thao tác của bên mua: tìm link theo mã băm, khóa phần Kinh doanh của HTX, khóa link và
// hợp đồng, kiểm link còn dùng được rồi gọi fn.
func (s *service) withLink(ctx context.Context, token string, fn func(tx pgx.Tx, l linkRow, c contractRow) error) error {
	if !tokenPattern.MatchString(token) {
		return apperr.New(shared.CodeLinkExpired)
	}
	hash := s.tokenHash(token)
	tx, err := s.repo.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("sales: mở transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var htxID uuid.UUID
	err = tx.QueryRow(ctx, `SELECT htx_id FROM contract_link WHERE token_hash = $1`, hash).Scan(&htxID)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.New(shared.CodeLinkExpired)
	}
	if err != nil {
		return fmt.Errorf("sales: đọc link: %w", err)
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('sales'), hashtext($1::text))`, htxID); err != nil {
		return fmt.Errorf("sales: khóa: %w", err)
	}
	l, err := scanLink(tx.QueryRow(ctx, linkCols+` WHERE htx_id = $1 AND token_hash = $2 FOR UPDATE`, htxID, hash))
	if err != nil {
		return fmt.Errorf("sales: đọc link: %w", err)
	}
	c, err := s.loadContract(ctx, tx, l.htxID, l.contractID, true)
	if err != nil {
		return err
	}
	if !linkUsable(l, c, s.now()) {
		return apperr.New(shared.CodeLinkExpired)
	}
	err = fn(tx, l, c)
	var k *keep
	if errors.As(err, &k) {
		if cerr := tx.Commit(ctx); cerr != nil {
			return fmt.Errorf("sales: commit: %w", cerr)
		}
		return k.err
	}
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("sales: commit: %w", err)
	}
	return nil
}

// linkUsable: link chưa thu hồi, chưa dùng, chưa hết hạn, hợp đồng còn chờ đúng việc của link.
func linkUsable(l linkRow, c contractRow, now time.Time) bool {
	if l.revoked != nil || l.used != nil || !now.Before(l.expires) {
		return false
	}
	if l.purpose == linkCancel {
		return c.CancelRequested
	}
	return c.Status == api.ContractStatusPending && c.BuyerSignedAt == nil
}

func maskEmail(e string) string {
	at := strings.LastIndex(e, "@")
	if at < 1 {
		return "***"
	}
	local := []rune(e[:at])
	n := min(2, len(local))
	return string(local[:n]) + "***" + e[at:]
}

func (s *service) publicView(ctx context.Context, l linkRow, c contractRow, done bool) (api.PublicContract, error) {
	p, err := s.htx.Profile(ctx, l.htxID, false)
	if err != nil {
		return api.PublicContract{}, err
	}
	out := api.PublicContract{Code: c.Code, HtxName: p.Name, BuyerName: c.BuyerName, DistributorName: c.DistributorName,
		ProductName: c.ProductName, Qty: c.Qty, Unit: c.Unit, Price: c.Price, PriceUnit: c.PriceUnit, Amount: c.Amount,
		DeliverFrom: c.DeliverFrom, DeliverTo: c.DeliverTo, Status: c.Status, EffectiveOn: c.EffectiveOn,
		SellerSigned: c.SellerSignedAt != nil, SellerSignerName: c.SellerSignerName, BuyerSigned: c.BuyerSignedAt != nil,
		BuyerSignerName: c.BuyerSignerName, Purpose: api.PublicContractPurpose(l.purpose), EmailMasked: maskEmail(c.BuyerEmail), Done: done}
	if l.purpose == linkCancel {
		out.CancelReason = c.CancelReason
	}
	return out, nil
}

// PublicContract: bên mua mở link (FN-21 B5, G6-11). Link đã dùng còn hạn thì trả màn đã xong.
func (s *service) PublicContract(ctx context.Context, token string) (api.PublicContract, error) {
	if !tokenPattern.MatchString(token) {
		return api.PublicContract{}, apperr.New(shared.CodeLinkExpired)
	}
	l, err := scanLink(s.repo.pool.QueryRow(ctx, linkCols+` WHERE token_hash = $1`, s.tokenHash(token)))
	if errors.Is(err, pgx.ErrNoRows) {
		return api.PublicContract{}, apperr.New(shared.CodeLinkExpired)
	}
	if err != nil {
		return api.PublicContract{}, fmt.Errorf("sales: đọc link: %w", err)
	}
	c, err := s.loadContract(ctx, s.repo.pool, l.htxID, l.contractID, false)
	if err != nil {
		return api.PublicContract{}, err
	}
	now := s.now()
	done := l.used != nil && l.revoked == nil && now.Before(l.expires)
	if !done && !linkUsable(l, c, now) {
		return api.PublicContract{}, apperr.New(shared.CodeLinkExpired)
	}
	return s.publicView(ctx, l, c, done)
}

// PublicSendOtp gửi OTP về email bên mua. Gửi quá sớm hoặc quá số lần thì không gửi, trả số giây phải chờ.
func (s *service) PublicSendOtp(ctx context.Context, token string) (api.OtpSent, error) {
	if s.mailer == nil || !s.mailer.Enabled() {
		return api.OtpSent{}, apperr.New(shared.CodeEmailUnavailable)
	}
	now := s.now()
	var (
		out api.OtpSent
		msg *mail.Message
		cid uuid.UUID
	)
	err := s.withLink(ctx, token, func(tx pgx.Tx, l linkRow, c contractRow) error {
		out.SentTo, cid = maskEmail(c.BuyerEmail), c.Id
		if l.otpLast != nil {
			if wait := l.otpLast.Add(OTPResendAfter).Sub(now); wait > 0 {
				out.ResendAfterSeconds = int((wait + time.Second - 1) / time.Second)
				return nil
			}
		}
		count := 1
		if l.otpLast != nil && now.Sub(*l.otpLast) < time.Hour {
			if l.otpSent >= OTPMaxPerHour {
				out.ResendAfterSeconds = int((l.otpLast.Add(time.Hour).Sub(now) + time.Second - 1) / time.Second)
				return nil
			}
			count = l.otpSent + 1
		}
		n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
		if err != nil {
			return fmt.Errorf("sales: sinh OTP: %w", err)
		}
		otp := fmt.Sprintf("%06d", n.Int64())
		if _, err := tx.Exec(ctx, `
UPDATE contract_link SET otp_hash = $3, otp_expires_at = $4, otp_attempts = 0, otp_sent_count = $5, otp_last_sent_at = $6
WHERE htx_id = $1 AND id = $2`, l.htxID, l.id, s.otpHash(l.id, otp), now.Add(OTPTTL), count, now); err != nil {
			return fmt.Errorf("sales: lưu OTP: %w", err)
		}
		what := "ký hợp đồng"
		if l.purpose == linkCancel {
			what = "xác nhận hủy hợp đồng"
		}
		msg = &mail.Message{To: c.BuyerEmail, Subject: "Mã xác nhận " + what + " " + c.Code,
			Body: "Mã xác nhận " + what + " " + c.Code + " của bạn là: " + otp + "\n" +
				"Mã có hiệu lực 5 phút và chỉ dùng một lần. Không chia sẻ mã này cho người khác.\n"}
		out.ResendAfterSeconds = int(OTPResendAfter / time.Second)
		return nil
	})
	if err != nil {
		return api.OtpSent{}, err
	}
	if msg != nil {
		s.sendLater(ctx, cid, *msg)
	}
	return out, nil
}

var otpPattern = regexp.MustCompile(`^\d{6}$`)

// otpLooksValid đọc link (không khóa, không ghi) để biết OTP có khớp không; transaction của withLink kiểm lại.
func (s *service) otpLooksValid(ctx context.Context, token, otp string) (linkRow, bool) {
	if !tokenPattern.MatchString(token) {
		return linkRow{}, false
	}
	l, err := scanLink(s.repo.pool.QueryRow(ctx, linkCols+` WHERE token_hash = $1`, s.tokenHash(token)))
	if err != nil {
		return linkRow{}, false
	}
	ok := l.otpHash != nil && l.otpExpires != nil && s.now().Before(*l.otpExpires) && l.otpAttempts < OTPMaxAttempts &&
		hmac.Equal([]byte(s.otpHash(l.id, otp)), []byte(*l.otpHash))
	return l, ok
}

// checkOTP kiểm OTP trong transaction của withLink; sai thì đếm (keep để commit), sai đủ 5 lần thì xóa mã.
func (s *service) checkOTP(ctx context.Context, tx pgx.Tx, l linkRow, otp string, now time.Time) error {
	if l.otpHash == nil || l.otpExpires == nil || !now.Before(*l.otpExpires) || l.otpAttempts >= OTPMaxAttempts {
		return apperr.New(shared.CodeOtpInvalid)
	}
	if hmac.Equal([]byte(s.otpHash(l.id, otp)), []byte(*l.otpHash)) {
		if _, err := tx.Exec(ctx, `
UPDATE contract_link SET otp_hash = NULL, otp_expires_at = NULL, otp_verified_at = $3, used_at = $3 WHERE htx_id = $1 AND id = $2`,
			l.htxID, l.id, now); err != nil {
			return fmt.Errorf("sales: dùng OTP: %w", err)
		}
		return nil
	}
	if _, err := tx.Exec(ctx, `
UPDATE contract_link SET otp_attempts = otp_attempts + 1,
  otp_hash = CASE WHEN otp_attempts + 1 >= $3 THEN NULL ELSE otp_hash END
WHERE htx_id = $1 AND id = $2`, l.htxID, l.id, OTPMaxAttempts); err != nil {
		return fmt.Errorf("sales: ghi OTP sai: %w", err)
	}
	return &keep{err: apperr.New(shared.CodeOtpInvalid)}
}

// PublicSign: bên mua nhập OTP, ký, tích đồng ý; đủ hai chữ ký thì Đã ký ngay (AC-02).
func (s *service) PublicSign(ctx context.Context, token string, in api.BuyerSignInput) (api.PublicContract, error) {
	var fe httpx.FieldErrors
	name := httpx.CleanText(in.SignerName)
	switch {
	case name == "":
		fe.Add("signerName", "Nhập họ tên người ký")
	case len([]rune(name)) > 100:
		fe.Add("signerName", "Họ tên tối đa 100 ký tự")
	}
	if !otpPattern.MatchString(in.Otp) {
		fe.Add("otp", "Mã xác nhận gồm 6 số")
	}
	if !signatureOK(in.Signature) {
		fe.Add("signature", "Ký tên vào khung trước khi xác nhận")
	}
	if !in.Agreed {
		fe.Add("agreed", "Tích đồng ý các điều khoản trước khi ký")
	}
	if err := fe.Err(); err != nil {
		return api.PublicContract{}, err
	}
	// Chỉ ghi ảnh lên kho khi OTP khớp, để mã sai không để lại tệp; mã sai vẫn đi qua transaction để đếm lần sai.
	key := ""
	if pre, ok := s.otpLooksValid(ctx, token, in.Otp); ok {
		k, err := s.storeSignature(ctx, pre.htxID, pre.contractID, "buyer", in.Signature)
		if err != nil {
			return api.PublicContract{}, err
		}
		key = k
	}
	now := s.now()
	var (
		l      linkRow
		signed bool
	)
	err := s.withLink(ctx, token, func(tx pgx.Tx, link linkRow, c contractRow) error {
		l = link
		if link.purpose != linkSign {
			return apperr.New(shared.CodeLinkExpired)
		}
		if err := s.checkOTP(ctx, tx, link, in.Otp, now); err != nil {
			return err
		}
		if key == "" || link.contractID != c.Id {
			// OTP vừa đổi giữa lúc kiểm trước và lúc khóa: không ghi, bên mua thử lại.
			return apperr.New(shared.CodeOtpInvalid)
		}
		signed = c.SellerSignedAt != nil
		if _, err := tx.Exec(ctx, `
UPDATE sales_contract SET buyer_signature_key = $3, buyer_signer_name = $4, buyer_signed_at = $5,
  status = CASE WHEN $6 THEN 'signed' ELSE status END, effective_on = CASE WHEN $6 THEN $7::date ELSE effective_on END, updated_at = $5
WHERE htx_id = $1 AND id = $2`, link.htxID, c.Id, key, name, now, signed, vnToday(now)); err != nil {
			return fmt.Errorf("sales: bên mua ký: %w", err)
		}
		after := map[string]any{"buyer": "signed", "signerName": name}
		if signed {
			after["status"] = api.ContractStatusSigned
		}
		return audit(ctx, tx, link.htxID, nil, "contract.buyer_sign", "sales_contract", c.Id, nil, map[string]any{"status": c.Status}, after, now)
	})
	if err != nil {
		if key != "" {
			s.dropSignature(ctx, key)
		}
		return api.PublicContract{}, err
	}
	c, err := s.loadContract(ctx, s.repo.pool, l.htxID, l.contractID, false)
	if err != nil {
		return api.PublicContract{}, err
	}
	if signed {
		full, err := s.fill(ctx, l.htxID, []contractRow{c})
		if err != nil {
			return api.PublicContract{}, err
		}
		s.afterSigned(ctx, l.htxID, full[0])
	}
	return s.publicView(ctx, l, c, true)
}

// PublicConfirmCancel: bên mua nhập OTP, "Đồng ý hủy" hợp đồng đã ký (G6-09).
func (s *service) PublicConfirmCancel(ctx context.Context, token string, in api.BuyerOtpInput) (api.PublicContract, error) {
	if !otpPattern.MatchString(in.Otp) {
		return api.PublicContract{}, httpx.InvalidField("otp", "Mã xác nhận gồm 6 số")
	}
	now := s.now()
	var l linkRow
	err := s.withLink(ctx, token, func(tx pgx.Tx, link linkRow, c contractRow) error {
		l = link
		if link.purpose != linkCancel {
			return apperr.New(shared.CodeLinkExpired)
		}
		if err := s.checkOTP(ctx, tx, link, in.Otp, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
UPDATE sales_contract SET status = 'cancelled', cancelled_at = $3, updated_at = $3 WHERE htx_id = $1 AND id = $2`,
			link.htxID, c.Id, now); err != nil {
			return fmt.Errorf("sales: hủy hợp đồng: %w", err)
		}
		return audit(ctx, tx, link.htxID, nil, "contract.cancel", "sales_contract", c.Id, c.CancelReason,
			map[string]any{"status": c.Status}, map[string]any{"status": api.ContractStatusCancelled, "confirmedBy": "buyer"}, now)
	})
	if err != nil {
		return api.PublicContract{}, err
	}
	c, err := s.loadContract(ctx, s.repo.pool, l.htxID, l.contractID, false)
	if err != nil {
		return api.PublicContract{}, err
	}
	return s.publicView(ctx, l, c, true)
}
