package task

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// Actor là người thao tác: Manager là Quản lý HTX; Level là quyền thực tế trên module Công việc.
type Actor struct {
	ID      uuid.UUID
	Manager bool
	Level   shared.PermissionLevel
}

func (a Actor) canView() bool { return a.Level == shared.LevelView || a.Level == shared.LevelEdit }
func (a Actor) canEdit() bool { return a.Level == shared.LevelEdit }

// Filter là bộ lọc DSGiaoViec.
type Filter struct {
	Q   *string
	Tab *api.TaskTab
}

// Service là nghiệp vụ giao việc. htxID đã qua access.Guard (module task).
type Service interface {
	List(ctx context.Context, htxID uuid.UUID, f Filter) (api.TaskList, error)
	Mine(ctx context.Context, htxID uuid.UUID, actor Actor) (api.TaskList, error)
	Options(ctx context.Context, htxID uuid.UUID) (api.TaskOptions, error)
	Get(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID) (api.Task, error)
	Create(ctx context.Context, htxID uuid.UUID, actor Actor, in api.TaskInput) (api.Task, error)
	Update(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.TaskInput) (api.Task, error)
	Cancel(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID) (api.Task, error)
	Review(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.TaskReviewInput) (api.Task, error)
	Receive(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID) (api.Task, error)
	AddPhoto(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.PhotoInput) (api.TaskPhoto, error)
	PhotoUploadURL(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID) (api.TaskPhotoUpload, error)
	PhotoUploaded(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID) (api.TaskPhoto, error)
	Submit(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.TaskResultInput) (api.Task, error)

	// Reminders nhắc trước hạn 1 ngày và báo quá hạn (FN-25 B3, G7-10); chạy định kỳ, không gửi trùng.
	Reminders(ctx context.Context) error
}

type service struct {
	repo   *repository
	staff  Staff
	plans  Plans
	notify Notifier
	store  Storage
	logger *slog.Logger
	now    func() time.Time
}

var _ Service = (*service)(nil)

const (
	maxPhotos = 5
	urlTTL    = 15 * time.Minute
	listLimit = 200
)

var openStatuses = []string{string(api.TaskStatusNew), string(api.TaskStatusReceived), string(api.TaskStatusInProgress)}

// overdue: hạn trước hôm nay mà việc chưa Chờ duyệt, Đã duyệt, Đã hủy (BR-01).
func overdue(t row, today time.Time) bool {
	return slices.Contains(openStatuses, t.status) && day(t.dueOn).Before(today)
}

// --- người nhận ---

// people là cán bộ có tài khoản và tổ của HTX, đọc qua module Cán bộ HTX.
type people struct {
	staffName  map[uuid.UUID]string
	staffUser  map[uuid.UUID]uuid.UUID
	teams      map[uuid.UUID]api.Team
	teamOrder  []uuid.UUID
	staffOrder []uuid.UUID
}

func (s *service) people(ctx context.Context, htxID uuid.UUID) (people, error) {
	p := people{staffName: map[uuid.UUID]string{}, teams: map[uuid.UUID]api.Team{}}
	opts, err := s.staff.Options(ctx, htxID)
	if err != nil {
		return p, err
	}
	teams, err := s.staff.Teams(ctx, htxID)
	if err != nil {
		return p, err
	}
	ids := make([]uuid.UUID, 0, len(opts.Items))
	for _, o := range opts.Items {
		p.staffName[o.Id] = o.FullName
		p.staffOrder = append(p.staffOrder, o.Id)
		ids = append(ids, o.Id)
	}
	for _, t := range teams.Items {
		p.teams[t.Id] = t
		p.teamOrder = append(p.teamOrder, t.Id)
		for _, m := range members(t) {
			if !slices.Contains(ids, m) {
				ids = append(ids, m)
			}
		}
	}
	if p.staffUser, err = s.staff.UserIDs(ctx, htxID, ids); err != nil {
		return p, err
	}
	return p, nil
}

// members là tổ trưởng và thành viên của tổ.
func members(t api.Team) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(t.Members)+1)
	if t.Leader != nil {
		out = append(out, t.Leader.Id)
	}
	for _, m := range t.Members {
		if !slices.Contains(out, m.Id) {
			out = append(out, m.Id)
		}
	}
	return out
}

// active trả cán bộ đang hoạt động (có trong Options).
func (p people) active(id uuid.UUID) bool { _, ok := p.staffName[id]; return ok }

