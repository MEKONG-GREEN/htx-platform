package report

import (
	"context"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// Service là nghiệp vụ báo cáo (FN-30).
type Service interface {
	Seasons(ctx context.Context, htxID uuid.UUID) (api.ReportSeasons, error)
	Sowing(ctx context.Context, htxID uuid.UUID, f Filter) (api.SowingReport, error)
	SowingRemind(ctx context.Context, htxID uuid.UUID, in api.SowingRemindInput) (api.SowingRemindResult, error)
	Diary(ctx context.Context, htxID uuid.UUID, f Filter) (api.DiaryReport, error)
	Yield(ctx context.Context, htxID uuid.UUID, f Filter) (api.YieldReport, error)
	Straw(ctx context.Context, htxID uuid.UUID, f Filter) (api.StrawReport, error)
	Sales(ctx context.Context, htxID uuid.UUID, year *int, seasonID *uuid.UUID) (api.SalesReport, error)
	Ledger(ctx context.Context, htxID uuid.UUID, f Filter) (api.LedgerReport, error)
	SeasonStats(ctx context.Context, htxID uuid.UUID, f Filter) (api.SeasonStatsReport, error)
	Mechanization(ctx context.Context, htxID uuid.UUID, f Filter) (api.MechanizationReport, error)
	Export(ctx context.Context, htxID uuid.UUID, f Filter) ([]byte, string, error)
}

func (s *service) Seasons(ctx context.Context, htxID uuid.UUID) (api.ReportSeasons, error) {
	return s.seasons.ReportSeasons(ctx, htxID)
}

// Handler là HTTP của module (hợp đồng: api/openapi.yaml, tag report).
type Handler struct {
	svc Service
}

// Service trả nghiệp vụ cho module khác.
func (h *Handler) Service() Service { return h.svc }

// Guards là middleware phân quyền và chống gửi trùng.
type Guards struct {
	// View: access.Guard.Require(shared.ModuleReport, view).
	View gin.HandlerFunc
	// Idempotency: bắt buộc header Idempotency-Key cho route ghi từ mobile.
	Idempotency gin.HandlerFunc
}

// Register đăng ký route.
func (h *Handler) Register(r gin.IRouter, requireUser gin.HandlerFunc, g Guards) {
	v := r.Group("/v1/reports", requireUser, g.View)
	v.GET("/seasons", func(c *gin.Context) {
		read(c, nil, func(htxID uuid.UUID) (api.ReportSeasons, error) { return h.svc.Seasons(c.Request.Context(), htxID) })
	})
	v.GET("/sowing", filtered(h.svc.Sowing))
	v.GET("/diary", filtered(h.svc.Diary))
	v.GET("/yield", filtered(h.svc.Yield))
	v.GET("/straw", filtered(h.svc.Straw))
	v.GET("/ledger", filtered(h.svc.Ledger))
	v.GET("/season-stats", filtered(h.svc.SeasonStats))
	v.GET("/mechanization", filtered(h.svc.Mechanization))
	v.GET("/sales", h.sales)
	v.GET("/export", h.export)

	// "Gửi nhắc lại" chỉ gửi thông báo, người xem báo cáo được dùng (FN-30 B2).
	e := r.Group("/v1/reports", requireUser, g.View, g.Idempotency)
	e.POST("/sowing/remind", httpx.Write(http.StatusOK, false, func(c *gin.Context, _, _ uuid.UUID, in api.SowingRemindInput) (api.SowingRemindResult, error) {
		htxID, ok := access.HtxID(c)
		if !ok {
			return api.SowingRemindResult{}, apperr.New(shared.CodeInternalError)
		}
		return h.svc.SowingRemind(c.Request.Context(), htxID, in)
	}))
}

func read[Out any](c *gin.Context, parse func(q *httpx.Query), fn func(htxID uuid.UUID) (Out, error)) {
	htxID, ok := access.HtxID(c)
	if !ok {
		_ = c.Error(apperr.New(shared.CodeInternalError))
		return
	}
	q := &httpx.Query{C: c}
	if parse != nil {
		parse(q)
	}
	if !q.Done() {
		return
	}
	out, err := fn(htxID)
	httpx.Respond(c, http.StatusOK, out, err)
}

func parseFilter(q *httpx.Query) Filter {
	return Filter{SeasonID: q.UUID("seasonId"), VarietyID: q.UUID("varietyId"), StaffID: q.UUID("staffId")}
}

func filtered[Out any](fn func(ctx context.Context, htxID uuid.UUID, f Filter) (Out, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		var f Filter
		read(c, func(q *httpx.Query) { f = parseFilter(q) }, func(htxID uuid.UUID) (Out, error) {
			return fn(c.Request.Context(), htxID, f)
		})
	}
}

func (h *Handler) sales(c *gin.Context) {
	var (
		year   *int
		season *uuid.UUID
	)
	read(c, func(q *httpx.Query) { year, season = q.Int("year", 2000, 2100), q.UUID("seasonId") }, func(htxID uuid.UUID) (api.SalesReport, error) {
		return h.svc.Sales(c.Request.Context(), htxID, year, season)
	})
}

const xlsxType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

func (h *Handler) export(c *gin.Context) {
	htxID, ok := access.HtxID(c)
	if !ok {
		_ = c.Error(apperr.New(shared.CodeInternalError))
		return
	}
	q := &httpx.Query{C: c}
	f := Filter{SeasonID: q.UUID("seasonId")}
	if !q.Done() {
		return
	}
	file, name, err := h.svc.Export(c.Request.Context(), htxID, f)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	c.Data(http.StatusOK, xlsxType, file)
}
