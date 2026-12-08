package production

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// Handler là HTTP của module (hợp đồng: api/openapi.yaml, tag plan và diary).
type Handler struct {
	svc Service
}

// Service trả nghiệp vụ cho module khác (báo cáo, QR, hợp đồng ở giai đoạn sau).
func (h *Handler) Service() Service { return h.svc }

// Guards là middleware phân quyền theo module và chống gửi trùng.
type Guards struct {
	// PlanView, PlanEdit: access.Guard.Require(shared.ModulePlan, view|edit).
	PlanView, PlanEdit gin.HandlerFunc
	// DiaryView, DiaryEdit: access.Guard.Require(shared.ModuleDiary, view|edit).
	DiaryView, DiaryEdit gin.HandlerFunc
	// Idempotency: bắt buộc header Idempotency-Key cho route ghi từ mobile.
	Idempotency gin.HandlerFunc
}

// Register đăng ký route.
func (h *Handler) Register(r gin.IRouter, requireUser gin.HandlerFunc, g Guards) {
	pv := r.Group("/v1/plans", requireUser, g.PlanView)
	pv.GET("", h.year)
	pv.GET("/seasons/:id", h.season)
	pv.GET("/land-free", h.landFree)
	pv.GET("/parcel-options", h.parcelOptions)
	pv.GET("/process-options", h.processOptions)
	pv.GET("/process-options/:id", h.processOption)
	pv.GET("/copy-sources", h.copySources)
	pv.GET("/:id", h.plan)

	pe := r.Group("", requireUser, g.PlanEdit, g.Idempotency)
	pe.POST("/v1/plans", write(http.StatusCreated, false, func(c *gin.Context, htxID uuid.UUID, a Actor, _ uuid.UUID, in api.PlanInput) (api.PlanDetail, error) {
		return h.svc.CreatePlan(c.Request.Context(), htxID, a, in)
	}))
	pe.PUT("/v1/plans/seasons/:id", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.HtxSeasonInput) (api.PlanSeasonSummary, error) {
		return h.svc.SaveSeason(c.Request.Context(), htxID, a, id, in)
	}))
	pe.PUT("/v1/plans/:id", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.PlanInput) (api.PlanDetail, error) {
		return h.svc.UpdatePlan(c.Request.Context(), htxID, a, id, in)
	}))
	pe.POST("/v1/plans/:id/remove", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, _ api.ReasonInput) (api.Removed, error) {
		return h.svc.RemovePlan(c.Request.Context(), htxID, a, id)
	}))
	pe.POST("/v1/plans/:id/close", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, _ api.ReasonInput) (api.PlanDetail, error) {
		return h.svc.ClosePlan(c.Request.Context(), htxID, a, id)
	}))
	pe.POST("/v1/process-feedback", write(http.StatusCreated, false, func(c *gin.Context, htxID uuid.UUID, a Actor, _ uuid.UUID, in api.ProcessFeedbackInput) (api.Removed, error) {
		return h.svc.SendFeedback(c.Request.Context(), htxID, a, in)
	}))

	dv := r.Group("", requireUser, g.DiaryView)
	dv.GET("/v1/diary/seasons", h.diarySeasons)
	dv.GET("/v1/diary/plans", h.diaryPlans)
	dv.GET("/v1/diary/plans/:id/steps", h.steps)
	dv.GET("/v1/diary/steps/:id", h.step)
	dv.GET("/v1/harvests/plans", h.harvestPlans)
	dv.GET("/v1/harvests/plans/:id", h.harvest)

	de := r.Group("", requireUser, g.DiaryEdit, g.Idempotency)
	de.POST("/v1/diary/confirmations", write(http.StatusOK, false, func(c *gin.Context, htxID uuid.UUID, a Actor, _ uuid.UUID, in api.ConfirmSteps) (api.ConfirmResult, error) {
		return h.svc.Confirm(c.Request.Context(), htxID, a, in)
	}))
	de.PUT("/v1/diary/steps/:id", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.UpdateDiaryStep) (api.DiaryStep, error) {
		return h.svc.UpdateStep(c.Request.Context(), htxID, a, id, in)
	}))
	de.POST("/v1/diary/steps/:id/unconfirm", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.ReasonInput) (api.DiaryStep, error) {
		return h.svc.Unconfirm(c.Request.Context(), htxID, a, id, in.Reason)
	}))
	de.POST("/v1/diary/steps/:id/photos", write(http.StatusCreated, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.PhotoInput) (api.DiaryPhoto, error) {
		return h.svc.AddPhoto(c.Request.Context(), htxID, a, id, in)
	}))
	de.POST("/v1/harvests", write(http.StatusCreated, false, func(c *gin.Context, htxID uuid.UUID, a Actor, _ uuid.UUID, in api.HarvestInput) (api.HarvestOverview, error) {
		return h.svc.CreateHarvest(c.Request.Context(), htxID, a, in)
	}))
	de.PUT("/v1/harvests/:id", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.HarvestInput) (api.HarvestOverview, error) {
		return h.svc.UpdateHarvest(c.Request.Context(), htxID, a, id, in)
	}))
	de.POST("/v1/harvests/:id/delete", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.ReasonInput) (api.HarvestOverview, error) {
		return h.svc.DeleteHarvest(c.Request.Context(), htxID, a, id, in.Reason)
	}))
	de.POST("/v1/harvests/plans/:id/finish", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, _ api.ReasonInput) (api.HarvestOverview, error) {
		return h.svc.FinishHarvest(c.Request.Context(), htxID, a, id)
	}))

	// Tải ảnh lên kho: gọi lại được nhiều lần, không cần Idempotency-Key.
	up := r.Group("/v1/diary/photos", requireUser, g.DiaryEdit)
	up.POST("/:id/upload-url", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, _ Actor, id uuid.UUID, _ api.ReasonInput) (api.PhotoUpload, error) {
		return h.svc.PhotoUploadURL(c.Request.Context(), htxID, id)
	}))
	up.POST("/:id/uploaded", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, _ Actor, id uuid.UUID, _ api.ReasonInput) (api.DiaryPhoto, error) {
		return h.svc.PhotoUploaded(c.Request.Context(), htxID, id)
	}))
}

