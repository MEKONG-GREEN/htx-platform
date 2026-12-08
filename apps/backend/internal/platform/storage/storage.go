// Package storage là kho ảnh S3/MinIO (G4-11): link ký sẵn để app tải ảnh lên và xem ảnh trực tiếp. Ảnh do máy chủ
// tạo (ảnh chữ ký hợp đồng, G6-24) thì máy chủ ghi, đọc trực tiếp qua Put, Get.
package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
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

// PresignPut trả link PUT tệp lên key, hết hạn sau ttl.
func (s *S3) PresignPut(ctx context.Context, key string, ttl time.Duration) (string, error) {
	u, err := s.public.PresignedPutObject(ctx, s.bucket, key, ttl)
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

// Exists cho biết tệp đã có trên kho.
func (s *S3) Exists(ctx context.Context, key string) (bool, error) {
	_, err := s.internal.StatObject(ctx, s.bucket, key, minio.StatObjectOptions{})
	if err == nil {
		return true, nil
	}
	var resp minio.ErrorResponse
	if errors.As(err, &resp) && (resp.Code == minio.NoSuchKey || resp.StatusCode == 404) {
		return false, nil
	}
	return false, fmt.Errorf("storage: kiểm tệp: %w", err)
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