// teamUsers trả tài khoản của thành viên đang hoạt động của tổ.
func (p people) teamUsers(teamID uuid.UUID) []uuid.UUID {
	var out []uuid.UUID
	for _, m := range members(p.teams[teamID]) {
		if u, ok := p.staffUser[m]; ok && p.active(m) && !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	return out
}

// recipients trả tài khoản người nhận việc.
func (p people) recipients(t row) []uuid.UUID {
	if t.staffID != nil {
		if u, ok := p.staffUser[*t.staffID]; ok {
			return []uuid.UUID{u}
		}
		return nil
	}
	if t.teamID != nil {
		return p.teamUsers(*t.teamID)
	}
	return nil
}

// isRecipient: người dùng là cán bộ được giao hoặc thành viên tổ được giao.
func (p people) isRecipient(t row, user uuid.UUID) bool {
	return slices.Contains(p.recipients(t), user)
}

// mine trả hồ sơ cán bộ và các tổ của người dùng.
func (p people) mine(user uuid.UUID) (staffIDs, teamIDs []uuid.UUID) {
	for sid, u := range p.staffUser {
		if u == user && p.active(sid) {
			staffIDs = append(staffIDs, sid)
		}
	}
	for _, tid := range p.teamOrder {
		if slices.Contains(p.teamUsers(tid), user) {
			teamIDs = append(teamIDs, tid)
		}
	}
	return staffIDs, teamIDs
}

// --- đọc ---

func summary(t row, today time.Time) api.TaskSummary {
	return api.TaskSummary{Id: t.id, Title: t.title, RecipientName: t.recipient, IsTeam: t.teamID != nil, DueOn: date(t.dueOn),
		Priority: api.TaskPriority(t.priority), ResultKind: api.TaskResultKind(t.resultKind), Status: api.TaskStatus(t.status),
		Overdue: overdue(t, today)}
}

// List: DSGiaoViec (B1) theo tab (G7-03).
func (s *service) List(ctx context.Context, htxID uuid.UUID, f Filter) (api.TaskList, error) {
	today := vnToday(s.now())
	where, args := "", []any{}
	if f.Q != nil && strings.TrimSpace(*f.Q) != "" {
		args = append(args, httpx.LikePattern(f.Q))
		where = fmt.Sprintf(` AND (title ILIKE $%d OR recipient_name ILIKE $%d)`, len(args)+1, len(args)+1)
	}
	rows, err := list(ctx, s.repo.pool, htxID, where+` ORDER BY due_on, created_at`, args...)
	if err != nil {
		return api.TaskList{}, err
	}
	tab := api.TaskTabActive
	if f.Tab != nil {
		tab = *f.Tab
	}
	out := api.TaskList{Items: []api.TaskSummary{}}
	var done []api.TaskSummary
	for _, t := range rows {
		sm := summary(t, today)
		var in api.TaskTab
		switch {
		case t.status == string(api.TaskStatusApproved) || t.status == string(api.TaskStatusCancelled):
			in = api.TaskTabDone
			out.Counts.Done++
		case sm.Overdue:
			in = api.TaskTabOverdue
			out.Counts.Overdue++
		default:
			in = api.TaskTabActive
			out.Counts.Active++
		}
		if in != tab {
			continue
		}
		if in == api.TaskTabDone {
			done = append(done, sm)
			continue
		}
		if len(out.Items) < listLimit {
			out.Items = append(out.Items, sm)
		}
	}
	// Tab Xong: mới nhất trước.
	slices.Reverse(done)
	if len(done) > listLimit {
		done = done[:listLimit]
	}
	out.Items = append(out.Items, done...)
	return out, nil
}

// Mine: "Việc của bạn" trên trang chủ: việc giao cho mình hoặc tổ của mình chưa duyệt, chưa hủy.
func (s *service) Mine(ctx context.Context, htxID uuid.UUID, actor Actor) (api.TaskList, error) {
	p, err := s.people(ctx, htxID)
	if err != nil {
		return api.TaskList{}, err
	}
	staffIDs, teamIDs := p.mine(actor.ID)
	out := api.TaskList{Items: []api.TaskSummary{}}
	if len(staffIDs) == 0 && len(teamIDs) == 0 {
		return out, nil
	}
	rows, err := list(ctx, s.repo.pool, htxID, ` AND (staff_id = ANY($2) OR team_id = ANY($3)) AND status <> ALL($4) ORDER BY due_on, created_at LIMIT $5`,
		staffIDs, teamIDs, []string{string(api.TaskStatusApproved), string(api.TaskStatusCancelled)}, listLimit)
	if err != nil {
		return api.TaskList{}, err
	}
	today := vnToday(s.now())
	for _, t := range rows {
		sm := summary(t, today)
		if sm.Overdue {
			out.Counts.Overdue++
		} else {
			out.Counts.Active++
		}
		out.Items = append(out.Items, sm)
	}
	return out, nil
}

var seasonNames = map[api.SeasonKind]string{
	api.SeasonKindWinterSpring: "Đông Xuân",
	api.SeasonKindSummerAutumn: "Hè Thu",
	api.SeasonKindAutumnWinter: "Thu Đông",
	api.SeasonKindWholeYear:    "Cả năm",
}

func planName(p api.PlanOption) string { return strings.TrimSpace(p.CropName + " " + p.VarietyName) }

// Options: cán bộ có tài khoản, tổ có thành viên có tài khoản (G7-02), kế hoạch chưa đóng và các bước (G7-05).
func (s *service) Options(ctx context.Context, htxID uuid.UUID) (api.TaskOptions, error) {
	p, err := s.people(ctx, htxID)
	if err != nil {
		return api.TaskOptions{}, err
	}
	out := api.TaskOptions{Staff: []api.TaskStaffOption{}, Teams: []api.TaskTeamOption{}, Plans: []api.TaskPlanOption{}}
	for _, id := range p.staffOrder {
		if _, ok := p.staffUser[id]; !ok {
			continue
		}
		var names []string
		for _, tid := range p.teamOrder {
			if slices.Contains(members(p.teams[tid]), id) {
				names = append(names, p.teams[tid].Name)
			}
		}
		out.Staff = append(out.Staff, api.TaskStaffOption{Id: id, FullName: p.staffName[id], Teams: strings.Join(names, ", ")})
	}
	for _, tid := range p.teamOrder {
		if n := len(p.teamUsers(tid)); n > 0 {
			out.Teams = append(out.Teams, api.TaskTeamOption{Id: tid, Name: p.teams[tid].Name, MemberCount: n})
		}
	}
	plans, err := s.plans.MaterialPlans(ctx, htxID, false)
	if err != nil {
		return api.TaskOptions{}, err
	}
	for _, pl := range plans {
		o := api.TaskPlanOption{Id: pl.Id, Label: fmt.Sprintf("%s · %s %d", planName(pl), seasonNames[pl.SeasonKind], pl.SeasonYear),
			Steps: make([]api.TaskStepOption, 0, len(pl.Steps))}
		for _, st := range pl.Steps {
			o.Steps = append(o.Steps, api.TaskStepOption{Id: st.Id, Position: st.Position, Name: st.Name})
		}
		out.Plans = append(out.Plans, o)
	}
	return out, nil
}

// canManage: Quản lý HTX, hoặc người giao có quyền Nhập (Cán bộ HTX duyệt việc mình giao, ma trận quyền IX.2).
func canManage(t row, a Actor) bool { return a.canEdit() && (a.Manager || t.createdBy == a.ID) }

// Get: ChiTietViec; người có quyền Xem module hoặc người nhận việc. Người khác nhận NOT_FOUND.
func (s *service) Get(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID) (api.Task, error) {
	t, err := load(ctx, s.repo.pool, htxID, id, false)
	if err != nil {
		return api.Task{}, err
	}
	p, err := s.people(ctx, htxID)
	if err != nil {
		return api.Task{}, err
	}
	return s.view(ctx, htxID, actor, p, t)
}

func (s *service) view(ctx context.Context, htxID uuid.UUID, actor Actor, p people, t row) (api.Task, error) {
	recipient := p.isRecipient(t, actor.ID)
	if !actor.canView() && !recipient {
		return api.Task{}, apperr.New(shared.CodeNotFound)
	}
	ids := []uuid.UUID{t.createdBy}
	if t.submittedBy != nil {
		ids = append(ids, *t.submittedBy)
	}
	names, err := userNames(ctx, s.repo.pool, ids)
	if err != nil {
		return api.Task{}, err
	}
	out := api.Task{Id: t.id, Title: t.title, Requirement: t.requirement, StaffId: t.staffID, TeamId: t.teamID, RecipientName: t.recipient,
		IsTeam: t.teamID != nil, DueOn: date(t.dueOn), Priority: api.TaskPriority(t.priority), ResultKind: api.TaskResultKind(t.resultKind),
		PlanId: t.planID, StepId: t.stepID, StepLabel: t.stepLabel, Status: api.TaskStatus(t.status), Overdue: overdue(t, vnToday(s.now())),
		ResultValue: t.resultValue, ResultNote: t.resultNote, SubmittedAt: t.submittedAt, ReworkReason: t.reworkReason,
		CreatedByName: names[t.createdBy], CreatedAt: t.createdAt}
	if t.submittedBy != nil {
		n := names[*t.submittedBy]
		out.SubmittedByName = &n
	}
	if out.Events, err = events(ctx, s.repo.pool, htxID, t.id); err != nil {
		return api.Task{}, err
	}
	ph, err := photos(ctx, s.repo.pool, htxID, t.id)
	if err != nil {
		return api.Task{}, err
	}
	out.Photos = make([]api.TaskPhoto, 0, len(ph))
	for _, x := range ph {
		tp, err := s.photoView(ctx, x)
		if err != nil {
			return api.Task{}, err
		}
		out.Photos = append(out.Photos, tp)
	}
	open := slices.Contains(openStatuses, t.status)
	manage := canManage(t, actor)
	out.Actions = api.TaskActions{
		Edit:    manage && open,
		Review:  manage && t.status == string(api.TaskStatusSubmitted),
		Receive: recipient && t.status == string(api.TaskStatusNew),
		Submit:  recipient && open,
	}
	return out, nil
}

func (s *service) photoView(ctx context.Context, p photoRow) (api.TaskPhoto, error) {
	out := api.TaskPhoto{Id: p.id, Uploaded: p.uploaded}
	if !p.uploaded || s.store == nil {
		return out, nil
	}
	u, err := s.store.PresignGet(ctx, p.key, urlTTL)
	if err != nil {
		return out, apperr.New(shared.CodePhotoStorageUnavailable).Wrap(err)
	}
	out.Url = &u
	return out, nil
}

// --- giao, sửa ---

type values struct {
	title, recipient string
	requirement      *string
	staffID, teamID  *uuid.UUID
	dueOn            time.Time
	priority         api.TaskPriority
	resultKind       api.TaskResultKind
	planID, stepID   *uuid.UUID
	stepLabel        *string
}

// validate kiểm form GiaoViec / SuaGiaoViec (B2, ngoại lệ; câu lỗi theo GiaoViecLoi). keepDue: hạn cũ khi sửa, giữ
// nguyên hạn cũ thì không chặn hạn đã qua.
func (s *service) validate(ctx context.Context, htxID uuid.UUID, p people, in api.TaskInput, keepDue *time.Time) (values, error) {
	var fe httpx.FieldErrors
	v := values{title: httpx.CleanText(in.Title), requirement: httpx.OptionalText(in.Requirement), dueOn: day(in.DueOn.Time),
		priority: in.Priority, resultKind: in.ResultKind}
	switch {
	case v.title == "":
		fe.Add("title", "Nhập tên việc")
	case len([]rune(v.title)) > 200:
		fe.Add("title", "Tên việc tối đa 200 ký tự")
	}
	if v.requirement != nil && len([]rune(*v.requirement)) > 500 {
		fe.Add("requirement", "Yêu cầu tối đa 500 ký tự")
	}
	const noRecipient = "Chưa chọn người nhận việc"
	switch {
	case (in.StaffId == nil) == (in.TeamId == nil):
		fe.Add("staffId", noRecipient)
	case in.StaffId != nil:
		_, hasUser := p.staffUser[*in.StaffId]
		switch {
		case !p.active(*in.StaffId):
			fe.Add("staffId", noRecipient)
		case !hasUser:
			fe.Add("staffId", "Cán bộ này chưa có tài khoản nên không nhận được việc trong app")
		default:
			v.staffID, v.recipient = in.StaffId, p.staffName[*in.StaffId]
		}
	default:
		team, ok := p.teams[*in.TeamId]
		switch {
		case !ok:
			fe.Add("staffId", noRecipient)
		case len(p.teamUsers(team.Id)) == 0:
			fe.Add("staffId", "Tổ này chưa có ai có tài khoản")
		default:
			v.teamID, v.recipient = in.TeamId, team.Name
		}
	}
	today := vnToday(s.now())
	switch {
	case in.DueOn.IsZero():
		fe.Add("dueOn", "Chọn hạn xong")
	case v.dueOn.Before(today) && (keepDue == nil || !day(*keepDue).Equal(v.dueOn)):
		fe.Add("dueOn", "Hạn đã qua. Chọn từ hôm nay ("+today.Format("02/01")+").")
	}
	if !in.Priority.Valid() {
		fe.Add("priority", "Chọn mức độ")
	}
	if !in.ResultKind.Valid() {
		fe.Add("resultKind", "Chọn khi xong cần gì")
	}
	if in.StepId != nil && in.PlanId == nil {
		fe.Add("planId", "Chọn kế hoạch của bước quy trình")
	}
	if in.PlanId != nil {
		plans, err := s.plans.MaterialPlans(ctx, htxID, false)
		if err != nil {
			return v, err
		}
		i := slices.IndexFunc(plans, func(pl api.PlanOption) bool { return pl.Id == *in.PlanId })
		if i < 0 {
			fe.Add("planId", "Kế hoạch đã đóng hoặc không còn, chọn lại")
		} else {
			v.planID = in.PlanId
			label := planName(plans[i])
			if in.StepId != nil {
				j := slices.IndexFunc(plans[i].Steps, func(st api.PlanStepOption) bool { return st.Id == *in.StepId })
				if j < 0 {
					fe.Add("stepId", "Chọn bước quy trình của kế hoạch")
				} else {
					v.stepID = in.StepId
					label = fmt.Sprintf("%s · bước %d", label, plans[i].Steps[j].Position)
				}
			}
			v.stepLabel = &label
		}
	}
	return v, fe.Err()
}

// Create: "Giao việc" (B2); người nhận nhận thông báo ngay (B3, AC-01).
func (s *service) Create(ctx context.Context, htxID uuid.UUID, actor Actor, in api.TaskInput) (api.Task, error) {
	if in.Id == uuid.Nil {
		return api.Task{}, httpx.InvalidField("id", "Thiếu id việc")
	}
	p, err := s.people(ctx, htxID)
	if err != nil {
		return api.Task{}, err
	}
	v, err := s.validate(ctx, htxID, p, in, nil)
	if err != nil {
		return api.Task{}, err
	}
	now := s.now()
	err = s.repo.inTx(ctx, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM task WHERE id = $1)`, in.Id).Scan(&exists); err != nil {
			return fmt.Errorf("task: kiểm việc: %w", err)
		}
		if exists {
			return apperr.New(shared.CodeConflict)
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO task (id, htx_id, title, requirement, staff_id, team_id, recipient_name, due_on, priority, result_kind, plan_id, step_id,
  step_label, status, created_by, created_at, updated_by, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, 'new', $14, $15, $14, $15)`,
			in.Id, htxID, v.title, v.requirement, v.staffID, v.teamID, v.recipient, v.dueOn, string(v.priority), string(v.resultKind), v.planID,
			v.stepID, v.stepLabel, actor.ID, now); err != nil {
			return fmt.Errorf("task: lưu việc: %w", err)
		}
		return addEvent(ctx, tx, htxID, in.Id, api.TaskEventKindAssigned, nil, actor.ID, now)
	})
	if err != nil {
		return api.Task{}, err
	}
	t, err := load(ctx, s.repo.pool, htxID, in.Id, false)
	if err != nil {
		return api.Task{}, err
	}
	s.notifyUsers(ctx, htxID, p.recipients(t), actor.ID, assignedDraft(t))
	return s.view(ctx, htxID, actor, p, t)
}

