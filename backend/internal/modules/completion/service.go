package completion

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

const kindTextMedia = "text_media"

// Dependencies bundles collaborators for Service.
type Dependencies struct {
	Store      Store
	Authorizer Authorizer
	Courses    Courses
	Activities Activities
	Roster     Roster
	Directory  Directory
	// Publisher receives CourseCompleted. Without one, nothing is published.
	Publisher Publisher
	Logger    *slog.Logger
}

// Service implements completion rules, directed prerequisite graphs, access
// enforcement, learner progress, and instructor completion reports.
type Service struct {
	store      Store
	authorizer Authorizer
	courses    Courses
	activities Activities
	roster     Roster
	directory  Directory
	publisher  Publisher
	logger     *slog.Logger
	now        func() time.Time
}

// NewService constructs a Service.
func NewService(deps Dependencies) *Service {
	logger := deps.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Service{
		store:      deps.Store,
		authorizer: deps.Authorizer,
		courses:    deps.Courses,
		activities: deps.Activities,
		roster:     deps.Roster,
		directory:  deps.Directory,
		publisher:  deps.Publisher,
		logger:     logger,
		now:        time.Now,
	}
}

func (s *Service) requireManage(ctx context.Context, actorID uuid.UUID, ctxType rbac.ContextType, ctxID uuid.UUID) error {
	allowed, err := s.authorizer.Can(ctx, actorID, CapActivityManage, ctxType, &ctxID)
	if err != nil {
		return err
	}
	if !allowed {
		return fmt.Errorf("completion: missing %s: %w", CapActivityManage, apperr.ErrForbidden)
	}
	return nil
}

// SetRule configures an activity's completion rule (requires activity:manage).
func (s *Service) SetRule(ctx context.Context, actorID, activityID uuid.UUID, input RuleInput) (Rule, error) {
	act, err := s.activities.Find(ctx, activityID)
	if err != nil {
		return Rule{}, fmt.Errorf("completion.SetRule: %w", err)
	}
	if err = s.requireManage(ctx, actorID, rbac.ContextActivity, act.ID); err != nil {
		return Rule{}, fmt.Errorf("completion.SetRule: %w", err)
	}

	normalized, err := normalizeRuleInput(activityID, input)
	if err != nil {
		return Rule{}, err
	}
	saved, err := s.store.UpsertRule(ctx, normalized)
	if err != nil {
		return Rule{}, fmt.Errorf("completion.SetRule: %w", err)
	}
	return saved, nil
}

func normalizeRuleInput(activityID uuid.UUID, input RuleInput) (Rule, error) {
	switch input.Mode {
	case ModeNone, ModeManual, ModeAuto:
	default:
		return Rule{}, apperr.Invalid("mode", "must be none, manual, or auto")
	}

	rule := Rule{
		ActivityID: activityID,
		Mode:       input.Mode,
		Metadata:   []byte("{}"),
	}
	if input.Mode != ModeAuto {
		return rule, nil
	}

	rule.RequireView = input.RequireView
	rule.RequireSubmit = input.RequireSubmit
	rule.RequireGrade = input.RequireGrade
	if input.MinGradePercent != nil {
		v := *input.MinGradePercent
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 100 {
			return Rule{}, apperr.Invalid("min_grade_percent", "must be between 0 and 100")
		}
		rounded := math.Round(v*100) / 100
		rule.MinGradePercent = &rounded
		rule.RequireGrade = true
	}
	if !rule.RequireView && !rule.RequireSubmit && !rule.RequireGrade {
		return Rule{}, apperr.Invalid("mode", "automatic completion requires at least one condition")
	}
	return rule, nil
}