// currentHtx trả HTX đã qua guard; thiếu là route quên gắn guard (lỗi hệ thống, không cho qua).
func currentHtx(c *gin.Context) (uuid.UUID, bool) {
	id, ok := access.HtxID(c)
	if !ok {
		_ = c.Error(apperr.New(shared.CodeInternalError))
	}
	return id, ok
}

// write là httpx.Write kèm HTX của guard và vai trò (Quản lý HTX chốt vụ, lập phiếu điều chỉnh).
func write[In, Out any](status int, withID bool, fn func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in In) (Out, error)) gin.HandlerFunc {
	return httpx.Write(status, withID, func(c *gin.Context, actor, id uuid.UUID, in In) (Out, error) {
		htxID, ok := access.HtxID(c)
		if !ok {
			var zero Out
			return zero, apperr.New(shared.CodeInternalError)
		}
		return fn(c, htxID, Actor{ID: actor, Manager: access.IsManager(c)}, id, in)
	})
}

// read gom phần chung của route đọc: HTX, :id (khi cần) và tham số query.
func read[Out any](c *gin.Context, withID bool, parse func(q *httpx.Query), fn func(htxID, id uuid.UUID) (Out, error)) {
	htxID, ok := currentHtx(c)
	if !ok {
		return
	}
	var id uuid.UUID
	if withID {
		if id, ok = httpx.PathID(c); !ok {
			return
		}
	}
	q := &httpx.Query{C: c}
	if parse != nil {
		parse(q)
	}
	if !q.Done() {
		return
	}
	out, err := fn(htxID, id)
	httpx.Respond(c, http.StatusOK, out, err)
}

func (h *Handler) year(c *gin.Context) {
	var year *int
	read(c, false, func(q *httpx.Query) { year = q.Int("year", 2000, 2200) }, func(htxID, _ uuid.UUID) (api.PlanYear, error) {
		return h.svc.Year(c.Request.Context(), htxID, year)
	})
}

func (h *Handler) season(c *gin.Context) {
	read(c, true, nil, func(htxID, id uuid.UUID) (api.PlanSeasonDetail, error) {
		return h.svc.Season(c.Request.Context(), htxID, id)
	})
}

// rangeQuery đọc seasonId, from, to, excludePlanId (bắt buộc trừ excludePlanId).
type rangeQuery struct {
	season, exclude *uuid.UUID
	from, to        *time.Time
}