func assignedDraft(t row) notification.Draft {
	body := "Hạn " + t.dueOn.Format("02/01/2006")
	if t.priority == string(api.TaskPriorityUrgent) {
		body += " · Gấp"
	}
	return notification.Draft{Type: api.NotificationTypeTaskAssigned, Title: "Việc mới: " + t.title, Body: body, Link: link(t.id)}
}

func link(id uuid.UUID) string { return "ChiTietViec?id=" + id.String() }

// progressStatus đổi chip Tiến độ (G7-04 theo thiết kế SuaGiaoViec) sang trạng thái BR-01: Xong là Đã duyệt.
var progressStatus = map[api.TaskProgress]api.TaskStatus{
	api.TaskProgressNew:        api.TaskStatusNew,
	api.TaskProgressInProgress: api.TaskStatusInProgress,
	api.TaskProgressDone:       api.TaskStatusApproved,
}

// Update: SuaGiaoViec "Lưu thay đổi"; Quản lý HTX hoặc người giao, việc chưa Chờ duyệt, Đã duyệt, Đã hủy.
func (s *service) Update(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.TaskInput) (api.Task, error) {
	if in.Id != uuid.Nil && in.Id != id {
		return api.Task{}, httpx.InvalidField("id", "Id việc không khớp đường dẫn")
	}
	cur, err := load(ctx, s.repo.pool, htxID, id, false)
	if err != nil {
		return api.Task{}, err
	}
	if !canManage(cur, actor) {
		return api.Task{}, apperr.New(shared.CodeForbidden)
	}
	if in.Progress != nil && !in.Progress.Valid() {
		return api.Task{}, httpx.InvalidField("progress", "Chọn tiến độ")
	}
	p, err := s.people(ctx, htxID)
	if err != nil {
		return api.Task{}, err
	}
	v, err := s.validate(ctx, htxID, p, in, &cur.dueOn)
	if err != nil {
		return api.Task{}, err
	}
	now := s.now()
	var before row
	err = s.repo.inTx(ctx, func(tx pgx.Tx) error {
		t, err := load(ctx, tx, htxID, id, true)
		if err != nil {
			return err
		}
		before = t
		if !slices.Contains(openStatuses, t.status) {
			return apperr.New(shared.CodeTaskStatus)
		}
		status := t.status
		if in.Progress != nil {
			status = string(progressStatus[*in.Progress])
		}
		if _, err := tx.Exec(ctx, `
UPDATE task SET title = $3, requirement = $4, staff_id = $5, team_id = $6, recipient_name = $7, due_on = $8, priority = $9,
  result_kind = $10, plan_id = $11, step_id = $12, step_label = $13, status = $14, updated_by = $15, updated_at = $16,
  due_reminded_at = CASE WHEN due_on = $8 THEN due_reminded_at END, overdue_notified_at = CASE WHEN due_on = $8 THEN overdue_notified_at END
WHERE htx_id = $1 AND id = $2`, htxID, id, v.title, v.requirement, v.staffID, v.teamID, v.recipient, v.dueOn, string(v.priority),
			string(v.resultKind), v.planID, v.stepID, v.stepLabel, status, actor.ID, now); err != nil {
			return fmt.Errorf("task: sửa việc: %w", err)
		}
		if err := addEvent(ctx, tx, htxID, id, api.TaskEventKindEdited, nil, actor.ID, now); err != nil {
			return err
		}
		if status != t.status {
			note := status
			return addEvent(ctx, tx, htxID, id, api.TaskEventKindProgress, &note, actor.ID, now)
		}
		return nil
	})
	if err != nil {
		return api.Task{}, err
	}
	t, err := load(ctx, s.repo.pool, htxID, id, false)
	if err != nil {
		return api.Task{}, err
	}
	// Người nhận mới nhận thông báo như việc mới giao.
	var fresh []uuid.UUID
	old := p.recipients(before)
	for _, u := range p.recipients(t) {
		if !slices.Contains(old, u) {
			fresh = append(fresh, u)
		}
	}
	s.notifyUsers(ctx, htxID, fresh, actor.ID, assignedDraft(t))
	return s.view(ctx, htxID, actor, p, t)
}

