package sales

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

// Ảnh chữ ký (G6-24): nét ký tọa độ 0..1 vẽ thành PNG nền trong, lưu ở kho MinIO; bảng hợp đồng chỉ giữ khóa tệp.
const (
	sigWidth  = 600
	sigHeight = 240
	sigPad    = 8
	sigRadius = 2.5
)

var sigInk = color.NRGBA{R: 20, G: 40, B: 90, A: 255}

// signaturePNG vẽ nét ký thành ảnh PNG: mỗi đoạn tô các chấm tròn bán kính sigRadius dọc theo đường nối.
func signaturePNG(sig api.Signature) ([]byte, error) {
	img := image.NewNRGBA(image.Rect(0, 0, sigWidth, sigHeight))
	w, h := float64(sigWidth-2*sigPad), float64(sigHeight-2*sigPad)
	pt := func(p []float64) (float64, float64) { return sigPad + p[0]*w, sigPad + p[1]*h }
	for _, st := range sig.Strokes {
		if len(st) == 0 {
			continue
		}
		x0, y0 := pt(st[0])
		dot(img, x0, y0)
		for i := 1; i < len(st); i++ {
			x1, y1 := pt(st[i])
			steps := int(math.Ceil(math.Hypot(x1-x0, y1-y0)))
			for k := 1; k <= steps; k++ {
				t := float64(k) / float64(steps)
				dot(img, x0+(x1-x0)*t, y0+(y1-y0)*t)
			}
			x0, y0 = x1, y1
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("sales: vẽ ảnh chữ ký: %w", err)
	}
	return buf.Bytes(), nil
}

func dot(img *image.NRGBA, cx, cy float64) {
	for y := int(cy - sigRadius); y <= int(cy+sigRadius)+1; y++ {
		for x := int(cx - sigRadius); x <= int(cx+sigRadius)+1; x++ {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			if dx*dx+dy*dy <= sigRadius*sigRadius && image.Pt(x, y).In(img.Rect) {
				img.SetNRGBA(x, y, sigInk)
			}
		}
	}
}

// signatureKey là khóa tệp ảnh chữ ký; mỗi lần ký một tệp mới (ký lại không ghi đè bản cũ).
func signatureKey(htxID, contractID uuid.UUID, side string) (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("sales: sinh khóa ảnh chữ ký: %w", err)
	}
	return fmt.Sprintf("htx/%s/contract/%s/%s-%s.png", htxID, contractID, side, id), nil
}

// storeSignature vẽ và ghi ảnh chữ ký lên kho trước khi mở transaction (không gọi mạng trong transaction). Chưa có kho
// thì không ký được.
func (s *service) storeSignature(ctx context.Context, htxID, contractID uuid.UUID, side string, sig api.Signature) (string, error) {
	if s.store == nil {
		return "", apperr.New(shared.CodePhotoStorageUnavailable)
	}
	data, err := signaturePNG(sig)
	if err != nil {
		return "", err
	}
	key, err := signatureKey(htxID, contractID, side)
	if err != nil {
		return "", err
	}
	if err := s.store.Put(ctx, key, data, "image/png"); err != nil {
		return "", apperr.New(shared.CodePhotoStorageUnavailable).Wrap(err)
	}
	return key, nil
}

// dropSignature dọn ảnh đã ghi khi lưu hợp đồng thất bại; lỗi chỉ ghi log (tệp thừa không ảnh hưởng nghiệp vụ).
func (s *service) dropSignature(ctx context.Context, key string) {
	if key == "" || s.store == nil {
		return
	}
	if err := s.store.Remove(ctx, key); err != nil {
		s.logger.ErrorContext(ctx, "xóa ảnh chữ ký thừa thất bại", "key", key, "err", err)
	}
}

// loadSignature đọc ảnh chữ ký để in vào PDF; không có thì trả nil.
func (s *service) loadSignature(ctx context.Context, key *string) []byte {
	if key == nil || *key == "" || s.store == nil {
		return nil
	}
	data, err := s.store.Get(ctx, *key)
	if err != nil {
		s.logger.ErrorContext(ctx, "đọc ảnh chữ ký thất bại", "key", *key, "err", err)
		return nil
	}
	return data
}