// SetPrerequisites replaces the prerequisite activity list of activityID after
// validating same-course ownership and transitive cycle freedom.
func (s *Service) SetPrerequisites(ctx context.Context, actorID, activityID uuid.UUID, rawPrereqIDs []uuid.UUID) ([]uuid.UUID, error) {
	act, err := s.activities.Find(ctx, activityID)
	if err != nil {
		return nil, fmt.Errorf("completion.SetPrerequisites: %w", err)
	}
	if err = s.requireManage(ctx, actorID, rbac.ContextActivity, act.ID); err != nil {
		return nil, fmt.Errorf("completion.SetPrerequisites: %w", err)
	}

	prereqIDs := dedupeUUIDs(rawPrereqIDs)
	courseActivities, err := s.activities.CourseActivities(ctx, act.CourseID)
	if err != nil {
		return nil, fmt.Errorf("completion.SetPrerequisites: %w", err)
	}
	byID := make(map[uuid.UUID]ActivityInfo, len(courseActivities))
	allIDs := make([]uuid.UUID, len(courseActivities))
	for i, item := range courseActivities {
		byID[item.ID] = item
		allIDs[i] = item.ID
	}

	for _, pid := range prereqIDs {
		if pid == activityID {
			return nil, apperr.Conflict(CodePrerequisiteCycle, "an activity cannot depend on itself")
		}
		target, ok := byID[pid]
		if !ok {
			return nil, apperr.Invalid("prerequisite_activity_ids", "all prerequisites must belong to the same course")
		}
		if target.Kind == kindTextMedia {
			return nil, apperr.Invalid("prerequisite_activity_ids", "text_media activities cannot be prerequisites")
		}
	}

	err = s.store.InTx(ctx, func(q Querier) error {
		if lockErr := q.LockCourseGraph(ctx, act.CourseID); lockErr != nil {
			return lockErr
		}
		edges, listErr := q.ListPrerequisitesByActivities(ctx, allIDs)
		if listErr != nil {
			return listErr
		}
		adj := make(map[uuid.UUID][]uuid.UUID, len(allIDs))
		for _, edge := range edges {
			if edge.ActivityID == activityID {
				continue
			}
			adj[edge.ActivityID] = append(adj[edge.ActivityID], edge.PrerequisiteActivityID)
		}
		adj[activityID] = prereqIDs
		if createsCycle(activityID, prereqIDs, adj) {
			return apperr.Conflict(CodePrerequisiteCycle, "prerequisite configuration introduces a circular dependency")
		}
		return q.ReplacePrerequisites(ctx, activityID, prereqIDs)
	})
	if err != nil {
		return nil, fmt.Errorf("completion.SetPrerequisites: %w", err)
	}
	if prereqIDs == nil {
		prereqIDs = []uuid.UUID{}
	}
	return prereqIDs, nil
}

// createsCycle reports whether setting target's prerequisites to candidates
// introduces a cycle reaching target back through adj.
func createsCycle(target uuid.UUID, candidates []uuid.UUID, adj map[uuid.UUID][]uuid.UUID) bool {
	visited := make(map[uuid.UUID]struct{}, len(adj))
	stack := make([]uuid.UUID, 0, len(candidates))
	for _, c := range candidates {
		if c == target {
			return true
		}
		stack = append(stack, c)
	}
	for len(stack) > 0 {
		curr := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if _, seen := visited[curr]; seen {
			continue
		}
		visited[curr] = struct{}{}
		for _, next := range adj[curr] {
			if next == target {
				return true
			}
			if _, seen := visited[next]; !seen {
				stack = append(stack, next)
			}
		}
	}
	return false
}