// Cancel: "Hủy việc"; người nhận được báo (luồng phụ).
func (s *service) Cancel(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID) (api.Task, error) {
	now := s.now()
	err := s.repo.inTx(ctx, func(tx pgx.Tx) error {
		t, err := load(ctx, tx, htxID, id, true)
		if err != nil {
			return err
		}
		if !canManage(t, actor) {
			return apperr.New(shared.CodeForbidden)
		}
		if t.status == string(api.TaskStatusApproved) || t.status == string(api.TaskStatusCancelled) {
			return apperr.New(shared.CodeTaskStatus)
		}
		if _, err := tx.Exec(ctx, `UPDATE task SET status = 'cancelled', updated_by = $3, updated_at = $4 WHERE htx_id = $1 AND id = $2`,
			htxID, id, actor.ID, now); err != nil {
			return fmt.Errorf("task: hủy việc: %w", err)
		}
		return addEvent(ctx, tx, htxID, id, api.TaskEventKindCancelled, nil, actor.ID, now)
	})
	if err != nil {
		return api.Task{}, err
	}
	return s.after(ctx, htxID, actor, id, func(p people, t row) {
		s.notifyUsers(ctx, htxID, p.recipients(t), actor.ID, notification.Draft{Type: api.NotificationTypeTaskCancelled,
			Title: "Đã hủy việc: " + t.title, Body: "Người giao đã hủy việc này", Link: link(t.id)})
	})
}

