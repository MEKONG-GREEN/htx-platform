// Package storage là kho ảnh S3/MinIO (G4-11): link ký sẵn để app tải ảnh lên và xem ảnh trực tiếp. Ảnh do máy chủ
// tạo (ảnh chữ ký hợp đồng, G6-24) thì máy chủ ghi, đọc trực tiếp qua Put, Get.
package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/config"
)

// S3 là kho ảnh. Link ký bằng địa chỉ công khai (app trên điện thoại gọi tới); kiểm tệp bằng địa chỉ nội bộ.
type S3 struct {
	internal, public *minio.Client
	bucket           string
}

// New dựng kho từ cấu hình đã kiểm (config.Storage.Enabled()).
func New(c config.Storage) (*S3, error) {
	client := func(u *url.URL) (*minio.Client, error) {
		cl, err := minio.New(u.Host, &minio.Options{
			Creds:  credentials.NewStaticV4(c.AccessKey, c.SecretKey, ""),
			Secure: u.Scheme == "https",
			// Khai vùng để ký link không phải gọi mạng hỏi vùng của bucket.
			Region: c.Region,
		})
		if err != nil {
			return nil, fmt.Errorf("storage: khởi tạo client %s: %w", u.Host, err)
		}
		return cl, nil
	}
	in, err := client(c.Endpoint)
	if err != nil {
		return nil, err
	}
	pub, err := client(c.PublicEndpoint)
	if err != nil {
		return nil, err
	}
	return &S3{internal: in, public: pub, bucket: c.Bucket}, nil
}

// PhotoContentType là kiểu tệp duy nhất app tải lên qua link ký sẵn (ảnh chụp đã nén JPEG, apps/mobile/src/lib/photos.ts).
const PhotoContentType = "image/jpeg"

// MaxPhotoBytes là cỡ ảnh tối đa: app thu ảnh về cạnh dài 1600 px trước khi tải (thường dưới 1 MiB).
const MaxPhotoBytes = 5 << 20

// discardSuffix là đuôi khóa cho ảnh gửi lại sau khi đã lên kho; không nơi nào đọc tệp này.
const discardSuffix = ".discard"

// UploadKey trả khóa để ký link tải ảnh lên. Ảnh đã lên kho là minh chứng (nhật ký, cân mẫu, trang truy xuất) nên không
// cấp link ghi vào tệp đang dùng nữa. App mất phản hồi của lần báo "đã tải xong" sẽ xin link lại: vẫn cho tải, vào khóa bỏ
// đi, để hàng chờ trên máy chạy hết thay vì kẹt vì lỗi.
func UploadKey(key string, uploaded bool) string {
	if uploaded {
		return key + discardSuffix
	}
	return key
}

// PresignPut trả link PUT ảnh lên key, hết hạn sau ttl. Header Content-Type được ký vào link: gửi kiểu khác thì kho từ
// chối. Link PUT không giới hạn được cỡ tệp; Exists kiểm cỡ và kiểu khi app báo đã tải xong.
func (s *S3) PresignPut(ctx context.Context, key string, ttl time.Duration) (string, error) {
	u, err := s.public.PresignHeader(ctx, http.MethodPut, s.bucket, key, ttl, nil,
		http.Header{"Content-Type": []string{PhotoContentType}})
	if err != nil {
		return "", fmt.Errorf("storage: ký link tải lên: %w", err)
	}
	return u.String(), nil
}

// PresignGet trả link xem tệp, hết hạn sau ttl.
func (s *S3) PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error) {
	u, err := s.public.PresignedGetObject(ctx, s.bucket, key, ttl, nil)
	if err != nil {
		return "", fmt.Errorf("storage: ký link xem: %w", err)
	}
	return u.String(), nil
}

// Exists cho biết ảnh đã tải lên kho và hợp lệ. Tệp quá MaxPhotoBytes hoặc không phải PhotoContentType (người có link
// tải tệp khác lên) bị xóa và coi như chưa tải: không lưu tệp tùy ý của người khác vào kho ảnh.
func (s *S3) Exists(ctx context.Context, key string) (bool, error) {
	info, err := s.internal.StatObject(ctx, s.bucket, key, minio.StatObjectOptions{})
	if err != nil {
		var resp minio.ErrorResponse
		if errors.As(err, &resp) && (resp.Code == minio.NoSuchKey || resp.StatusCode == 404) {
			return false, nil
		}
		return false, fmt.Errorf("storage: kiểm tệp: %w", err)
	}
	if validPhoto(info.Size, info.ContentType) {
		return true, nil
	}
	if err := s.Remove(ctx, key); err != nil {
		return false, err
	}
	return false, nil
}

// validPhoto: tệp tải lên là ảnh JPEG không quá MaxPhotoBytes.
func validPhoto(size int64, contentType string) bool {
	return size > 0 && size <= MaxPhotoBytes && contentType == PhotoContentType
}

// Put ghi tệp do máy chủ tạo (ảnh chữ ký) lên kho. Không gọi trong transaction CSDL.
func (s *S3) Put(ctx context.Context, key string, data []byte, contentType string) error {
	if _, err := s.internal.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)),
		minio.PutObjectOptions{ContentType: contentType}); err != nil {
		return fmt.Errorf("storage: ghi tệp: %w", err)
	}
	return nil
}

// Get đọc nội dung tệp trên kho.
func (s *S3) Get(ctx context.Context, key string) ([]byte, error) {
	obj, err := s.internal.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("storage: mở tệp: %w", err)
	}
	defer func() { _ = obj.Close() }()
	data, err := io.ReadAll(obj)
	if err != nil {
		return nil, fmt.Errorf("storage: đọc tệp: %w", err)
	}
	return data, nil
}

// Remove xóa tệp (dọn ảnh chữ ký khi lưu hợp đồng thất bại).
func (s *S3) Remove(ctx context.Context, key string) error {
	if err := s.internal.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("storage: xóa tệp: %w", err)
	}
	return nil
}