// CheckAccess implements activity.PrerequisiteGuard. Non-managing learners are
// rejected with 403 prerequisite_not_met when completion tracking is enabled
// for the course and any active prerequisite of activityID is not yet completed.
func (s *Service) CheckAccess(ctx context.Context, userID, courseID, activityID uuid.UUID) error {
	settings, err := s.courses.Settings(ctx, courseID)
	if err != nil {
		return fmt.Errorf("completion.CheckAccess: %w", err)
	}
	if !settings.CompletionEnabled {
		return nil
	}
	prereqIDs, err := s.store.ListActivityPrerequisites(ctx, activityID)
	if err != nil {
		return fmt.Errorf("completion.CheckAccess: %w", err)
	}
	if len(prereqIDs) == 0 {
		return nil
	}
	courseActivities, err := s.activities.CourseActivities(ctx, courseID)
	if err != nil {
		return fmt.Errorf("completion.CheckAccess: %w", err)
	}
	activeByID := make(map[uuid.UUID]ActivityInfo, len(courseActivities))
	for _, a := range courseActivities {
		activeByID[a.ID] = a
	}

	activePrereqs := make([]uuid.UUID, 0, len(prereqIDs))
	for _, pid := range prereqIDs {
		if _, ok := activeByID[pid]; ok {
			activePrereqs = append(activePrereqs, pid)
		}
	}
	if len(activePrereqs) == 0 {
		return nil
	}

	completions, err := s.store.ListUserCompletions(ctx, userID, activePrereqs)
	if err != nil {
		return fmt.Errorf("completion.CheckAccess: %w", err)
	}
	completedSet := make(map[uuid.UUID]struct{}, len(completions))
	for _, st := range completions {
		if st.Status == StatusCompleted {
			completedSet[st.ActivityID] = struct{}{}
		}
	}

	unmetIDs := make([]string, 0, len(activePrereqs))
	unmetTitles := make([]string, 0, len(activePrereqs))
	for _, pid := range activePrereqs {
		if _, ok := completedSet[pid]; ok {
			continue
		}
		unmetIDs = append(unmetIDs, pid.String())
		unmetTitles = append(unmetTitles, activeByID[pid].Title)
	}
	if len(unmetIDs) == 0 {
		return nil
	}
	return apperr.ForbiddenWithDetails(
		CodePrerequisiteNotMet,
		"complete the required prerequisite activities before opening this activity",
		map[string]string{
			"unmet_prerequisites": strings.Join(unmetIDs, ","),
			"unmet_titles":        strings.Join(unmetTitles, ", "),
		},
	)
}

// SetManualCompletion toggles manual completion for an enrolled participant on
// an activity whose rule mode is "manual".
func (s *Service) SetManualCompletion(ctx context.Context, userID, activityID uuid.UUID, status string) (State, error) {
	if status != StatusCompleted && status != StatusIncomplete {
		return State{}, apperr.Invalid("status", "must be completed or incomplete")
	}
	// View enforces enrollment/read access, visibility, AND prerequisites for non-managers.
	act, _, err := s.activities.View(ctx, userID, activityID)
	if err != nil {
		return State{}, fmt.Errorf("completion.SetManualCompletion: %w", err)
	}
	settings, err := s.courses.Settings(ctx, act.CourseID)
	if err != nil {
		return State{}, fmt.Errorf("completion.SetManualCompletion: %w", err)
	}
	if !settings.CompletionEnabled {
		return State{}, apperr.Conflict(CodeCompletionDisabled, "completion tracking is not enabled for this course")
	}

	rule, err := s.store.GetRule(ctx, activityID)
	if errors.Is(err, apperr.ErrNotFound) || (err == nil && rule.Mode != ModeManual) {
		return State{}, apperr.Conflict(CodeNotManualRule, "this activity does not allow manual completion")
	}
	if err != nil {
		return State{}, fmt.Errorf("completion.SetManualCompletion: %w", err)
	}

	previous, err := s.store.GetCompletion(ctx, activityID, userID)
	if err != nil && !errors.Is(err, apperr.ErrNotFound) {
		return State{}, fmt.Errorf("completion.SetManualCompletion: %w", err)
	}
	var completedAt *time.Time
	if status == StatusCompleted {
		now := s.now().UTC()
		completedAt = &now
	}
	ctx, cancel := detach(ctx)
	defer cancel()
	saved, err := s.store.UpsertCompletion(ctx, State{
		ActivityID:  activityID,
		UserID:      userID,
		Status:      status,
		Source:      SourceManual,
		CompletedAt: completedAt,
		Metadata:    []byte("{}"),
	})
	if err != nil {
		return State{}, fmt.Errorf("completion.SetManualCompletion: %w", err)
	}
	if status == StatusCompleted && previous.Status != StatusCompleted {
		s.announceCourseCompletion(ctx, act.CourseID, userID)
	}
	return saved, nil
}