// after đọc lại việc, chạy gửi thông báo rồi trả việc theo người xem.
func (s *service) after(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, notify func(p people, t row)) (api.Task, error) {
	t, err := load(ctx, s.repo.pool, htxID, id, false)
	if err != nil {
		return api.Task{}, err
	}
	p, err := s.people(ctx, htxID)
	if err != nil {
		return api.Task{}, err
	}
	if notify != nil {
		notify(p, t)
	}
	return s.view(ctx, htxID, actor, p, t)
}

// Review: "Duyệt xong" hoặc "Yêu cầu làm lại" (B5); làm lại cần lý do (G7-08), việc về Đang làm (BR-01).
func (s *service) Review(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.TaskReviewInput) (api.Task, error) {
	if !in.Decision.Valid() {
		return api.Task{}, httpx.InvalidField("decision", "Chọn duyệt hoặc yêu cầu làm lại")
	}
	reason := httpx.OptionalText(in.Reason)
	if in.Decision == api.TaskReviewDecisionRework {
		switch {
		case reason == nil:
			return api.Task{}, httpx.InvalidField("reason", "Ghi lý do để người nhận biết cần làm lại gì")
		case len([]rune(*reason)) > 500:
			return api.Task{}, httpx.InvalidField("reason", "Lý do tối đa 500 ký tự")
		}
	}
	now := s.now()
	var submitter *uuid.UUID
	err := s.repo.inTx(ctx, func(tx pgx.Tx) error {
		t, err := load(ctx, tx, htxID, id, true)
		if err != nil {
			return err
		}
		if !canManage(t, actor) {
			return apperr.New(shared.CodeForbidden)
		}
		if t.status != string(api.TaskStatusSubmitted) {
			return apperr.New(shared.CodeTaskStatus)
		}
		submitter = t.submittedBy
		if in.Decision == api.TaskReviewDecisionApprove {
			if _, err := tx.Exec(ctx, `UPDATE task SET status = 'approved', updated_by = $3, updated_at = $4 WHERE htx_id = $1 AND id = $2`,
				htxID, id, actor.ID, now); err != nil {
				return fmt.Errorf("task: duyệt việc: %w", err)
			}
			return addEvent(ctx, tx, htxID, id, api.TaskEventKindApproved, nil, actor.ID, now)
		}
		if _, err := tx.Exec(ctx, `
UPDATE task SET status = 'in_progress', rework_reason = $3, updated_by = $4, updated_at = $5 WHERE htx_id = $1 AND id = $2`,
			htxID, id, reason, actor.ID, now); err != nil {
			return fmt.Errorf("task: yêu cầu làm lại: %w", err)
		}
		return addEvent(ctx, tx, htxID, id, api.TaskEventKindRework, reason, actor.ID, now)
	})
	if err != nil {
		return api.Task{}, err
	}
	return s.after(ctx, htxID, actor, id, func(p people, t row) {
		users := p.recipients(t)
		if submitter != nil && !slices.Contains(users, *submitter) {
			users = append(users, *submitter)
		}
		d := notification.Draft{Type: api.NotificationTypeTaskReviewed, Title: "Đã duyệt: " + t.title, Body: "Việc đã được duyệt xong",
			Link: link(t.id)}
		if in.Decision == api.TaskReviewDecisionRework {
			d.Title, d.Body = "Làm lại: "+t.title, *reason
		}
		s.notifyUsers(ctx, htxID, users, actor.ID, d)
	})
}

