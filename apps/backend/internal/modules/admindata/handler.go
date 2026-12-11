package admindata

import (
	"context"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// Service là nghiệp vụ của module (chỉ Admin nền tảng).
type Service interface {
	Table(ctx context.Context, key api.AdminDataSectionKey, f Filter, page, pageSize int) (api.AdminDataTable, error)
	Export(ctx context.Context, actor uuid.UUID, key api.AdminDataSectionKey, format ExportFormat, f Filter) ([]byte, string, error)
	DiaryGroups(ctx context.Context, f Filter) (api.AdminDiaryGroups, error)
	DiaryStep(ctx context.Context, actor, id uuid.UUID) (api.AdminDiaryStep, error)
	RequestReview(ctx context.Context, actor uuid.UUID, in api.ReviewRequestInput) (api.ReviewRequest, error)
	Completeness(ctx context.Context, seasonID *uuid.UUID) (api.Completeness, error)
	Dashboard(ctx context.Context) (api.AdminDashboard, error)
	Overview(ctx context.Context, htxID uuid.UUID) (api.HtxOverview, error)
	Feedback(ctx context.Context, status *api.FeedbackStatus, page, pageSize int) (api.FeedbackList, error)
	FeedbackSeen(ctx context.Context, id uuid.UUID) (api.Feedback, error)
}

var _ Service = (*service)(nil)

// Handler là HTTP của module (hợp đồng: api/openapi.yaml, tag admin-data).
type Handler struct {
	svc Service
}

// Register đăng ký route. requireAdmin chỉ cho Admin nền tảng đang hoạt động. Không có route sửa dữ liệu HTX (FN-31
// BR-01, AC-01): route ghi duy nhất là yêu cầu xem lại và đánh dấu đã xem góp ý.
func (h *Handler) Register(r gin.IRouter, requireUser, requireAdmin gin.HandlerFunc) {
	a := r.Group("/v1/admin", requireUser, requireAdmin)
	a.GET("/data/diary/groups", h.diaryGroups)
	// "/data/diary/export" phải khai tường minh: nếu không gin khớp vào /data/diary/:id (id = "export") và trả 404.
	a.GET("/data/diary/export", func(c *gin.Context) { h.exportSection(c, api.AdminDataSectionKeyDiary) })
	a.GET("/data/diary/:id", h.diaryStep)
	a.GET("/data/:section", h.table)
	a.GET("/data/:section/export", func(c *gin.Context) { h.exportSection(c, sectionParam(c)) })
	a.POST("/data/reviews", httpx.Write(http.StatusCreated, false, func(c *gin.Context, actor, _ uuid.UUID, in api.ReviewRequestInput) (api.ReviewRequest, error) {
		return h.svc.RequestReview(c.Request.Context(), actor, in)
	}))
	a.GET("/completeness", func(c *gin.Context) {
		q := &httpx.Query{C: c}
		season := q.UUID("seasonId")
		if !q.Done() {
			return
		}
		out, err := h.svc.Completeness(c.Request.Context(), season)
		httpx.Respond(c, http.StatusOK, out, err)
	})
	a.GET("/dashboard", func(c *gin.Context) {
		out, err := h.svc.Dashboard(c.Request.Context())
		httpx.Respond(c, http.StatusOK, out, err)
	})
	a.GET("/htx/:id/overview", func(c *gin.Context) {
		id, ok := httpx.PathID(c)
		if !ok {
			return
		}
		out, err := h.svc.Overview(c.Request.Context(), id)
		httpx.Respond(c, http.StatusOK, out, err)
	})
	a.GET("/process-feedback", func(c *gin.Context) {
		q := &httpx.Query{C: c}
		status := httpx.Enum[api.FeedbackStatus](q, "status")
		page, size := httpx.Paging(q.Page())
		if !q.Done() {
			return
		}
		out, err := h.svc.Feedback(c.Request.Context(), status, page, size)
		httpx.Respond(c, http.StatusOK, out, err)
	})
	a.POST("/process-feedback/:id/seen", func(c *gin.Context) {
		id, ok := httpx.PathID(c)
		if !ok {
			return
		}
		out, err := h.svc.FeedbackSeen(c.Request.Context(), id)
		httpx.Respond(c, http.StatusOK, out, err)
	})
}

func parseFilter(q *httpx.Query) Filter {
	f := Filter{HtxID: q.UUID("htxId"), SeasonID: q.UUID("seasonId"), CropID: q.UUID("cropId"), LivestockID: q.UUID("livestockId"), PlanID: q.UUID("planId"),
		Group: q.Str("group"), Flag: q.Str("flag"), From: q.Date("from"), To: q.Date("to"), Q: q.Str("q")}
	if t := q.Str("tab"); t != nil {
		f.Tab = *t
	}
	return f
}

// sectionParam đọc mục trên đường dẫn; mục không có thì service trả NOT_FOUND.
func sectionParam(c *gin.Context) api.AdminDataSectionKey {
	return api.AdminDataSectionKey(c.Param("section"))
}

func (h *Handler) table(c *gin.Context) {
	q := &httpx.Query{C: c}
	key := sectionParam(c)
	f := parseFilter(q)
	page, size := httpx.Paging(q.Page())
	if !q.Done() {
		return
	}
	out, err := h.svc.Table(c.Request.Context(), key, f, page, size)
	httpx.Respond(c, http.StatusOK, out, err)
}

const xlsxType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// exportSection xuất tệp của mục key theo bộ lọc trên query.
func (h *Handler) exportSection(c *gin.Context, key api.AdminDataSectionKey) {
	actor, ok := httpx.Actor(c)
	if !ok {
		return
	}
	q := &httpx.Query{C: c}
	f := parseFilter(q)
	format := ExportFormat("")
	if v := q.Str("format"); v != nil {
		format = ExportFormat(*v)
	}
	q.Need("format", format == FormatXLSX || format == FormatCSV)
	if !q.Done() {
		return
	}
	file, name, err := h.svc.Export(c.Request.Context(), actor, key, format, f)
	if err != nil {
		_ = c.Error(err)
		return
	}
	ctype := xlsxType
	if format == FormatCSV {
		ctype = "text/csv; charset=utf-8"
	}
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	c.Data(http.StatusOK, ctype, file)
}

func (h *Handler) diaryGroups(c *gin.Context) {
	q := &httpx.Query{C: c}
	f := parseFilter(q)
	if !q.Done() {
		return
	}
	out, err := h.svc.DiaryGroups(c.Request.Context(), f)
	httpx.Respond(c, http.StatusOK, out, err)
}

func (h *Handler) diaryStep(c *gin.Context) {
	actor, ok := httpx.Actor(c)
	if !ok {
		return
	}
	id, ok := httpx.PathID(c)
	if !ok {
		return
	}
	out, err := h.svc.DiaryStep(c.Request.Context(), actor, id)
	httpx.Respond(c, http.StatusOK, out, err)
}