// RecordView records that userID viewed activityID and evaluates automatic
// require_view completion if configured.
func (s *Service) RecordView(ctx context.Context, userID, activityID uuid.UUID) (State, error) {
	act, _, err := s.activities.View(ctx, userID, activityID)
	if err != nil {
		return State{}, fmt.Errorf("completion.RecordView: %w", err)
	}
	settings, err := s.courses.Settings(ctx, act.CourseID)
	if err != nil {
		return State{}, fmt.Errorf("completion.RecordView: %w", err)
	}
	if !settings.CompletionEnabled {
		return defaultState(activityID, userID, SourceAuto), nil
	}
	state, updated, err := s.recordSignalState(ctx, act.CourseID, activityID, userID, func(sig *Signals) {
		sig.Viewed = true
	}, false)
	if err != nil {
		return State{}, fmt.Errorf("completion.RecordView: %w", err)
	}
	if updated {
		return state, nil
	}
	existing, err := s.store.GetCompletion(ctx, activityID, userID)
	if errors.Is(err, apperr.ErrNotFound) {
		return defaultState(activityID, userID, SourceAuto), nil
	}
	if err != nil {
		return State{}, fmt.Errorf("completion.RecordView: %w", err)
	}
	return existing, nil
}

// RecordSignal merges an automatic completion signal into the user's completion
// row inside a transaction, evaluating the activity's auto rule idempotently.
func (s *Service) RecordSignal(ctx context.Context, courseID, activityID, userID uuid.UUID, mutate func(*Signals)) error {
	_, _, err := s.recordSignalState(ctx, courseID, activityID, userID, mutate, false)
	return err
}

// ReevaluateSignal updates a user's observed automatic completion signals and
// re-evaluates the activity's auto rule, allowing a previously completed row to
// revert to incomplete when authoritative source state is removed or lowered
// (for example after an instructor deletes quiz attempts).
func (s *Service) ReevaluateSignal(ctx context.Context, courseID, activityID, userID uuid.UUID, mutate func(*Signals)) error {
	_, _, err := s.recordSignalState(ctx, courseID, activityID, userID, mutate, true)
	return err
}

func (s *Service) recordSignalState(ctx context.Context, courseID, activityID, userID uuid.UUID, mutate func(*Signals), allowRevert bool) (State, bool, error) {
	settings, err := s.courses.Settings(ctx, courseID)
	if errors.Is(err, apperr.ErrNotFound) {
		return State{}, false, nil
	}
	if err != nil {
		return State{}, false, fmt.Errorf("completion.RecordSignal: %w", err)
	}
	if !settings.CompletionEnabled {
		return State{}, false, nil
	}
	rule, err := s.store.GetRule(ctx, activityID)
	if errors.Is(err, apperr.ErrNotFound) {
		return State{}, false, nil
	}
	if err != nil {
		return State{}, false, fmt.Errorf("completion.RecordSignal: %w", err)
	}
	if rule.Mode != ModeAuto {
		return State{}, false, nil
	}

	var saved State
	newlyCompleted := false
	ctx, cancel := detach(ctx)
	defer cancel()
	err = s.store.InTx(ctx, func(q Querier) error {
		existing, lockErr := q.LockCompletion(ctx, activityID, userID)
		found := lockErr == nil
		if lockErr != nil && !errors.Is(lockErr, apperr.ErrNotFound) {
			return lockErr
		}

		var sig Signals
		if found && len(existing.Metadata) > 0 {
			if unmarshalErr := json.Unmarshal(existing.Metadata, &sig); unmarshalErr != nil {
				sig = Signals{}
			}
		}
		mutate(&sig)

		metaBytes, marshalErr := json.Marshal(sig)
		if marshalErr != nil {
			return marshalErr
		}

		status := StatusIncomplete
		var completedAt *time.Time
		if meetsAutoRule(rule, sig) {
			status = StatusCompleted
			if found && existing.Status == StatusCompleted && existing.CompletedAt != nil {
				completedAt = existing.CompletedAt
			} else {
				now := s.now().UTC()
				completedAt = &now
			}
		} else if !allowRevert && found && existing.Status == StatusCompleted {
			// Preserve an already-completed state once achieved during normal additive events.
			status = StatusCompleted
			completedAt = existing.CompletedAt
		}
		newlyCompleted = status == StatusCompleted && (!found || existing.Status != StatusCompleted)

		var upsertErr error
		saved, upsertErr = q.UpsertCompletion(ctx, State{
			ActivityID:  activityID,
			UserID:      userID,
			Status:      status,
			Source:      SourceAuto,
			CompletedAt: completedAt,
			Metadata:    metaBytes,
		})
		return upsertErr
	})
	if err != nil {
		return State{}, false, fmt.Errorf("completion.RecordSignal: %w", err)
	}
	if newlyCompleted {
		s.announceCourseCompletion(ctx, courseID, userID)
	}
	return saved, true, nil
}