func (r *rangeQuery) parse(q *httpx.Query) {
	r.season, r.exclude = q.UUID("seasonId"), q.UUID("excludePlanId")
	r.from, r.to = q.Date("from"), q.Date("to")
	q.Need("seasonId", r.season != nil || q.Str("seasonId") != nil)
	q.Need("from", r.from != nil || q.Str("from") != nil)
	q.Need("to", r.to != nil || q.Str("to") != nil)
}

func (h *Handler) landFree(c *gin.Context) {
	var (
		r        rangeQuery
		landType *uuid.UUID
	)
	read(c, false, func(q *httpx.Query) {
		r.parse(q)
		landType = q.UUID("landTypeId")
		q.Need("landTypeId", landType != nil || q.Str("landTypeId") != nil)
	}, func(htxID, _ uuid.UUID) (api.LandFree, error) {
		return h.svc.LandFree(c.Request.Context(), htxID, *r.season, *landType, *r.from, *r.to, r.exclude)
	})
}

func (h *Handler) parcelOptions(c *gin.Context) {
	var r rangeQuery
	read(c, false, r.parse, func(htxID, _ uuid.UUID) (api.PlanParcelOptionList, error) {
		return h.svc.ParcelOptions(c.Request.Context(), htxID, *r.season, *r.from, *r.to, r.exclude)
	})
}

func (h *Handler) processOptions(c *gin.Context) {
	var variety *uuid.UUID
	read(c, false, func(q *httpx.Query) {
		variety = q.UUID("varietyId")
		q.Need("varietyId", variety != nil || q.Str("varietyId") != nil)
	}, func(_, _ uuid.UUID) (api.PlanProcessOptionList, error) {
		return h.svc.ProcessOptions(c.Request.Context(), *variety)
	})
}

func (h *Handler) processOption(c *gin.Context) {
	read(c, true, nil, func(_, id uuid.UUID) (api.ProcessDetail, error) {
		return h.svc.ProcessOption(c.Request.Context(), id)
	})
}

func (h *Handler) copySources(c *gin.Context) {
	var season *uuid.UUID
	read(c, false, func(q *httpx.Query) {
		season = q.UUID("seasonId")
		q.Need("seasonId", season != nil || q.Str("seasonId") != nil)
	}, func(htxID, _ uuid.UUID) (api.PlanDetailList, error) {
		return h.svc.CopySources(c.Request.Context(), htxID, *season)
	})
}

func (h *Handler) plan(c *gin.Context) {
	read(c, true, nil, func(htxID, id uuid.UUID) (api.PlanDetail, error) {
		return h.svc.GetPlan(c.Request.Context(), htxID, id)
	})
}

func (h *Handler) diarySeasons(c *gin.Context) {
	var year *int
	read(c, false, func(q *httpx.Query) { year = q.Int("year", 2000, 2200) }, func(htxID, _ uuid.UUID) (api.DiarySeasonList, error) {
		return h.svc.DiarySeasons(c.Request.Context(), htxID, year)
	})
}

func (h *Handler) diaryPlans(c *gin.Context) {
	var season *uuid.UUID
	read(c, false, func(q *httpx.Query) {
		season = q.UUID("seasonId")
		q.Need("seasonId", season != nil || q.Str("seasonId") != nil)
	}, func(htxID, _ uuid.UUID) (api.PlanSummaryList, error) {
		return h.svc.DiaryPlans(c.Request.Context(), htxID, *season)
	})
}

func (h *Handler) steps(c *gin.Context) {
	read(c, true, nil, func(htxID, id uuid.UUID) (api.DiaryStepList, error) {
		return h.svc.Steps(c.Request.Context(), htxID, id)
	})
}

func (h *Handler) step(c *gin.Context) {
	read(c, true, nil, func(htxID, id uuid.UUID) (api.DiaryStepDetail, error) {
		return h.svc.Step(c.Request.Context(), htxID, id)
	})
}

func (h *Handler) harvestPlans(c *gin.Context) {
	read(c, false, nil, func(htxID, _ uuid.UUID) (api.PlanSummaryList, error) {
		return h.svc.HarvestPlans(c.Request.Context(), htxID)
	})
}

func (h *Handler) harvest(c *gin.Context) {
	read(c, true, nil, func(htxID, id uuid.UUID) (api.HarvestOverview, error) {
		return h.svc.Harvest(c.Request.Context(), htxID, id)
	})
}
