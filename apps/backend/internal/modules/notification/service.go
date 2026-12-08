package notification

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// MaxList là số thông báo trả tối đa mỗi lần (mới nhất trước).
const MaxList = 200

// Draft là thông báo module khác tạo cho một người dùng.
type Draft struct {
	UserID uuid.UUID
	Type   api.NotificationType
	Title  string
	Body   string
	// Link là đường dẫn màn trên app để mở khi bấm (FN-28: bấm thông báo mở đúng màn); trống là không mở màn nào.
	Link string
}

// Service là nghiệp vụ thông báo. htxID đã qua access.Guard; userID là người đang đăng nhập.
type Service interface {
	List(ctx context.Context, htxID, userID uuid.UUID, unreadOnly bool) (api.NotificationList, error)
	MarkRead(ctx context.Context, htxID, userID uuid.UUID, in api.MarkReadInput) (api.UnreadCount, error)
	UnreadCount(ctx context.Context, htxID, userID uuid.UUID) (int, error)
	// Create thêm thông báo cho người dùng của HTX (dùng từ module nghiệp vụ).
	Create(ctx context.Context, htxID uuid.UUID, n Draft) (api.Notification, error)
}

type service struct {
	repo *repository
	now  func() time.Time
}

var _ Service = (*service)(nil)

func (s *service) List(ctx context.Context, htxID, userID uuid.UUID, unreadOnly bool) (api.NotificationList, error) {
	items, err := s.repo.list(ctx, htxID, userID, unreadOnly, MaxList)
	if err != nil {
		return api.NotificationList{}, err
	}
	n, err := s.repo.unread(ctx, htxID, userID)
	if err != nil {
		return api.NotificationList{}, err
	}
	return api.NotificationList{Items: items, UnreadCount: n}, nil
}

func (s *service) MarkRead(ctx context.Context, htxID, userID uuid.UUID, in api.MarkReadInput) (api.UnreadCount, error) {
	all := in.All != nil && *in.All
	var ids []uuid.UUID
	if in.Ids != nil {
		ids = *in.Ids
	}
	if !all && len(ids) == 0 {
		return api.UnreadCount{}, httpx.InvalidField("ids", "Chọn thông báo cần đánh dấu đã đọc")
	}
	if len(ids) > MaxList {
		return api.UnreadCount{}, httpx.InvalidField("ids", fmt.Sprintf("Tối đa %d thông báo mỗi lần", MaxList))
	}
	if err := s.repo.markRead(ctx, htxID, userID, all, ids, s.now()); err != nil {
		return api.UnreadCount{}, err
	}
	n, err := s.repo.unread(ctx, htxID, userID)
	return api.UnreadCount{UnreadCount: n}, err
}

func (s *service) UnreadCount(ctx context.Context, htxID, userID uuid.UUID) (int, error) {
	return s.repo.unread(ctx, htxID, userID)
}

func (s *service) Create(ctx context.Context, htxID uuid.UUID, n Draft) (api.Notification, error) {
	if !n.Type.Valid() {
		return api.Notification{}, fmt.Errorf("notification: loại %q không hợp lệ", n.Type)
	}
	title := strings.TrimSpace(n.Title)
	if title == "" {
		return api.Notification{}, fmt.Errorf("notification: thiếu tiêu đề")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return api.Notification{}, fmt.Errorf("notification: tạo id: %w", err)
	}
	out := api.Notification{Id: id, Type: n.Type, Title: title, Body: strings.TrimSpace(n.Body), CreatedAt: s.now().UTC()}
	if n.Link != "" {
		out.Link = &n.Link
	}
	return out, s.repo.create(ctx, htxID, n.UserID, out)
}
