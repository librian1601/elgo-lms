package choice

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// Querier is the persistence used inside or outside transactions.
type Querier interface {
	GetSettings(ctx context.Context, activityID uuid.UUID) (Settings, error)
	LockSettings(ctx context.Context, activityID uuid.UUID) (Settings, error)
	ListOptions(ctx context.Context, activityID uuid.UUID) ([]Option, error)
	LockOptions(ctx context.Context, activityID uuid.UUID) ([]Option, error)
	ListResponses(ctx context.Context, activityID uuid.UUID) ([]Response, error)
	ListUserOptionIDs(ctx context.Context, activityID, userID uuid.UUID) ([]uuid.UUID, error)
	CountResponsesByOptionExcludingUser(ctx context.Context, activityID, userID uuid.UUID) (map[uuid.UUID]int64, error)
	DeleteUserResponses(ctx context.Context, activityID, userID uuid.UUID) error
	CreateResponse(ctx context.Context, response Response) (Response, error)
}

// Store is a Querier that also runs transactions and creates/updates choices
// atomically with their activity row.
type Store interface {
	Querier
	InTx(ctx context.Context, fn func(Querier) error) error
	CreateChoice(ctx context.Context, activity Activity, settings Settings, options []Option) (Activity, Settings, []Option, error)
	UpdateChoice(ctx context.Context, activityID uuid.UUID, changes ChoiceChanges) (Activity, Settings, []Option, error)
}

// Activities answers for the activity module.
type Activities interface {
	View(ctx context.Context, userID, activityID uuid.UUID) (Activity, bool, error)
	AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error
	AnnounceCreated(ctx context.Context, activity Activity, actorID uuid.UUID)
	AnnounceUpdated(ctx context.Context, activity Activity, actorID uuid.UUID)
}

// Enrolments answers for the course module.
type Enrolments interface {
	ActivelyEnrolled(ctx context.Context, courseID, userID uuid.UUID) (bool, error)
}

// Directory answers for iam. It omits emails the caller of ctx may not see.
type Directory interface {
	People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Person, error)
}

// Publisher is satisfied by *eventbus.Bus.
type Publisher interface {
	PublishAsync(ctx context.Context, event eventbus.Event) error
}

// Dependencies are what Service needs. All are required.
type Dependencies struct {
	Store      Store
	Activities Activities
	Enrolments Enrolments
	Directory  Directory
	Publisher  Publisher
	Logger     *slog.Logger
}

// Service implements Choice business rules and authorization checks.
type Service struct {
	store      Store
	activities Activities
	enrolments Enrolments
	directory  Directory
	publisher  Publisher
	logger     *slog.Logger
	now        func() time.Time
}

// NewService creates a Service.
func NewService(deps Dependencies) *Service {
	return &Service{
		store:      deps.Store,
		activities: deps.Activities,
		enrolments: deps.Enrolments,
		directory:  deps.Directory,
		publisher:  deps.Publisher,
		logger:     deps.Logger,
		now:        time.Now,
	}
}

type accessContext struct {
	activity Activity
	settings Settings
	manage   bool
	enrolled bool
}

func (s *Service) read(ctx context.Context, userID, activityID uuid.UUID) (accessContext, error) {
	act, manage, err := s.activities.View(ctx, userID, activityID)
	if err != nil {
		return accessContext{}, err
	}
	if act.Kind != KindChoice {
		return accessContext{}, fmt.Errorf("not a choice: %w", apperr.ErrNotFound)
	}
	settings, err := s.store.GetSettings(ctx, activityID)
	if err != nil {
		return accessContext{}, err
	}
	var enrolled bool
	if !manage {
		enrolled, err = s.enrolments.ActivelyEnrolled(ctx, act.CourseID, userID)
		if err != nil {
			return accessContext{}, err
		}
	}
	return accessContext{activity: act, settings: settings, manage: manage, enrolled: enrolled}, nil
}

