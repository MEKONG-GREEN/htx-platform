package weather

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// Handler nhận request HTTP và gọi Service.
type Handler struct {
	svc Service
}

// Register đăng ký /v1/weather (hợp đồng: api/openapi.yaml, tag weather). member là access.Guard.RequireMember(view).
func (h *Handler) Register(r gin.IRouter, requireUser, member gin.HandlerFunc) {
	g := r.Group("/v1/weather", requireUser, member)
	g.GET("/month", h.month)
	g.GET("/day", h.day)
}

func (h *Handler) month(c *gin.Context) {
	htxID, ok := access.HtxID(c)
	if !ok {
		_ = c.Error(apperr.New(shared.CodeInternalError))
		return
	}
	year, err1 := strconv.Atoi(c.Query("year"))
	month, err2 := strconv.Atoi(c.Query("month"))
	if err1 != nil || err2 != nil {
		_ = c.Error(httpx.InvalidField("month", "Tháng không hợp lệ"))
		return
	}
	res, err := h.svc.Month(c.Request.Context(), htxID, year, time.Month(month))
	httpx.Respond(c, http.StatusOK, res, err)
}

func (h *Handler) day(c *gin.Context) {
	htxID, ok := access.HtxID(c)
	if !ok {
		_ = c.Error(apperr.New(shared.CodeInternalError))
		return
	}
	date, err := time.Parse(time.DateOnly, c.Query("date"))
	if err != nil {
		_ = c.Error(httpx.InvalidField("date", "Ngày không hợp lệ"))
		return
	}
	res, err := h.svc.Day(c.Request.Context(), htxID, date)
	httpx.Respond(c, http.StatusOK, res, err)
}
