package storage

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/config"
)

// Ảnh nhận được khi báo đã tải: JPEG, không rỗng, không quá MaxPhotoBytes.
func TestValidPhoto(t *testing.T) {
	cases := []struct {
		size int64
		typ  string
		want bool
	}{
		{1 << 20, "image/jpeg", true},
		{MaxPhotoBytes, "image/jpeg", true},
		{MaxPhotoBytes + 1, "image/jpeg", false},
		{0, "image/jpeg", false},
		{1 << 20, "text/html", false},
		{1 << 20, "application/octet-stream", false},
		{1 << 20, "", false},
	}
	for _, c := range cases {
		if got := validPhoto(c.size, c.typ); got != c.want {
			t.Errorf("validPhoto(%d, %q) = %v, muốn %v", c.size, c.typ, got, c.want)
		}
	}
}

// fakeS3 là kho S3 tối thiểu trong tiến trình (PUT, PUT chép, HEAD, DELETE theo đường dẫn /bucket/khóa), không kiểm
// chữ ký: đủ để chạy S3 thật của package qua minio-go.
type fakeS3 struct {
	mu   sync.Mutex
	objs map[string]fakeObj
}

type fakeObj struct {
	data []byte
	typ  string
}

func etagOf(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b))[:32] }

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	path := r.URL.Path
	switch r.Method {
	case http.MethodPut:
		if src := r.Header.Get("X-Amz-Copy-Source"); src != "" {
			src, _ = url.PathUnescape(src)
			o, ok := f.objs["/"+strings.TrimPrefix(src, "/")]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				_, _ = io.WriteString(w, `<Error><Code>NoSuchKey</Code></Error>`)
				return
			}
			if m := strings.Trim(r.Header.Get("X-Amz-Copy-Source-If-Match"), `"`); m != "" && m != etagOf(o.data) {
				w.WriteHeader(http.StatusPreconditionFailed)
				_, _ = io.WriteString(w, `<Error><Code>PreconditionFailed</Code></Error>`)
				return
			}
			f.objs[path] = o
			_, _ = fmt.Fprintf(w, `<CopyObjectResult><ETag>"%s"</ETag><LastModified>%s</LastModified></CopyObjectResult>`,
				etagOf(o.data), time.Now().UTC().Format(time.RFC3339))
			return
		}
		b, _ := io.ReadAll(r.Body)
		f.objs[path] = fakeObj{data: b, typ: r.Header.Get("Content-Type")}
		w.Header().Set("ETag", `"`+etagOf(b)+`"`)
	case http.MethodHead:
		o, ok := f.objs[path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(o.data)))
		w.Header().Set("Content-Type", o.typ)
		w.Header().Set("ETag", `"`+etagOf(o.data)+`"`)
		w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
	case http.MethodDelete:
		delete(f.objs, path)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (f *fakeS3) get(key string) ([]byte, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, ok := f.objs["/htx-photos/"+key]
	return o.data, ok
}

func newFakeStore(t *testing.T) (*S3, *fakeS3) {
	t.Helper()
	fake := &fakeS3{objs: map[string]fakeObj{}}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(config.Storage{Endpoint: u, PublicEndpoint: u, Bucket: "htx-photos", Region: "us-east-1",
		AccessKey: "khoa", SecretKey: "bi-mat-thu"})
	if err != nil {
		t.Fatal(err)
	}
	return s, fake
}

func putPhoto(t *testing.T, link string, data []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPut, link, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", PhotoContentType)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("PUT ảnh: %d", res.StatusCode)
	}
}

// Lỗi đã sửa: link tải ảnh ký trước khi ảnh được báo đã lên kho vẫn còn hạn (15 phút) và ghi thẳng vào khóa của ảnh,
// nên ai giữ link thay được ảnh minh chứng sau khi đã đánh dấu. Nay link chỉ ghi vào khóa tạm, Exists mới chép sang.
func TestUploadLinkCannotReplaceUploadedPhoto(t *testing.T) {
	ctx := t.Context()
	s, fake := newFakeStore(t)
	const key = "htx/a/diary/anh.jpg"
	link, err := s.PresignPut(ctx, key, 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	// Chưa tải: chưa có ảnh.
	if ok, err := s.Exists(ctx, key); err != nil || ok {
		t.Fatalf("chưa tải: ok=%v err=%v", ok, err)
	}
	first := []byte("anh-that")
	putPhoto(t, link, first)
	if _, ok := fake.get(key); ok {
		t.Fatal("link ghi thẳng vào khóa của ảnh")
	}
	if ok, err := s.Exists(ctx, key); err != nil || !ok {
		t.Fatalf("đã tải: ok=%v err=%v", ok, err)
	}
	if got, _ := fake.get(key); !bytes.Equal(got, first) {
		t.Fatalf("ảnh sau khi chuyển = %q", got)
	}
	if _, ok := fake.get(uploadKey(key)); ok {
		t.Error("còn tệp ở khóa tạm sau khi chuyển")
	}
	// Gọi lại (app mất phản hồi): vẫn có ảnh.
	if ok, err := s.Exists(ctx, key); err != nil || !ok {
		t.Fatalf("gọi lại: ok=%v err=%v", ok, err)
	}
	// Link cũ còn hạn, PUT tệp khác sau khi ảnh đã được đánh dấu: ảnh minh chứng giữ nguyên.
	putPhoto(t, link, []byte("anh-thay"))
	if got, _ := fake.get(key); !bytes.Equal(got, first) {
		t.Fatalf("ảnh minh chứng bị thay: %q", got)
	}
}

// Tệp ở khóa tạm không phải ảnh JPEG bị xóa, không chép sang khóa của ảnh.
func TestInvalidUploadNotPromoted(t *testing.T) {
	ctx := t.Context()
	s, fake := newFakeStore(t)
	const key = "htx/a/task/anh.jpg"
	fake.objs["/htx-photos/"+uploadKey(key)] = fakeObj{data: []byte("<html>"), typ: "text/html"}
	if ok, err := s.Exists(ctx, key); err != nil || ok {
		t.Fatalf("tệp sai kiểu: ok=%v err=%v", ok, err)
	}
	if _, ok := fake.get(uploadKey(key)); ok {
		t.Error("tệp sai kiểu chưa bị xóa")
	}
	if _, ok := fake.get(key); ok {
		t.Error("tệp sai kiểu được chép sang khóa của ảnh")
	}
}