// CreateChoice adds a choice poll to a section. Requires activity:manage.
func (s *Service) CreateChoice(ctx context.Context, actorID, courseID, sectionID uuid.UUID, input NewChoice) (Choice, error) {
	showResults := input.ShowResults
	if showResults == "" {
		showResults = ShowResultsAfterAnswer
	}
	if err := validShowResults(showResults); err != nil {
		return Choice{}, err
	}
	openAt := normalizeTime(input.OpenAt)
	closeAt := normalizeTime(input.CloseAt)
	if err := validateWindow(openAt, closeAt); err != nil {
		return Choice{}, err
	}
	normalizedOpts, err := validateNewOptions(input.Options)
	if err != nil {
		return Choice{}, err
	}
	if err = s.activities.AuthorizeSection(ctx, actorID, courseID, sectionID); err != nil {
		return Choice{}, fmt.Errorf("choice.CreateChoice: %w", err)
	}

	activityID, err := uuid.NewV7()
	if err != nil {
		return Choice{}, fmt.Errorf("choice.CreateChoice: %w", err)
	}
	options := make([]Option, len(normalizedOpts))
	for i, opt := range normalizedOpts {
		optID, idErr := uuid.NewV7()
		if idErr != nil {
			return Choice{}, fmt.Errorf("choice.CreateChoice: %w", idErr)
		}
		options[i] = Option{
			ID:         optID,
			ActivityID: activityID,
			Label:      opt.Label,
			MaxAnswers: opt.MaxAnswers,
			Position:   int32(i),
		}
	}

	act, settings, createdOpts, err := s.store.CreateChoice(ctx, Activity{
		ID:        activityID,
		CourseID:  courseID,
		SectionID: sectionID,
		Kind:      KindChoice,
		Title:     input.Title,
		Summary:   input.Summary,
		IsVisible: input.IsVisible,
		CreatedBy: actorID,
	}, Settings{
		ActivityID:    activityID,
		AllowUpdate:   input.AllowUpdate,
		AllowMultiple: input.AllowMultiple,
		ShowResults:   showResults,
		ShowNames:     input.ShowNames,
		OpenAt:        openAt,
		CloseAt:       closeAt,
	}, options)
	if err != nil {
		return Choice{}, fmt.Errorf("choice.CreateChoice: %w", err)
	}
	s.activities.AnnounceCreated(ctx, act, actorID)
	return s.assembleView(ctx, accessContext{
		activity: act, settings: settings, manage: true,
	}, actorID, createdOpts, nil)
}

// GetChoice returns the choice configuration, options, caller's selections,
// and visible results according to show_results / show_names.
func (s *Service) GetChoice(ctx context.Context, userID, activityID uuid.UUID) (Choice, error) {
	ac, err := s.read(ctx, userID, activityID)
	if err != nil {
		return Choice{}, fmt.Errorf("choice.GetChoice: %w", err)
	}
	options, err := s.store.ListOptions(ctx, activityID)
	if err != nil {
		return Choice{}, fmt.Errorf("choice.GetChoice: %w", err)
	}
	responses, err := s.store.ListResponses(ctx, activityID)
	if err != nil {
		return Choice{}, fmt.Errorf("choice.GetChoice: %w", err)
	}
	return s.assembleView(ctx, ac, userID, options, responses)
}

// UpdateChoice updates choice metadata, rules, and optionally options.
// Requires activity:manage.
func (s *Service) UpdateChoice(ctx context.Context, actorID, activityID uuid.UUID, changes ChoiceChanges) (Choice, error) {
	ac, err := s.read(ctx, actorID, activityID)
	if err != nil {
		return Choice{}, fmt.Errorf("choice.UpdateChoice: %w", err)
	}
	if !ac.manage {
		return Choice{}, fmt.Errorf("choice.UpdateChoice: %w", apperr.ErrForbidden)
	}
	if changes.ShowResults != nil {
		if err = validShowResults(*changes.ShowResults); err != nil {
			return Choice{}, err
		}
	}
	if changes.Options != nil {
		normalized, optErr := validateUpsertOptions(changes.Options)
		if optErr != nil {
			return Choice{}, optErr
		}
		changes.Options = normalized
	}

	act, settings, options, err := s.store.UpdateChoice(ctx, activityID, changes)
	if err != nil {
		return Choice{}, fmt.Errorf("choice.UpdateChoice: %w", err)
	}
	s.activities.AnnounceUpdated(ctx, act, actorID)

	responses, err := s.store.ListResponses(ctx, activityID)
	if err != nil {
		return Choice{}, fmt.Errorf("choice.UpdateChoice: %w", err)
	}
	return s.assembleView(ctx, accessContext{
		activity: act, settings: settings, manage: true,
	}, actorID, options, responses)
}