// meetsAutoRule evaluates whether observed signals satisfy all conditions of rule.
func meetsAutoRule(rule Rule, sig Signals) bool {
	if rule.Mode != ModeAuto {
		return false
	}
	if !rule.RequireView && !rule.RequireSubmit && !rule.RequireGrade {
		return false
	}
	if rule.RequireView && !sig.Viewed {
		return false
	}
	if rule.RequireSubmit && !sig.Submitted {
		return false
	}
	if rule.RequireGrade {
		if !sig.Graded {
			return false
		}
		if rule.MinGradePercent != nil {
			if sig.GradePercent == nil || *sig.GradePercent+1e-9 < *rule.MinGradePercent {
				return false
			}
		}
	}
	return true
}

// GetCourseCompletion returns course-level completion progress, per-activity
// rules, prerequisite links, and lock states for userID.
func (s *Service) GetCourseCompletion(ctx context.Context, userID, courseID uuid.UUID) (CourseCompletion, error) {
	settings, err := s.courses.Settings(ctx, courseID)
	if err != nil {
		return CourseCompletion{}, fmt.Errorf("completion.GetCourseCompletion: %w", err)
	}
	visibleActivities, err := s.activities.ListVisible(ctx, userID, courseID)
	if err != nil {
		return CourseCompletion{}, fmt.Errorf("completion.GetCourseCompletion: %w", err)
	}
	manage, err := s.authorizer.Can(ctx, userID, CapActivityManage, rbac.ContextCourse, &courseID)
	if err != nil {
		return CourseCompletion{}, fmt.Errorf("completion.GetCourseCompletion: %w", err)
	}

	allCourseActivities, err := s.activities.CourseActivities(ctx, courseID)
	if err != nil {
		return CourseCompletion{}, fmt.Errorf("completion.GetCourseCompletion: %w", err)
	}
	activeByID := make(map[uuid.UUID]ActivityInfo, len(allCourseActivities))
	allIDs := make([]uuid.UUID, len(allCourseActivities))
	for i, a := range allCourseActivities {
		activeByID[a.ID] = a
		allIDs[i] = a.ID
	}

	rules, err := s.store.ListRules(ctx, allIDs)
	if err != nil {
		return CourseCompletion{}, fmt.Errorf("completion.GetCourseCompletion: %w", err)
	}
	ruleByActivity := make(map[uuid.UUID]Rule, len(rules))
	for _, r := range rules {
		ruleByActivity[r.ActivityID] = r
	}

	edges, err := s.store.ListPrerequisitesByActivities(ctx, allIDs)
	if err != nil {
		return CourseCompletion{}, fmt.Errorf("completion.GetCourseCompletion: %w", err)
	}
	prereqsByActivity := make(map[uuid.UUID][]uuid.UUID, len(allIDs))
	for _, edge := range edges {
		if _, active := activeByID[edge.PrerequisiteActivityID]; !active {
			continue
		}
		prereqsByActivity[edge.ActivityID] = append(prereqsByActivity[edge.ActivityID], edge.PrerequisiteActivityID)
	}

	completions, err := s.store.ListUserCompletions(ctx, userID, allIDs)
	if err != nil {
		return CourseCompletion{}, fmt.Errorf("completion.GetCourseCompletion: %w", err)
	}
	compByActivity := make(map[uuid.UUID]State, len(completions))
	for _, st := range completions {
		compByActivity[st.ActivityID] = st
	}

	items := make([]ActivityProgress, len(visibleActivities))
	trackedCount := 0
	completedCount := 0

	for i, act := range visibleActivities {
		rule, hasRule := ruleByActivity[act.ID]
		if !hasRule {
			rule = defaultRule(act.ID)
		}
		st, hasComp := compByActivity[act.ID]
		status := StatusIncomplete
		source := SourceAuto
		if rule.Mode == ModeManual {
			source = SourceManual
		}
		var completedAt *time.Time
		if hasComp {
			status = st.Status
			source = st.Source
			completedAt = st.CompletedAt
		}

		prereqIDs := prereqsByActivity[act.ID]
		if prereqIDs == nil {
			prereqIDs = []uuid.UUID{}
		}
		unmet := make([]PrerequisiteSummary, 0)
		for _, pid := range prereqIDs {
			pComp, ok := compByActivity[pid]
			if ok && pComp.Status == StatusCompleted {
				continue
			}
			if pAct, active := activeByID[pid]; active {
				unmet = append(unmet, PrerequisiteSummary{
					ID:    pAct.ID,
					Kind:  pAct.Kind,
					Title: pAct.Title,
				})
			}
		}

		locked := !manage && settings.CompletionEnabled && len(unmet) > 0
		if settings.CompletionEnabled && rule.Mode != ModeNone {
			trackedCount++
			if status == StatusCompleted {
				completedCount++
			}
		}

		items[i] = ActivityProgress{
			ActivityID:         act.ID,
			Rule:               rule,
			Status:             status,
			Source:             source,
			CompletedAt:        completedAt,
			PrerequisiteIDs:    prereqIDs,
			Locked:             locked,
			UnmetPrerequisites: unmet,
		}
	}

	return CourseCompletion{
		CourseID:                 courseID,
		CompletionEnabled:        settings.CompletionEnabled,
		ShowCompletionConditions: settings.ShowCompletionConditions,
		TrackedCount:             trackedCount,
		CompletedCount:           completedCount,
		ProgressPercent:          calcPercent(completedCount, trackedCount),
		Activities:               items,
	}, nil
}