// recipientTask khóa việc và kiểm người dùng là người nhận.
func (s *service) recipientTask(ctx context.Context, tx pgx.Tx, htxID uuid.UUID, actor Actor, p people, id uuid.UUID) (row, error) {
	t, err := load(ctx, tx, htxID, id, true)
	if err != nil {
		return t, err
	}
	if !p.isRecipient(t, actor.ID) {
		if actor.canView() {
			return t, apperr.New(shared.CodeForbidden)
		}
		return t, apperr.New(shared.CodeNotFound)
	}
	return t, nil
}

// Receive: "Đã nhận" (B4).
func (s *service) Receive(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID) (api.Task, error) {
	p, err := s.people(ctx, htxID)
	if err != nil {
		return api.Task{}, err
	}
	now := s.now()
	err = s.repo.inTx(ctx, func(tx pgx.Tx) error {
		t, err := s.recipientTask(ctx, tx, htxID, actor, p, id)
		if err != nil {
			return err
		}
		switch t.status {
		case string(api.TaskStatusReceived), string(api.TaskStatusInProgress):
			return nil
		case string(api.TaskStatusNew):
		default:
			return apperr.New(shared.CodeTaskStatus)
		}
		if _, err := tx.Exec(ctx, `UPDATE task SET status = 'received', updated_by = $3, updated_at = $4 WHERE htx_id = $1 AND id = $2`,
			htxID, id, actor.ID, now); err != nil {
			return fmt.Errorf("task: nhận việc: %w", err)
		}
		return addEvent(ctx, tx, htxID, id, api.TaskEventKindReceived, nil, actor.ID, now)
	})
	if err != nil {
		return api.Task{}, err
	}
	return s.after(ctx, htxID, actor, id, nil)
}