// SubmitResponse records or updates a participant's choice selection(s) under
// row-level locks on choice_options so concurrent voters never exceed
// max_answers.
func (s *Service) SubmitResponse(ctx context.Context, userID, activityID uuid.UUID, optionIDs []uuid.UUID) (Choice, error) {
	if err := validateSelectedOptionIDs(optionIDs); err != nil {
		return Choice{}, err
	}
	ac, err := s.read(ctx, userID, activityID)
	if err != nil {
		return Choice{}, fmt.Errorf("choice.SubmitResponse: %w", err)
	}
	if !ac.manage && !ac.enrolled {
		return Choice{}, fmt.Errorf("choice.SubmitResponse: %w", apperr.ErrForbidden)
	}

	now := s.now().UTC()
	err = s.store.InTx(ctx, func(q Querier) error {
		settings, txErr := q.LockSettings(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		lockedOptions, txErr := q.LockOptions(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if settings.OpenAt != nil && now.Before(*settings.OpenAt) {
			return apperr.Conflict("choice_not_open", "this choice is not open yet")
		}
		if settings.CloseAt != nil && !now.Before(*settings.CloseAt) {
			return apperr.Conflict("choice_closed", "this choice is closed")
		}
		if !settings.AllowMultiple && len(optionIDs) > 1 {
			return apperr.Invalid("option_ids", "only one option may be selected")
		}

		byID := make(map[uuid.UUID]Option, len(lockedOptions))
		for _, opt := range lockedOptions {
			byID[opt.ID] = opt
		}
		for _, optID := range optionIDs {
			if _, ok := byID[optID]; !ok {
				return apperr.Invalid("option_ids", "contains an unknown option")
			}
		}

		existing, txErr := q.ListUserOptionIDs(ctx, activityID, userID)
		if txErr != nil {
			return txErr
		}
		if len(existing) > 0 && !settings.AllowUpdate {
			return apperr.Conflict("choice_update_not_allowed", "updating your choice is not allowed")
		}

		counts, txErr := q.CountResponsesByOptionExcludingUser(ctx, activityID, userID)
		if txErr != nil {
			return txErr
		}
		for _, optID := range optionIDs {
			opt := byID[optID]
			if opt.MaxAnswers != nil && counts[optID] >= int64(*opt.MaxAnswers) {
				return apperr.Conflict("choice_option_full", "selected option has reached its maximum number of responses")
			}
		}

		if txErr = q.DeleteUserResponses(ctx, activityID, userID); txErr != nil {
			return txErr
		}
		for _, optID := range optionIDs {
			respID, idErr := uuid.NewV7()
			if idErr != nil {
				return idErr
			}
			if _, createErr := q.CreateResponse(ctx, Response{
				ID:         respID,
				ActivityID: activityID,
				OptionID:   optID,
				UserID:     userID,
			}); createErr != nil {
				return createErr
			}
		}
		return nil
	})
	if err != nil {
		return Choice{}, fmt.Errorf("choice.SubmitResponse: %w", err)
	}

	s.publish(ctx, ResponseSubmitted{
		ActivityID: activityID,
		CourseID:   ac.activity.CourseID,
		UserID:     userID,
		OptionIDs:  slices.Clone(optionIDs),
		OccurredAt: now,
	})
	return s.GetChoice(ctx, userID, activityID)
}

// ExportCSV renders all responses of a choice as a UTF-8 BOM CSV with formula
// escaping. Requires activity:manage.
func (s *Service) ExportCSV(ctx context.Context, actorID, activityID uuid.UUID) (CSVExport, error) {
	ac, err := s.read(ctx, actorID, activityID)
	if err != nil {
		return CSVExport{}, fmt.Errorf("choice.ExportCSV: %w", err)
	}
	if !ac.manage {
		return CSVExport{}, fmt.Errorf("choice.ExportCSV: %w", apperr.ErrForbidden)
	}
	options, err := s.store.ListOptions(ctx, activityID)
	if err != nil {
		return CSVExport{}, fmt.Errorf("choice.ExportCSV: %w", err)
	}
	responses, err := s.store.ListResponses(ctx, activityID)
	if err != nil {
		return CSVExport{}, fmt.Errorf("choice.ExportCSV: %w", err)
	}
	view, err := s.assembleView(ctx, ac, actorID, options, responses)
	if err != nil {
		return CSVExport{}, fmt.Errorf("choice.ExportCSV: %w", err)
	}
	content, err := csvBytes(view.Options)
	if err != nil {
		return CSVExport{}, fmt.Errorf("choice.ExportCSV: %w", err)
	}
	slug := storage.SanitizeFilename(ac.activity.Title)
	if slug == "" {
		slug = "choice"
	}
	return CSVExport{
		Filename: fmt.Sprintf("choice-%s.csv", slug),
		Content:  content,
	}, nil
}

func (s *Service) assembleView(ctx context.Context, ac accessContext, userID uuid.UUID, options []Option, responses []Response) (Choice, error) {
	now := s.now().UTC()
	myOptionIDs := make([]uuid.UUID, 0)
	distinctUsers := make(map[uuid.UUID]struct{})
	responsesByOption := make(map[uuid.UUID][]Response, len(options))

	for _, resp := range responses {
		distinctUsers[resp.UserID] = struct{}{}
		responsesByOption[resp.OptionID] = append(responsesByOption[resp.OptionID], resp)
		if resp.UserID == userID {
			myOptionIDs = append(myOptionIDs, resp.OptionID)
		}
	}

	open := isOpenWindow(ac.settings.OpenAt, ac.settings.CloseAt, now)
	closed := isClosedWindow(ac.settings.CloseAt, now)
	hasAnswered := len(myOptionIDs) > 0
	resultsVisible := canSeeResults(ac.settings.ShowResults, ac.manage, hasAnswered, closed)
	showRespondents := resultsVisible && (ac.manage || ac.settings.ShowNames)
	canRespond := (ac.manage || ac.enrolled) && open && (!hasAnswered || ac.settings.AllowUpdate)

	var people map[uuid.UUID]Person
	if showRespondents && len(distinctUsers) > 0 {
		ids := make([]uuid.UUID, 0, len(distinctUsers))
		for id := range distinctUsers {
			ids = append(ids, id)
		}
		var err error
		people, err = s.directory.People(ctx, ids)
		if err != nil {
			return Choice{}, fmt.Errorf("choice.assembleView: %w", err)
		}
	}

	optViews := make([]OptionView, len(options))
	for i, opt := range options {
		optResponses := responsesByOption[opt.ID]
		count := len(optResponses)
		view := OptionView{Option: opt}
		if opt.MaxAnswers != nil {
			rem := max(int(*opt.MaxAnswers)-count, 0)
			view.RemainingSlots = &rem
			view.IsFull = rem == 0
		}
		if resultsVisible {
			c := count
			view.ResponseCount = &c
		}
		if showRespondents {
			respondents := make([]RespondentView, len(optResponses))
			for j, resp := range optResponses {
				p := people[resp.UserID]
				fullName := p.FullName
				if fullName == "" {
					fullName = resp.UserID.String()
				}
				respondents[j] = RespondentView{
					UserID:      resp.UserID,
					FullName:    fullName,
					Email:       p.Email,
					AvatarURL:   p.AvatarURL,
					RespondedAt: resp.CreatedAt,
				}
			}
			view.Respondents = respondents
		}
		optViews[i] = view
	}

	var totalResponses *int
	if resultsVisible {
		t := len(distinctUsers)
		totalResponses = &t
	}

	return Choice{
		Activity:       ac.activity,
		Settings:       ac.settings,
		Options:        optViews,
		MyOptionIDs:    myOptionIDs,
		TotalResponses: totalResponses,
		ResultsVisible: resultsVisible,
		IsOpen:         open,
		CanRespond:     canRespond,
		CanManage:      ac.manage,
	}, nil
}

func (s *Service) publish(ctx context.Context, event eventbus.Event) {
	if s.publisher == nil {
		return
	}
	if err := s.publisher.PublishAsync(ctx, event); err != nil {
		s.logger.WarnContext(ctx, "choice: publish event",
			slog.String("event", event.EventName()), slog.Any("error", err))
	}
}