// GetCourseCompletionReport returns the instructor completion matrix across all
// enrolled students and tracked activities of courseID.
func (s *Service) GetCourseCompletionReport(ctx context.Context, actorID, courseID uuid.UUID) (CourseReport, error) {
	settings, err := s.courses.Settings(ctx, courseID)
	if err != nil {
		return CourseReport{}, fmt.Errorf("completion.GetCourseCompletionReport: %w", err)
	}
	if err = s.requireManage(ctx, actorID, rbac.ContextCourse, courseID); err != nil {
		return CourseReport{}, fmt.Errorf("completion.GetCourseCompletionReport: %w", err)
	}

	visibleActivities, err := s.activities.ListVisible(ctx, actorID, courseID)
	if err != nil {
		return CourseReport{}, fmt.Errorf("completion.GetCourseCompletionReport: %w", err)
	}
	allIDs := make([]uuid.UUID, len(visibleActivities))
	for i, act := range visibleActivities {
		allIDs[i] = act.ID
	}

	rules, err := s.store.ListRules(ctx, allIDs)
	if err != nil {
		return CourseReport{}, fmt.Errorf("completion.GetCourseCompletionReport: %w", err)
	}
	ruleByActivity := make(map[uuid.UUID]Rule, len(rules))
	for _, r := range rules {
		ruleByActivity[r.ActivityID] = r
	}

	trackedActivities := make([]ReportActivity, 0, len(visibleActivities))
	trackedIDs := make([]uuid.UUID, 0, len(visibleActivities))
	for _, act := range visibleActivities {
		rule, ok := ruleByActivity[act.ID]
		if !ok || rule.Mode == ModeNone {
			continue
		}
		trackedActivities = append(trackedActivities, ReportActivity{
			ID:    act.ID,
			Kind:  act.Kind,
			Title: act.Title,
			Mode:  rule.Mode,
		})
		trackedIDs = append(trackedIDs, act.ID)
	}

	studentIDs, err := s.roster.ActiveStudents(ctx, courseID)
	if err != nil {
		return CourseReport{}, fmt.Errorf("completion.GetCourseCompletionReport: %w", err)
	}
	participants, err := s.directory.Participants(ctx, studentIDs)
	if err != nil {
		return CourseReport{}, fmt.Errorf("completion.GetCourseCompletionReport: %w", err)
	}
	completions, err := s.store.ListCompletionsByUsers(ctx, trackedIDs, studentIDs)
	if err != nil {
		return CourseReport{}, fmt.Errorf("completion.GetCourseCompletionReport: %w", err)
	}

	type compKey struct {
		userID     uuid.UUID
		activityID uuid.UUID
	}
	compLookup := make(map[compKey]State, len(completions))
	for _, st := range completions {
		compLookup[compKey{userID: st.UserID, activityID: st.ActivityID}] = st
	}

	rows := make([]ReportStudentRow, 0, len(studentIDs))
	for _, uid := range studentIDs {
		p, ok := participants[uid]
		if !ok {
			continue
		}
		states := make([]State, len(trackedActivities))
		completedCount := 0
		for i, ta := range trackedActivities {
			st, found := compLookup[compKey{userID: uid, activityID: ta.ID}]
			if !found {
				src := SourceAuto
				if ta.Mode == ModeManual {
					src = SourceManual
				}
				st = defaultState(ta.ID, uid, src)
			}
			if st.Status == StatusCompleted {
				completedCount++
			}
			states[i] = st
		}
		rows = append(rows, ReportStudentRow{
			User:            p,
			TrackedCount:    len(trackedActivities),
			CompletedCount:  completedCount,
			ProgressPercent: calcPercent(completedCount, len(trackedActivities)),
			Completions:     states,
		})
	}
	slices.SortFunc(rows, func(a, b ReportStudentRow) int {
		if c := strings.Compare(strings.ToLower(a.User.FullName), strings.ToLower(b.User.FullName)); c != 0 {
			return c
		}
		return strings.Compare(strings.ToLower(a.User.Username), strings.ToLower(b.User.Username))
	})

	return CourseReport{
		CourseID:          courseID,
		CompletionEnabled: settings.CompletionEnabled,
		Activities:        trackedActivities,
		Students:          rows,
	}, nil
}

func defaultRule(activityID uuid.UUID) Rule {
	return Rule{
		ActivityID: activityID,
		Mode:       ModeNone,
	}
}

func defaultState(activityID, userID uuid.UUID, source string) State {
	return State{
		ActivityID: activityID,
		UserID:     userID,
		Status:     StatusIncomplete,
		Source:     source,
	}
}

func calcPercent(completed, total int) float64 {
	if total <= 0 {
		return 0
	}
	return math.Round((float64(completed)/float64(total))*10000) / 100
}

func gradePercent(score, maxScore float64) float64 {
	if maxScore <= 0 {
		return 100
	}
	pct := (score / maxScore) * 100
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return math.Round(pct*100) / 100
}

func applyGradeSignal(sig *Signals, score, maxScore float64) {
	sig.Graded = true
	pct := gradePercent(score, maxScore)
	if sig.GradePercent == nil || pct > *sig.GradePercent {
		sig.GradePercent = &pct
	}
}

func dedupeUUIDs(ids []uuid.UUID) []uuid.UUID {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[uuid.UUID]struct{}, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