func photoKey(htxID, taskID, id uuid.UUID) string {
	return fmt.Sprintf("htx/%s/task/%s/%s.jpg", htxID, taskID, id)
}

// AddPhoto khai báo ảnh kết quả (tối đa 5) khi việc chưa gửi kết quả.
func (s *service) AddPhoto(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.PhotoInput) (api.TaskPhoto, error) {
	if in.Id == uuid.Nil {
		return api.TaskPhoto{}, httpx.InvalidField("id", "Thiếu id ảnh")
	}
	p, err := s.people(ctx, htxID)
	if err != nil {
		return api.TaskPhoto{}, err
	}
	now := s.now()
	err = s.repo.inTx(ctx, func(tx pgx.Tx) error {
		t, err := s.recipientTask(ctx, tx, htxID, actor, p, id)
		if err != nil {
			return err
		}
		var owner uuid.UUID
		err = tx.QueryRow(ctx, `SELECT task_id FROM task_photo WHERE id = $1`, in.Id).Scan(&owner)
		if err == nil {
			if owner != id {
				return apperr.New(shared.CodeConflict)
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("task: đọc ảnh: %w", err)
		}
		if !slices.Contains(openStatuses, t.status) {
			return apperr.New(shared.CodeTaskStatus)
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM task_photo WHERE htx_id = $1 AND task_id = $2`, htxID, id).Scan(&n); err != nil {
			return fmt.Errorf("task: đếm ảnh: %w", err)
		}
		if n >= maxPhotos {
			return httpx.InvalidField("id", fmt.Sprintf("Mỗi việc tối đa %d ảnh", maxPhotos))
		}
		if _, err := tx.Exec(ctx, `INSERT INTO task_photo (id, htx_id, task_id, object_key, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6)`,
			in.Id, htxID, id, photoKey(htxID, id, in.Id), actor.ID, now); err != nil {
			return fmt.Errorf("task: lưu ảnh: %w", err)
		}
		return nil
	})
	if err != nil {
		return api.TaskPhoto{}, err
	}
	ph, _, err := s.photo(ctx, htxID, actor, p, in.Id)
	return ph, err
}

// photo đọc ảnh, kiểm người xem được việc của ảnh; trả cả khóa trên kho.
func (s *service) photo(ctx context.Context, htxID uuid.UUID, actor Actor, p people, id uuid.UUID) (api.TaskPhoto, string, error) {
	var (
		pr     = photoRow{id: id}
		taskID uuid.UUID
	)
	err := s.repo.pool.QueryRow(ctx, `SELECT task_id, object_key, uploaded_at IS NOT NULL FROM task_photo WHERE htx_id = $1 AND id = $2`,
		htxID, id).Scan(&taskID, &pr.key, &pr.uploaded)
	if errors.Is(err, pgx.ErrNoRows) {
		return api.TaskPhoto{}, "", apperr.New(shared.CodeNotFound)
	}
	if err != nil {
		return api.TaskPhoto{}, "", fmt.Errorf("task: đọc ảnh: %w", err)
	}
	t, err := load(ctx, s.repo.pool, htxID, taskID, false)
	if err != nil {
		return api.TaskPhoto{}, "", err
	}
	if !actor.canView() && !p.isRecipient(t, actor.ID) {
		return api.TaskPhoto{}, "", apperr.New(shared.CodeNotFound)
	}
	out, err := s.photoView(ctx, pr)
	return out, pr.key, err
}

func (s *service) PhotoUploadURL(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID) (api.TaskPhotoUpload, error) {
	p, err := s.people(ctx, htxID)
	if err != nil {
		return api.TaskPhotoUpload{}, err
	}
	ph, key, err := s.photo(ctx, htxID, actor, p, id)
	if err != nil {
		return api.TaskPhotoUpload{}, err
	}
	if s.store == nil {
		return api.TaskPhotoUpload{}, apperr.New(shared.CodePhotoStorageUnavailable)
	}
	u, err := s.store.PresignPut(ctx, key, urlTTL)
	if err != nil {
		return api.TaskPhotoUpload{}, apperr.New(shared.CodePhotoStorageUnavailable).Wrap(err)
	}
	return api.TaskPhotoUpload{Photo: ph, UploadUrl: u, ExpiresAt: s.now().Add(urlTTL)}, nil
}

func (s *service) PhotoUploaded(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID) (api.TaskPhoto, error) {
	p, err := s.people(ctx, htxID)
	if err != nil {
		return api.TaskPhoto{}, err
	}
	ph, key, err := s.photo(ctx, htxID, actor, p, id)
	if err != nil || ph.Uploaded {
		return ph, err
	}
	if s.store == nil {
		return ph, apperr.New(shared.CodePhotoStorageUnavailable)
	}
	ok, err := s.store.Exists(ctx, key)
	if err != nil {
		return ph, apperr.New(shared.CodePhotoStorageUnavailable).Wrap(err)
	}
	if !ok {
		return ph, httpx.InvalidField("id", "Ảnh chưa lên kho, vui lòng tải lại")
	}
	if _, err := s.repo.pool.Exec(ctx, `UPDATE task_photo SET uploaded_at = $3 WHERE htx_id = $1 AND id = $2`, htxID, id, s.now()); err != nil {
		return ph, fmt.Errorf("task: đánh dấu ảnh đã lên kho: %w", err)
	}
	ph, _, err = s.photo(ctx, htxID, actor, p, id)
	return ph, err
}

// Submit: "Gửi kết quả" (B4); Chụp ảnh cần ít nhất một ảnh (BR-02), Ghi số liệu cần số liệu (G7-07).
func (s *service) Submit(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.TaskResultInput) (api.Task, error) {
	value, note := httpx.OptionalText(in.Value), httpx.OptionalText(in.Note)
	var fe httpx.FieldErrors
	if value != nil && len([]rune(*value)) > 200 {
		fe.Add("value", "Số liệu tối đa 200 ký tự")
	}
	if note != nil && len([]rune(*note)) > 500 {
		fe.Add("note", "Ghi chú tối đa 500 ký tự")
	}
	if err := fe.Err(); err != nil {
		return api.Task{}, err
	}
	p, err := s.people(ctx, htxID)
	if err != nil {
		return api.Task{}, err
	}
	now := s.now()
	err = s.repo.inTx(ctx, func(tx pgx.Tx) error {
		t, err := s.recipientTask(ctx, tx, htxID, actor, p, id)
		if err != nil {
			return err
		}
		if !slices.Contains(openStatuses, t.status) {
			return apperr.New(shared.CodeTaskStatus)
		}
		switch t.resultKind {
		case string(api.TaskResultKindPhoto):
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM task_photo WHERE htx_id = $1 AND task_id = $2`, htxID, id).Scan(&n); err != nil {
				return fmt.Errorf("task: đếm ảnh: %w", err)
			}
			if n == 0 {
				return httpx.InvalidField("photos", "Việc này cần ảnh kết quả. Chụp ít nhất một ảnh rồi gửi.")
			}
		case string(api.TaskResultKindNumber):
			if value == nil {
				return httpx.InvalidField("value", "Nhập số liệu kết quả")
			}
		}
		if _, err := tx.Exec(ctx, `
UPDATE task SET status = 'submitted', result_value = $3, result_note = $4, submitted_by = $5, submitted_at = $6, rework_reason = NULL,
  updated_by = $5, updated_at = $6
WHERE htx_id = $1 AND id = $2`, htxID, id, value, note, actor.ID, now); err != nil {
			return fmt.Errorf("task: gửi kết quả: %w", err)
		}
		return addEvent(ctx, tx, htxID, id, api.TaskEventKindSubmitted, note, actor.ID, now)
	})
	if err != nil {
		return api.Task{}, err
	}
	return s.after(ctx, htxID, actor, id, func(_ people, t row) {
		names, err := userNames(ctx, s.repo.pool, []uuid.UUID{actor.ID})
		if err != nil {
			s.logger.ErrorContext(ctx, "đọc tên người gửi kết quả thất bại", "err", err)
		}
		s.notifyUsers(ctx, htxID, []uuid.UUID{t.createdBy}, actor.ID, notification.Draft{Type: api.NotificationTypeTaskSubmitted,
			Title: "Đã gửi kết quả: " + t.title, Body: names[actor.ID] + " gửi kết quả, chờ bạn duyệt", Link: link(t.id)})
	})
}

// notifyUsers gửi thông báo trong app (không gửi cho chính người thao tác); lỗi chỉ ghi log vì việc chính đã lưu.
func (s *service) notifyUsers(ctx context.Context, htxID uuid.UUID, users []uuid.UUID, actor uuid.UUID, d notification.Draft) {
	if s.notify == nil {
		return
	}
	seen := map[uuid.UUID]bool{actor: true}
	for _, u := range users {
		if seen[u] {
			continue
		}
		seen[u] = true
		d.UserID = u
		if _, err := s.notify.Create(ctx, htxID, d); err != nil {
			s.logger.ErrorContext(ctx, "tạo thông báo việc thất bại", "type", d.Type, "err", err)
		}
	}
}
