package coursetransfer

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/assignment"
	"github.com/librian1601/elgo-lms/backend/internal/modules/choice"
	"github.com/librian1601/elgo-lms/backend/internal/modules/completion"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/database"
	"github.com/librian1601/elgo-lms/backend/internal/modules/feedback"
	"github.com/librian1601/elgo-lms/backend/internal/modules/forum"
	"github.com/librian1601/elgo-lms/backend/internal/modules/glossary"
	"github.com/librian1601/elgo-lms/backend/internal/modules/h5p"
	"github.com/librian1601/elgo-lms/backend/internal/modules/imscp"
	"github.com/librian1601/elgo-lms/backend/internal/modules/lesson"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
	"github.com/librian1601/elgo-lms/backend/internal/modules/scorm"
	"github.com/librian1601/elgo-lms/backend/internal/modules/stickynotes"
	"github.com/librian1601/elgo-lms/backend/internal/modules/wiki"
	"github.com/librian1601/elgo-lms/backend/internal/modules/workshop"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/imagecheck"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

const (
	courseImageStoragePrefix = "courses/images/"
	maxCourseCodeRunes       = 50
	maxInlineMediaDimension  = 4096
	maxCoverImageDimension   = 4096
)

// Service orchestrates Course Clone and Portable .elgo Backup/Restore.
type Service struct {
	deps   Dependencies
	logger *slog.Logger
	now    func() time.Time
}

// NewService constructs a Service.
func NewService(deps Dependencies, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	if deps.AppVersion == "" {
		deps.AppVersion = "dev"
	}
	return &Service{deps: deps, logger: logger, now: time.Now}
}

// AuthorizeRestore checks before reading a potentially large multipart body
// that actorID holds course:create in at least one scope.
func (s *Service) AuthorizeRestore(ctx context.Context, actorID uuid.UUID) error {
	scopes, err := s.deps.Authorizer.Scopes(ctx, actorID, course.CapCourseCreate)
	if err != nil {
		return fmt.Errorf("coursetransfer.AuthorizeRestore: %w", err)
	}
	if len(scopes) == 0 {
		return fmt.Errorf("coursetransfer.AuthorizeRestore: missing %s: %w", course.CapCourseCreate, apperr.ErrForbidden)
	}
	return nil
}

func (s *Service) requireCourseEdit(ctx context.Context, actorID, courseID uuid.UUID) error {
	allowed, err := s.deps.Authorizer.Can(ctx, actorID, course.CapCourseEdit, rbac.ContextCourse, &courseID)
	if err != nil {
		return err
	}
	if !allowed {
		return fmt.Errorf("coursetransfer: missing %s: %w", course.CapCourseEdit, apperr.ErrForbidden)
	}
	return nil
}

func (s *Service) requireCategoryCreate(ctx context.Context, actorID, categoryID uuid.UUID) error {
	allowed, err := s.deps.Authorizer.Can(ctx, actorID, course.CapCourseCreate, rbac.ContextCategory, &categoryID)
	if err != nil {
		return err
	}
	if !allowed {
		return fmt.Errorf("coursetransfer: missing %s: %w", course.CapCourseCreate, apperr.ErrForbidden)
	}
	return nil
}

// ---- Snapshot loading (0 cross-module SQL; every table read via its owning port) ----

type activitySnapshot struct {
	Activity    activity.Activity
	Owned       activity.OwnedDetail
	Assignment  *assignment.Settings
	Quiz        *quiz.QuizTransfer
	Forum       *forum.Settings
	Choice      *choice.TransferData
	Feedback    *feedback.TransferData
	Glossary    *glossary.Settings
	StickyNotes *stickynotes.TransferData
	Wiki        *wiki.Settings
	Lesson      *lesson.TransferData
	Workshop    *workshop.TransferData
	Database    *database.TransferData
	Imscp       *imscp.TransferData
	Scorm       *scorm.TransferData
	H5p         *h5p.TransferData
}

type courseSnapshot struct {
	Course     course.Course
	Tags       []string
	Sections   []course.Section
	Media      []activity.CourseMedia
	Bank       quiz.BankTransfer
	Activities []activitySnapshot
	Completion completion.CourseTransfer
}

func (s *Service) loadCourseSnapshot(ctx context.Context, courseID uuid.UUID) (courseSnapshot, error) {
	var snap courseSnapshot
	err := s.deps.Tx.WithTx(ctx, func(tx pgx.Tx) error {
		cs, err := s.deps.Courses.ExportForTransferInTx(ctx, tx, courseID)
		if err != nil {
			return err
		}
		snap.Course = cs.Course
		snap.Tags = cs.Tags
		snap.Sections = cs.Sections

		media, err := s.deps.Activities.ListCourseMediaInTx(ctx, tx, courseID)
		if err != nil {
			return err
		}
		snap.Media = media

		bank, err := s.deps.Quizzes.ExportBankInTx(ctx, tx, courseID)
		if err != nil {
			return err
		}
		snap.Bank = bank

		acts, err := s.deps.Activities.ListCourseActivitiesInTx(ctx, tx, courseID)
		if err != nil {
			return err
		}
		// Keep only activities belonging to live sections, ordered by section
		// position and then activity position.
		secPos := make(map[uuid.UUID]int32, len(snap.Sections))
		for _, sec := range snap.Sections {
			secPos[sec.ID] = sec.Position
		}
		liveActs := make([]activity.Activity, 0, len(acts))
		for _, act := range acts {
			if _, ok := secPos[act.SectionID]; ok {
				liveActs = append(liveActs, act)
			}
		}
		slices.SortStableFunc(liveActs, func(a, b activity.Activity) int {
			if sa, sb := secPos[a.SectionID], secPos[b.SectionID]; sa != sb {
				if sa < sb {
					return -1
				}
				return 1
			}
			if a.Position < b.Position {
				return -1
			}
			if a.Position > b.Position {
				return 1
			}
			return 0
		})

		actIDs := make([]uuid.UUID, len(liveActs))
		snap.Activities = make([]activitySnapshot, len(liveActs))
		for i, act := range liveActs {
			actIDs[i] = act.ID
			item, loadErr := s.loadActivitySnapshot(ctx, tx, act)
			if loadErr != nil {
				return loadErr
			}
			snap.Activities[i] = item
		}

		comp, err := s.deps.Completions.ExportCourseTransferInTx(ctx, tx, actIDs)
		if err != nil {
			return err
		}
		snap.Completion = comp
		return nil
	})
	if err != nil {
		return courseSnapshot{}, err
	}
	return snap, nil
}

func (s *Service) loadActivitySnapshot(ctx context.Context, tx pgx.Tx, act activity.Activity) (activitySnapshot, error) {
	item := activitySnapshot{Activity: act}
	switch act.Kind {
	case activity.KindResource, activity.KindPage, activity.KindTextMedia, activity.KindFolder, activity.KindBook:
		owned, err := s.deps.Activities.ExportOwnedDetailInTx(ctx, tx, act)
		if err != nil {
			return activitySnapshot{}, err
		}
		item.Owned = owned
	case activity.KindAssignment:
		v, err := s.deps.Assignments.ExportInTx(ctx, tx, act.ID)
		if err != nil {
			return activitySnapshot{}, err
		}
		item.Assignment = &v
	case activity.KindQuiz:
		v, err := s.deps.Quizzes.ExportQuizInTx(ctx, tx, act.ID)
		if err != nil {
			return activitySnapshot{}, err
		}
		item.Quiz = &v
	case activity.KindForum:
		v, err := s.deps.Forums.ExportInTx(ctx, tx, act.ID)
		if err != nil {
			return activitySnapshot{}, err
		}
		item.Forum = &v
	case activity.KindChoice:
		v, err := s.deps.Choices.ExportInTx(ctx, tx, act.ID)
		if err != nil {
			return activitySnapshot{}, err
		}
		item.Choice = &v
	case activity.KindAttendance:
		// Attendance stores no activity-level settings table; only sessions/records
		// (which are learner data and never copied).
	case activity.KindFeedback:
		v, err := s.deps.Feedbacks.ExportInTx(ctx, tx, act.ID)
		if err != nil {
			return activitySnapshot{}, err
		}
		item.Feedback = &v
	case activity.KindGlossary:
		v, err := s.deps.Glossaries.ExportInTx(ctx, tx, act.ID)
		if err != nil {
			return activitySnapshot{}, err
		}
		item.Glossary = &v
	case activity.KindStickyNotes:
		v, err := s.deps.StickyNotes.ExportInTx(ctx, tx, act.ID)
		if err != nil {
			return activitySnapshot{}, err
		}
		item.StickyNotes = &v
	case activity.KindWiki:
		v, err := s.deps.Wikis.ExportInTx(ctx, tx, act.ID)
		if err != nil {
			return activitySnapshot{}, err
		}
		item.Wiki = &v
	case activity.KindLesson:
		v, err := s.deps.Lessons.ExportInTx(ctx, tx, act.ID)
		if err != nil {
			return activitySnapshot{}, err
		}
		item.Lesson = &v
	case activity.KindWorkshop:
		v, err := s.deps.Workshops.ExportInTx(ctx, tx, act.ID)
		if err != nil {
			return activitySnapshot{}, err
		}
		item.Workshop = &v
	case activity.KindDatabase:
		v, err := s.deps.Databases.ExportInTx(ctx, tx, act.ID)
		if err != nil {
			return activitySnapshot{}, err
		}
		item.Database = &v
	case activity.KindImscp:
		v, err := s.deps.Imscps.ExportInTx(ctx, tx, act.ID)
		if err != nil {
			return activitySnapshot{}, err
		}
		item.Imscp = &v
	case activity.KindScorm:
		v, err := s.deps.Scorms.ExportInTx(ctx, tx, act.ID)
		if err != nil {
			return activitySnapshot{}, err
		}
		item.Scorm = &v
	case activity.KindH5p:
		v, err := s.deps.H5ps.ExportInTx(ctx, tx, act.ID)
		if err != nil {
			return activitySnapshot{}, err
		}
		item.H5p = &v
	default:
		return activitySnapshot{}, fmt.Errorf("coursetransfer: unsupported activity kind %q", act.Kind)
	}
	return item, nil
}

// ---- Storage helpers & cleanup ----

func (s *Service) cleanupStorageKeys(ctx context.Context, keys []string) {
	if len(keys) == 0 || s.deps.Files == nil {
		return
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	if err := pkgzip.Remove(cleanupCtx, s.deps.Files, keys); err != nil {
		s.logger.WarnContext(ctx, "coursetransfer: failed to clean up storage objects after rollback",
			slog.Int("count", len(keys)), slog.Any("error", err))
	}
}

func (s *Service) copyStorageObject(ctx context.Context, srcKey, dstKey, contentType string) (int64, error) {
	rc, info, err := s.deps.Files.Open(ctx, srcKey)
	if err != nil {
		return 0, fmt.Errorf("open source object %s: %w", srcKey, err)
	}
	defer func() {
		if closeErr := rc.Close(); closeErr != nil {
			s.logger.WarnContext(ctx, "coursetransfer: close source storage object", slog.String("key", srcKey), slog.Any("error", closeErr))
		}
	}()
	if contentType == "" {
		contentType = info.ContentType
	}
	putInfo, err := s.deps.Files.Put(ctx, dstKey, rc, info.Size, contentType)
	if err != nil {
		return 0, fmt.Errorf("put target object %s: %w", dstKey, err)
	}
	return putInfo.Size, nil
}

func (s *Service) readStorageBytes(ctx context.Context, key string, limit int64) ([]byte, error) {
	rc, _, err := s.deps.Files.Open(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("open object %s: %w", key, err)
	}
	defer func() {
		if closeErr := rc.Close(); closeErr != nil {
			s.logger.WarnContext(ctx, "coursetransfer: close storage object", slog.String("key", key), slog.Any("error", closeErr))
		}
	}()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read object %s: %w", key, err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("object %s exceeds size limit", key)
	}
	return data, nil
}

// ---- Part 2: Course Clone ----

// Clone duplicates sourceCourseID (structure, settings, media, question bank,
// all active activities, completion rules & prerequisites) into a new course
// with zero learner data.
func (s *Service) Clone(ctx context.Context, actorID, sourceCourseID uuid.UUID, input CloneInput) (TransferResult, error) {
	title := strings.TrimSpace(input.Title)
	shortName := strings.TrimSpace(input.ShortName)
	if title == "" {
		return TransferResult{}, apperr.Invalid("title", "is required")
	}
	if shortName == "" {
		return TransferResult{}, apperr.Invalid("short_name", "is required")
	}
	code := deriveCourseCode(input.Code, shortName)

	snap, err := s.loadCourseSnapshot(ctx, sourceCourseID)
	if err != nil {
		return TransferResult{}, fmt.Errorf("coursetransfer.Clone: %w", err)
	}
	if err = s.requireCourseEdit(ctx, actorID, sourceCourseID); err != nil {
		return TransferResult{}, fmt.Errorf("coursetransfer.Clone: %w", err)
	}
	targetCatID := snap.Course.CategoryID
	if input.CategoryID != nil {
		targetCatID = *input.CategoryID
	}
	if targetCatID == uuid.Nil {
		return TransferResult{}, apperr.Invalid("category_id", "unknown category")
	}
	if err = s.requireCategoryCreate(ctx, actorID, targetCatID); err != nil {
		return TransferResult{}, fmt.Errorf("coursetransfer.Clone: %w", err)
	}

	newCourseID, err := uuid.NewV7()
	if err != nil {
		return TransferResult{}, fmt.Errorf("coursetransfer.Clone: %w", err)
	}

	var writtenKeys []string
	committed := false
	defer func() {
		if !committed {
			s.cleanupStorageKeys(ctx, writtenKeys)
		}
	}()

	// Copy course cover image (re-validated & EXIF-stripped).
	var newCoverKey *string
	if snap.Course.ImageStorageKey != nil && *snap.Course.ImageStorageKey != "" {
		rawCover, readErr := s.readStorageBytes(ctx, *snap.Course.ImageStorageKey, course.MaxImageSize)
		if readErr != nil {
			return TransferResult{}, fmt.Errorf("coursetransfer.Clone: cover image: %w", readErr)
		}
		img, valErr := imagecheck.Validate(rawCover, imagecheck.Limits{
			MaxBytes:     course.MaxImageSize,
			MaxDimension: maxCoverImageDimension,
		})
		if valErr != nil {
			return TransferResult{}, fmt.Errorf("coursetransfer.Clone: cover image: %w", valErr)
		}
		name, nameErr := imagecheck.ObjectName(img.Format)
		if nameErr != nil {
			return TransferResult{}, fmt.Errorf("coursetransfer.Clone: cover image: %w", nameErr)
		}
		dstKey := courseImageStoragePrefix + name
		if _, putErr := s.deps.Files.Put(ctx, dstKey, bytes.NewReader(img.Data), int64(len(img.Data)), img.ContentType); putErr != nil {
			return TransferResult{}, fmt.Errorf("coursetransfer.Clone: cover image: %w", putErr)
		}
		writtenKeys = append(writtenKeys, dstKey)
		newCoverKey = &dstKey
	}

	// Copy inline course_media and build old-URL -> new-URL map.
	urlMap := make(map[string]string, len(snap.Media))
	newMedia := make([]activity.CourseMedia, 0, len(snap.Media))
	for _, m := range snap.Media {
		rawImg, readErr := s.readStorageBytes(ctx, m.StorageKey, activity.MaxInlineMediaSize)
		if readErr != nil {
			return TransferResult{}, fmt.Errorf("coursetransfer.Clone: course media: %w", readErr)
		}
		img, valErr := imagecheck.Validate(rawImg, imagecheck.Limits{
			MaxBytes:     activity.MaxInlineMediaSize,
			MaxDimension: maxInlineMediaDimension,
		})
		if valErr != nil {
			return TransferResult{}, fmt.Errorf("coursetransfer.Clone: course media: %w", valErr)
		}
		newFilename, nameErr := imagecheck.ObjectName(img.Format)
		if nameErr != nil {
			return TransferResult{}, fmt.Errorf("coursetransfer.Clone: course media: %w", nameErr)
		}
		mediaID, idErr := uuid.NewV7()
		if idErr != nil {
			return TransferResult{}, fmt.Errorf("coursetransfer.Clone: course media: %w", idErr)
		}
		dstKey := fmt.Sprintf("courses/%s/media/%s", newCourseID, newFilename)
		info, putErr := s.deps.Files.Put(ctx, dstKey, bytes.NewReader(img.Data), int64(len(img.Data)), img.ContentType)
		if putErr != nil {
			return TransferResult{}, fmt.Errorf("coursetransfer.Clone: course media: %w", putErr)
		}
		writtenKeys = append(writtenKeys, dstKey)
		urlMap[mediaURL(m.Filename)] = mediaURL(newFilename)
		newMedia = append(newMedia, activity.CourseMedia{
			ID:          mediaID,
			CourseID:    newCourseID,
			Filename:    newFilename,
			StorageKey:  dstKey,
			ContentType: img.ContentType,
			SizeBytes:   info.Size,
			Width:       int32(img.Width),  // #nosec G115 -- bounded by maxInlineMediaDimension
			Height:      int32(img.Height), // #nosec G115 -- bounded by maxInlineMediaDimension
			UploadedBy:  actorID,
		})
	}

	// Pre-allocate activity UUIDs and copy all activity-level storage objects
	// (resource files, folder files, imscp/scorm/h5p packages) before DB tx.
	actMap := make(map[uuid.UUID]uuid.UUID, len(snap.Activities))
	prepared := make([]preparedActivity, len(snap.Activities))
	for i, item := range snap.Activities {
		newActID, idErr := uuid.NewV7()
		if idErr != nil {
			return TransferResult{}, fmt.Errorf("coursetransfer.Clone: %w", idErr)
		}
		actMap[item.Activity.ID] = newActID
		pa, keys, prepErr := s.prepareClonedActivityStorage(ctx, actorID, newCourseID, newActID, item)
		writtenKeys = append(writtenKeys, keys...)
		if prepErr != nil {
			return TransferResult{}, fmt.Errorf("coursetransfer.Clone: %w", prepErr)
		}
		prepared[i] = pa
	}

	rewriter := newURLRewriter(urlMap)
	forceLang, err := s.deps.Courses.ResolveForceLanguageForTransfer(ctx, snap.Course.ForceLanguage)
	if err != nil {
		return TransferResult{}, fmt.Errorf("coursetransfer.Clone: %w", err)
	}

	status := course.StatusDraft
	if input.Status != nil && *input.Status != "" {
		status = *input.Status
	}
	visibility := snap.Course.Visibility
	if input.Visibility != nil && *input.Visibility != "" {
		visibility = *input.Visibility
	}
	visible := snap.Course.Visible
	if input.Visible != nil {
		visible = *input.Visible
	}

	targetCourse := snap.Course
	targetCourse.ID = newCourseID
	targetCourse.CategoryID = targetCatID
	targetCourse.Code = code
	targetCourse.Title = title
	targetCourse.ShortName = shortName
	targetCourse.Summary = rewriter.replace(snap.Course.Summary)
	targetCourse.Status = status
	targetCourse.Visibility = visibility
	targetCourse.Visible = visible
	targetCourse.ImageStorageKey = newCoverKey
	targetCourse.ForceLanguage = forceLang
	targetCourse.IDNumber = nil
	targetCourse.EnrollmentKey = nil
	targetCourse.CreatedBy = actorID

	targetSections := make([]course.Section, len(snap.Sections))
	for i, sec := range snap.Sections {
		sec.Summary = rewriter.replace(sec.Summary)
		targetSections[i] = sec
	}

	result, announcements, err := s.persistTransferredCourse(
		ctx, actorID, targetCourse, snap.Tags, targetSections, snap.Sections,
		newMedia, snap.Bank, prepared, actMap, snap.Completion, rewriter, false,
	)
	if err != nil {
		return TransferResult{}, fmt.Errorf("coursetransfer.Clone: %w", err)
	}
	committed = true
	s.announcePostCommit(ctx, actorID, announcements)
	s.logger.InfoContext(ctx, "course cloned",
		slog.String("actor_id", actorID.String()),
		slog.String("source_course_id", sourceCourseID.String()),
		slog.String("target_course_id", result.Course.ID.String()),
		slog.Int("sections", len(result.Sections)),
		slog.Int("activities", len(prepared)),
		slog.Int("questions", len(snap.Bank.Questions)),
		slog.Int("media_files", len(newMedia)),
	)
	return result, nil
}

type preparedActivity struct {
	source           activitySnapshot
	targetActivityID uuid.UUID
	sourceSectionID  uuid.UUID
	owned            activity.OwnedDetail
	imscpPkg         *imscp.Package
	imscpFiles       pkgzip.StoredFiles
	scormPkg         *scorm.Package
	scormFiles       pkgzip.StoredFiles
	h5pPkg           *h5p.Package
	h5pFiles         pkgzip.StoredFiles
}

func (s *Service) prepareClonedActivityStorage(
	ctx context.Context,
	actorID, targetCourseID, targetActivityID uuid.UUID,
	src activitySnapshot,
) (preparedActivity, []string, error) {
	pa := preparedActivity{
		source:           src,
		targetActivityID: targetActivityID,
		sourceSectionID:  src.Activity.SectionID,
		owned:            src.Owned,
	}
	var keys []string

	switch src.Activity.Kind {
	case activity.KindResource:
		if src.Owned.Resource != nil && src.Owned.Resource.Type == activity.ResourceFile && src.Owned.Resource.StorageKey != nil {
			resCopy := *src.Owned.Resource
			dstKey := fmt.Sprintf("courses/%s/activities/%s/%s", targetCourseID, targetActivityID, uuid.NewString())
			mimeType := ""
			if resCopy.MimeType != nil {
				mimeType = *resCopy.MimeType
			}
			size, err := s.copyStorageObject(ctx, *resCopy.StorageKey, dstKey, mimeType)
			if err != nil {
				return preparedActivity{}, keys, err
			}
			keys = append(keys, dstKey)
			resCopy.StorageKey = &dstKey
			resCopy.FileSize = &size
			pa.owned.Resource = &resCopy
		}
	case activity.KindFolder:
		copiedFiles := make([]activity.FolderFile, len(src.Owned.FolderFiles))
		for i, f := range src.Owned.FolderFiles {
			dstKey := fmt.Sprintf("courses/%s/activities/%s/folder/%s", targetCourseID, targetActivityID, uuid.NewString())
			size, err := s.copyStorageObject(ctx, f.StorageKey, dstKey, f.ContentType)
			if err != nil {
				return preparedActivity{}, keys, err
			}
			keys = append(keys, dstKey)
			f.StorageKey = dstKey
			f.SizeBytes = size
			copiedFiles[i] = f
		}
		pa.owned.FolderFiles = copiedFiles
	case activity.KindImscp:
		if src.Imscp == nil {
			return preparedActivity{}, keys, apperr.Invalid("imscp", "missing imscp package data")
		}
		pkg, files, written, err := s.deps.Imscps.StoreCopiedPackage(ctx, actorID, targetCourseID, targetActivityID, *src.Imscp)
		keys = append(keys, written...)
		if err != nil {
			return preparedActivity{}, keys, err
		}
		pa.imscpPkg = &pkg
		pa.imscpFiles = files
	case activity.KindScorm:
		if src.Scorm == nil {
			return preparedActivity{}, keys, apperr.Invalid("scorm", "missing scorm package data")
		}
		pkg, files, written, err := s.deps.Scorms.StoreCopiedPackage(ctx, actorID, targetCourseID, targetActivityID, *src.Scorm)
		keys = append(keys, written...)
		if err != nil {
			return preparedActivity{}, keys, err
		}
		pa.scormPkg = &pkg
		pa.scormFiles = files
	case activity.KindH5p:
		if src.H5p == nil {
			return preparedActivity{}, keys, apperr.Invalid("h5p", "missing h5p package data")
		}
		pkg, files, written, err := s.deps.H5ps.StoreCopiedPackage(ctx, actorID, targetCourseID, targetActivityID, *src.H5p)
		keys = append(keys, written...)
		if err != nil {
			return preparedActivity{}, keys, err
		}
		pa.h5pPkg = &pkg
		pa.h5pFiles = files
	}
	return pa, keys, nil
}

// ---- Part 3A: Export Backup (.elgo) ----

// ExportBackup packages sourceCourseID into a self-contained portable .elgo ZIP
// archive with zero personal or learner data.
func (s *Service) ExportBackup(ctx context.Context, actorID, sourceCourseID uuid.UUID) (BackupStream, error) {
	snap, err := s.loadCourseSnapshot(ctx, sourceCourseID)
	if err != nil {
		return BackupStream{}, fmt.Errorf("coursetransfer.ExportBackup: %w", err)
	}
	if err = s.requireCourseEdit(ctx, actorID, sourceCourseID); err != nil {
		return BackupStream{}, fmt.Errorf("coursetransfer.ExportBackup: %w", err)
	}

	var assets []backupAssetWrite
	var packages []backupPackageWrite

	// Cover image.
	var coverAssetPath string
	if snap.Course.ImageStorageKey != nil && *snap.Course.ImageStorageKey != "" {
		coverAssetPath = "assets/cover" + assetExt(*snap.Course.ImageStorageKey, ".png")
		assets = append(assets, backupAssetWrite{archivePath: coverAssetPath, storageKey: *snap.Course.ImageStorageKey})
	}

	// Inline course media -> portable elgo-media://med_XXXX references.
	exportURLMap := make(map[string]string, len(snap.Media))
	mediaRecords := make([]MediaRecord, len(snap.Media))
	for i, m := range snap.Media {
		key := fmt.Sprintf("med_%04d", i+1)
		assetPath := fmt.Sprintf("assets/media/%s%s", key, assetExt(m.Filename, ".png"))
		exportURLMap[mediaURL(m.Filename)] = mediaPlaceholder(key)
		mediaRecords[i] = MediaRecord{Key: key, AssetPath: assetPath, ContentType: m.ContentType}
		assets = append(assets, backupAssetWrite{archivePath: assetPath, storageKey: m.StorageKey})
	}
	rewriter := newURLRewriter(exportURLMap)

	// Sections.
	secKeyByID := make(map[uuid.UUID]string, len(snap.Sections))
	secRecords := make([]SectionRecord, len(snap.Sections))
	for i, sec := range snap.Sections {
		key := fmt.Sprintf("sec_%04d", i+1)
		secKeyByID[sec.ID] = key
		secRecords[i] = SectionRecord{
			Key:       key,
			Title:     sec.Title,
			Summary:   rewriter.replace(sec.Summary),
			Position:  sec.Position,
			IsVisible: sec.IsVisible,
		}
	}

	// Question bank categories & questions.
	catKeyByID := make(map[uuid.UUID]string, len(snap.Bank.Categories))
	for i, c := range snap.Bank.Categories {
		catKeyByID[c.ID] = fmt.Sprintf("qcat_%04d", i+1)
	}
	catRecords := make([]QuestionCategoryRecord, len(snap.Bank.Categories))
	for i, c := range snap.Bank.Categories {
		parentKey := ""
		if c.ParentID != nil {
			parentKey = catKeyByID[*c.ParentID]
		}
		catRecords[i] = QuestionCategoryRecord{
			Key:         catKeyByID[c.ID],
			ParentKey:   parentKey,
			Name:        c.Name,
			Description: rewriter.replace(c.Description),
			Position:    c.Position,
			IsDefault:   c.IsDefault,
		}
	}

	qKeyByID := make(map[uuid.UUID]string, len(snap.Bank.Questions))
	qRecords := make([]QuestionRecord, len(snap.Bank.Questions))
	for i, q := range snap.Bank.Questions {
		qKey := fmt.Sprintf("q_%04d", i+1)
		qKeyByID[q.ID] = qKey
		catKey := ""
		if q.CategoryID != nil {
			catKey = catKeyByID[*q.CategoryID]
		}
		tags := q.Tags
		if tags == nil {
			tags = []string{}
		}
		qRecords[i] = QuestionRecord{
			Key:           qKey,
			CategoryKey:   catKey,
			Kind:          q.Kind,
			Prompt:        rewriter.replace(q.Prompt),
			Payload:       rewriter.rewriteQuizPayload(q.Payload),
			DefaultPoints: q.DefaultPoints,
			Tags:          tags,
		}
	}

	// Activities.
	actKeyByID := make(map[uuid.UUID]string, len(snap.Activities))
	actRecords := make([]ActivityRecord, len(snap.Activities))
	for i, item := range snap.Activities {
		actKey := fmt.Sprintf("act_%04d", i+1)
		actKeyByID[item.Activity.ID] = actKey
		rec := ActivityRecord{
			Key:        actKey,
			SectionKey: secKeyByID[item.Activity.SectionID],
			Kind:       item.Activity.Kind,
			Title:      item.Activity.Title,
			Summary:    rewriter.replace(item.Activity.Summary),
			Position:   item.Activity.Position,
			IsVisible:  item.Activity.IsVisible,
		}
		switch item.Activity.Kind {
		case activity.KindResource:
			if r := item.Owned.Resource; r != nil {
				rr := &ResourceRecord{Type: r.Type, ExternalURL: r.ExternalURL}
				if r.Type == activity.ResourceFile && r.StorageKey != nil {
					fname := "file"
					if r.FileName != nil && *r.FileName != "" {
						fname = *r.FileName
					}
					assetPath := fmt.Sprintf("assets/resources/%s%s", actKey, assetExt(fname, ".bin"))
					rr.AssetPath = assetPath
					rr.FileName = fname
					if r.MimeType != nil {
						rr.MimeType = *r.MimeType
					}
					if r.FileSize != nil {
						rr.FileSize = *r.FileSize
					}
					assets = append(assets, backupAssetWrite{archivePath: assetPath, storageKey: *r.StorageKey})
				}
				rec.Resource = rr
			}
		case activity.KindPage:
			if p := item.Owned.Page; p != nil {
				rec.Page = &PageRecord{Format: p.Format, Body: rewriter.replace(p.Body)}
			}
		case activity.KindTextMedia:
			if tm := item.Owned.TextMedia; tm != nil {
				rec.TextMedia = &TextMediaRecord{ContentHTML: rewriter.replace(tm.ContentHTML)}
			}
		case activity.KindFolder:
			fRecs := make([]FolderFileRecord, len(item.Owned.FolderFiles))
			for j, f := range item.Owned.FolderFiles {
				assetPath := fmt.Sprintf("assets/folders/%s_%04d%s", actKey, j+1, assetExt(f.OriginalFilename, ".bin"))
				fRecs[j] = FolderFileRecord{
					AssetPath:        assetPath,
					OriginalFilename: f.OriginalFilename,
					ContentType:      f.ContentType,
					SizeBytes:        f.SizeBytes,
				}
				assets = append(assets, backupAssetWrite{archivePath: assetPath, storageKey: f.StorageKey})
			}
			rec.Folder = &FolderRecord{Files: fRecs}
		case activity.KindBook:
			chRecs := make([]BookChapterRecord, len(item.Owned.BookChapters))
			for j, ch := range item.Owned.BookChapters {
				chRecs[j] = BookChapterRecord{
					Title:        ch.Title,
					ContentHTML:  rewriter.replace(ch.ContentHTML),
					IsSubchapter: ch.IsSubchapter,
					Hidden:       ch.Hidden,
				}
			}
			rec.Book = &BookRecord{Chapters: chRecs}
		case activity.KindAssignment:
			if a := item.Assignment; a != nil {
				rec.Assignment = &AssignmentRecord{
					Instructions:     rewriter.replace(a.Instructions),
					SubmissionType:   a.SubmissionType,
					MaxScore:         a.MaxScore,
					DueAt:            a.DueAt,
					AllowLate:        a.AllowLate,
					LateCutoffAt:     a.LateCutoffAt,
					MaxFileSizeBytes: a.MaxFileSizeBytes,
				}
			}
		case activity.KindQuiz:
			if qd := item.Quiz; qd != nil {
				qSecKeyByID := make(map[uuid.UUID]string, len(qd.Sections))
				qSecRecs := make([]QuizSectionRecord, len(qd.Sections))
				for j, qs := range qd.Sections {
					k := fmt.Sprintf("qsec_%04d", j+1)
					qSecKeyByID[qs.ID] = k
					qSecRecs[j] = QuizSectionRecord{
						Key:              k,
						Title:            qs.Title,
						Position:         qs.Position,
						MaxScore:         qs.MaxScore,
						PassingScore:     qs.PassingScore,
						ShuffleQuestions: qs.ShuffleQuestions,
					}
				}
				slotRecs := make([]QuizSlotRecord, len(qd.Slots))
				for j, sl := range qd.Slots {
					sr := QuizSlotRecord{
						SlotType:             sl.SlotType,
						IncludeSubcategories: sl.IncludeSubcategories,
						Position:             sl.Position,
						PageNumber:           sl.PageNumber,
						Points:               sl.Points,
					}
					if sl.SectionID != nil {
						sr.SectionKey = qSecKeyByID[*sl.SectionID]
					}
					if sl.SlotType == quiz.SlotRandom && sl.CategoryID != nil {
						sr.CategoryKey = catKeyByID[*sl.CategoryID]
					} else {
						sr.SlotType = quiz.SlotFixed
						sr.QuestionKey = qKeyByID[sl.QuestionID]
					}
					slotRecs[j] = sr
				}
				rec.Quiz = &QuizRecord{
					Instructions:     rewriter.replace(qd.Settings.Instructions),
					TimeLimitSeconds: qd.Settings.TimeLimitSeconds,
					OpenAt:           qd.Settings.OpenAt,
					CloseAt:          qd.Settings.CloseAt,
					MaxAttempts:      qd.Settings.MaxAttempts,
					GradingMethod:    qd.Settings.GradingMethod,
					ExamMode:         qd.Settings.ExamMode,
					ShuffleQuestions: qd.Settings.ShuffleQuestions,
					ShuffleOptions:   qd.Settings.ShuffleOptions,
					MixSections:      qd.Settings.MixSections,
					ShowResultsMode:  qd.Settings.ShowResultsMode,
					MaxScore:         qd.Settings.MaxScore,
					Sections:         qSecRecs,
					Slots:            slotRecs,
				}
			}
		case activity.KindForum:
			if f := item.Forum; f != nil {
				rec.Forum = &ForumRecord{Type: f.Type, AllowStudentThreads: f.AllowStudentThreads}
			}
		case activity.KindChoice:
			if ch := item.Choice; ch != nil {
				opts := make([]ChoiceOptionRecord, len(ch.Options))
				for j, o := range ch.Options {
					opts[j] = ChoiceOptionRecord{Label: o.Label, MaxAnswers: o.MaxAnswers}
				}
				rec.Choice = &ChoiceRecord{
					AllowUpdate:   ch.Settings.AllowUpdate,
					AllowMultiple: ch.Settings.AllowMultiple,
					ShowResults:   ch.Settings.ShowResults,
					ShowNames:     ch.Settings.ShowNames,
					OpenAt:        ch.Settings.OpenAt,
					CloseAt:       ch.Settings.CloseAt,
					Options:       opts,
				}
			}
		case activity.KindFeedback:
			if fb := item.Feedback; fb != nil {
				qs := make([]FeedbackQuestionRecord, len(fb.Questions))
				for j, q := range fb.Questions {
					opts := make([]string, len(q.Options))
					for k, o := range q.Options {
						opts[k] = o.Label
					}
					qs[j] = FeedbackQuestionRecord{
						Kind:      q.Kind,
						Prompt:    q.Prompt,
						Required:  q.Required,
						Options:   opts,
						RatingMax: q.RatingMax,
					}
				}
				rec.Feedback = &FeedbackRecord{
					Anonymous:     fb.Settings.Anonymous,
					AllowMultiple: fb.Settings.AllowMultiple,
					ShowSummary:   fb.Settings.ShowSummary,
					OpenAt:        fb.Settings.OpenAt,
					CloseAt:       fb.Settings.CloseAt,
					Questions:     qs,
				}
			}
		case activity.KindGlossary:
			if g := item.Glossary; g != nil {
				rec.Glossary = &GlossaryRecord{
					RequireApproval:        g.RequireApproval,
					AllowStudentEntries:    g.AllowStudentEntries,
					AllowDuplicateConcepts: g.AllowDuplicateConcepts,
				}
			}
		case activity.KindStickyNotes:
			if sn := item.StickyNotes; sn != nil {
				cols := make([]StickyNotesColumnRecord, len(sn.Columns))
				for j, c := range sn.Columns {
					cols[j] = StickyNotesColumnRecord{Title: c.Title, Tone: c.Tone}
				}
				rec.StickyNotes = &StickyNotesRecord{
					AllowVotes:       sn.Settings.AllowVotes,
					AnonymousAuthors: sn.Settings.AnonymousAuthors,
					MaxNotesPerUser:  sn.Settings.MaxNotesPerUser,
					Locked:           sn.Settings.Locked,
					Columns:          cols,
				}
			}
		case activity.KindWiki:
			if w := item.Wiki; w != nil {
				rec.Wiki = &WikiRecord{FirstPageTitle: w.FirstPageTitle, Locked: w.Locked}
			}
		case activity.KindLesson:
			if ls := item.Lesson; ls != nil {
				pageKeyByID := make(map[uuid.UUID]string, len(ls.Pages))
				for j, p := range ls.Pages {
					pageKeyByID[p.ID] = fmt.Sprintf("lp_%04d", j+1)
				}
				pages := make([]LessonPageRecord, len(ls.Pages))
				for j, p := range ls.Pages {
					branches := make([]LessonBranchRecord, len(p.Branches))
					for k, b := range p.Branches {
						targetKey := ""
						if b.JumpTarget != nil {
							targetKey = pageKeyByID[*b.JumpTarget]
						}
						branches[k] = LessonBranchRecord{
							Label:         b.Label,
							AnswerText:    b.AnswerText,
							ResponseHTML:  rewriter.replace(b.ResponseHTML),
							IsCorrect:     b.IsCorrect,
							Score:         b.Score,
							JumpType:      b.JumpType,
							JumpTargetKey: targetKey,
						}
					}
					pages[j] = LessonPageRecord{
						Key:          pageKeyByID[p.ID],
						Kind:         p.Kind,
						QuestionType: p.QuestionType,
						Title:        p.Title,
						BodyHTML:     rewriter.replace(p.BodyHTML),
						Branches:     branches,
					}
				}
				rec.Lesson = &LessonRecord{
					MaxScore:      ls.Settings.MaxScore,
					MaxAttempts:   ls.Settings.MaxAttempts,
					AllowReview:   ls.Settings.AllowReview,
					GradingMethod: ls.Settings.GradingMethod,
					OpenAt:        ls.Settings.OpenAt,
					CloseAt:       ls.Settings.CloseAt,
					Pages:         pages,
				}
			}
		case activity.KindWorkshop:
			if ws := item.Workshop; ws != nil {
				crits := make([]WorkshopCriterionRecord, len(ws.Criteria))
				for j, c := range ws.Criteria {
					crits[j] = WorkshopCriterionRecord{
						Title:       c.Title,
						Description: c.Description,
						MaxPoints:   c.MaxPoints,
						Weight:      c.Weight,
					}
				}
				rec.Workshop = &WorkshopRecord{
					SubmissionMaxScore:         ws.Settings.SubmissionMaxScore,
					AssessmentMaxScore:         ws.Settings.AssessmentMaxScore,
					PeersPerSubmission:         ws.Settings.PeersPerSubmission,
					AllowLateSubmissions:       ws.Settings.AllowLateSubmissions,
					AnonymousPeerReview:        ws.Settings.AnonymousPeerReview,
					SubmissionStartAt:          ws.Settings.SubmissionStartAt,
					SubmissionEndAt:            ws.Settings.SubmissionEndAt,
					AssessmentStartAt:          ws.Settings.AssessmentStartAt,
					AssessmentEndAt:            ws.Settings.AssessmentEndAt,
					InstructionsHTML:           rewriter.replace(ws.Settings.InstructionsHTML),
					AssessmentInstructionsHTML: rewriter.replace(ws.Settings.AssessmentInstructionsHTML),
					Criteria:                   crits,
				}
			}
		case activity.KindDatabase:
			if dbAct := item.Database; dbAct != nil {
				fields := make([]DatabaseFieldRecord, len(dbAct.Fields))
				for j, f := range dbAct.Fields {
					fields[j] = DatabaseFieldRecord{
						Name:        f.Name,
						FieldType:   f.FieldType,
						Description: f.Description,
						Required:    f.Required,
						ShowInList:  f.ShowInList,
						Options:     f.Options,
					}
				}
				rec.Database = &DatabaseRecord{
					RequireApproval:     dbAct.Settings.RequireApproval,
					AllowStudentEntries: dbAct.Settings.AllowStudentEntries,
					MaxEntriesPerUser:   dbAct.Settings.MaxEntriesPerUser,
					OpenAt:              dbAct.Settings.OpenAt,
					CloseAt:             dbAct.Settings.CloseAt,
					Fields:              fields,
				}
			}
		case activity.KindImscp:
			if im := item.Imscp; im != nil {
				assetPath := fmt.Sprintf("assets/packages/%s.zip", actKey)
				rec.Imscp = &ImscpRecord{Filename: im.Package.Filename, AssetPath: assetPath}
				packages = append(packages, backupPackageWrite{archivePath: assetPath, files: im.Files})
			}
		case activity.KindScorm:
			if sc := item.Scorm; sc != nil {
				assetPath := fmt.Sprintf("assets/packages/%s.zip", actKey)
				rec.Scorm = &ScormRecord{
					Filename:      sc.Package.Filename,
					AssetPath:     assetPath,
					MaxScore:      sc.Package.Settings.MaxScore,
					MaxAttempts:   sc.Package.Settings.MaxAttempts,
					GradingMethod: sc.Package.Settings.GradingMethod,
					PassingScore:  sc.Package.Settings.PassingScore,
					OpenAt:        sc.Package.Settings.OpenAt,
					CloseAt:       sc.Package.Settings.CloseAt,
				}
				packages = append(packages, backupPackageWrite{archivePath: assetPath, files: sc.Files})
			}
		case activity.KindH5p:
			if hp := item.H5p; hp != nil {
				assetPath := fmt.Sprintf("assets/packages/%s.h5p", actKey)
				rec.H5p = &H5pRecord{
					Filename:  hp.Package.Filename,
					AssetPath: assetPath,
					OpenAt:    hp.Package.Window.OpenAt,
					CloseAt:   hp.Package.Window.CloseAt,
					Meta:      hp.Package.Meta,
				}
				packages = append(packages, backupPackageWrite{
					archivePath: assetPath,
					files:       hp.Files,
					extraPath:   "h5p.json",
					extraData:   hp.Package.Meta,
				})
			}
		}
		actRecords[i] = rec
	}

	// Completion rules & prerequisites.
	compRules := make([]CompletionRuleRec, 0, len(snap.Completion.Rules))
	for _, r := range snap.Completion.Rules {
		key, ok := actKeyByID[r.ActivityID]
		if !ok {
			continue
		}
		compRules = append(compRules, CompletionRuleRec{
			ActivityKey:     key,
			Mode:            r.Mode,
			RequireView:     r.RequireView,
			RequireSubmit:   r.RequireSubmit,
			RequireGrade:    r.RequireGrade,
			MinGradePercent: r.MinGradePercent,
		})
	}
	prereqs := make([]PrerequisiteRecord, 0, len(snap.Completion.Edges))
	for _, e := range snap.Completion.Edges {
		ak, okA := actKeyByID[e.ActivityID]
		pk, okP := actKeyByID[e.PrerequisiteActivityID]
		if !okA || !okP {
			continue
		}
		prereqs = append(prereqs, PrerequisiteRecord{ActivityKey: ak, PrerequisiteKey: pk})
	}

	origCatID := snap.Course.CategoryID
	courseShortName := snap.Course.ShortName
	if courseShortName == "" {
		courseShortName = snap.Course.Code
	}
	tags := snap.Tags
	if tags == nil {
		tags = []string{}
	}

	courseFile := CourseArchiveFile{
		OriginalCategoryID: &origCatID,
		Code:               snap.Course.Code,
		Title:              snap.Course.Title,
		ShortName:          snap.Course.ShortName,
		Summary:            rewriter.replace(snap.Course.Summary),
		Visibility:         snap.Course.Visibility,
		Visible:            snap.Course.Visible,
		StartDate:          snap.Course.StartDate,
		EndDate:            snap.Course.EndDate,
		CoverImageAsset:    coverAssetPath,
		CourseFormat:       snap.Course.CourseFormat,
		HiddenSections:     snap.Course.HiddenSections,
		CourseLayout:       snap.Course.CourseLayout,
		ForceLanguage:      snap.Course.ForceLanguage,
		AnnouncementsCount: snap.Course.AnnouncementsCount,
		ShowGrades:         snap.Course.ShowGrades,
		ShowActivityDates:  snap.Course.ShowActivityDates,
		MaxUploadBytes:     snap.Course.MaxUploadBytes,
		CompletionEnabled:  snap.Course.CompletionEnabled,
		ShowCompConditions: snap.Course.ShowCompletionConditions,
		GroupMode:          snap.Course.GroupMode,
		ForceGroupMode:     snap.Course.ForceGroupMode,
		SelfEnrolEnabled:   snap.Course.SelfEnrolEnabled,
		MaxStudents:        snap.Course.MaxStudents,
		Tags:               tags,
		Sections:           secRecords,
		Media:              mediaRecords,
		CompletionRules:    compRules,
		Prerequisites:      prereqs,
	}
	bankFile := QuestionBankFile{Categories: catRecords, Questions: qRecords}
	activitiesFile := ActivitiesFile{Activities: actRecords}
	manifest := Manifest{
		Format:          BackupFormat,
		SchemaVersion:   BackupSchemaVersion,
		ExportedAt:      s.now().UTC(),
		AppVersion:      s.deps.AppVersion,
		CourseShortName: courseShortName,
		Counts: ManifestCounts{
			Sections:           len(secRecords),
			Activities:         len(actRecords),
			QuestionCategories: len(catRecords),
			Questions:          len(qRecords),
			MediaFiles:         len(mediaRecords),
		},
	}

	filename := safeBackupSlug(snap.Course.ShortName, snap.Course.Code) + "-backup" + BackupFileExt
	stream, err := writeBackupArchive(ctx, s.deps.Files, manifest, courseFile, bankFile, activitiesFile, assets, packages, filename)
	if err != nil {
		return BackupStream{}, fmt.Errorf("coursetransfer.ExportBackup: %w", err)
	}
	s.logger.InfoContext(ctx, "course backup exported",
		slog.String("actor_id", actorID.String()),
		slog.String("course_id", sourceCourseID.String()),
		slog.String("filename", stream.Filename),
		slog.Int64("size_bytes", stream.Size),
		slog.Int("activities", len(actRecords)),
		slog.Int("questions", len(qRecords)),
	)
	return stream, nil
}

// ---- Part 3B: Restore Backup (.elgo) ----

// RestoreBackup validates a portable .elgo ZIP archive against all §4.0
// security rules (ZIP safety, safe-raster imagecheck with EXIF strip, HTML
// re-sanitization, M7-03 interactive package revalidation) and restores it into
// a brand-new course atomically with zero orphan DB rows or storage objects on failure.
func (s *Service) RestoreBackup(ctx context.Context, actorID uuid.UUID, input RestoreInput) (TransferResult, error) {
	// 1. Validate ZIP structure, manifest, JSON schemas, and asset references BEFORE touching DB or storage.
	parsed, err := openBackupArchive(input.Archive, input.Size)
	if err != nil {
		return TransferResult{}, fmt.Errorf("coursetransfer.RestoreBackup: %w", err)
	}

	// 2. Resolve target category and verify course:create on it.
	targetCatID, err := s.resolveRestoreCategory(ctx, input.CategoryID, parsed.Course.OriginalCategoryID)
	if err != nil {
		return TransferResult{}, fmt.Errorf("coursetransfer.RestoreBackup: %w", err)
	}
	if err = s.requireCategoryCreate(ctx, actorID, targetCatID); err != nil {
		return TransferResult{}, fmt.Errorf("coursetransfer.RestoreBackup: %w", err)
	}

	// 3. Revalidate ALL raster images (cover + course_media) through imagecheck
	// BEFORE writing a single object to storage (rejects .svg/.svgz/polyglots & strips EXIF).
	var validatedCover *imagecheck.Image
	if parsed.Course.CoverImageAsset != "" {
		raw, readErr := parsed.readEntryBytes(parsed.Course.CoverImageAsset, course.MaxImageSize+1)
		if readErr != nil {
			return TransferResult{}, fmt.Errorf("coursetransfer.RestoreBackup: %w", readErr)
		}
		img, valErr := imagecheck.Validate(raw, imagecheck.Limits{
			MaxBytes:     course.MaxImageSize,
			MaxDimension: maxCoverImageDimension,
		})
		if valErr != nil {
			return TransferResult{}, backupErr(CodeBackupInvalidMedia, "cover image failed safe-raster validation")
		}
		validatedCover = &img
	}

	type validatedMedia struct {
		key string
		img imagecheck.Image
	}
	validatedMedias := make([]validatedMedia, len(parsed.Course.Media))
	for i, m := range parsed.Course.Media {
		raw, readErr := parsed.readEntryBytes(m.AssetPath, activity.MaxInlineMediaSize+1)
		if readErr != nil {
			return TransferResult{}, fmt.Errorf("coursetransfer.RestoreBackup: %w", readErr)
		}
		img, valErr := imagecheck.Validate(raw, imagecheck.Limits{
			MaxBytes:     activity.MaxInlineMediaSize,
			MaxDimension: maxInlineMediaDimension,
		})
		if valErr != nil {
			return TransferResult{}, backupErr(CodeBackupInvalidMedia, "course media asset failed safe-raster validation: "+m.AssetPath)
		}
		validatedMedias[i] = validatedMedia{key: m.Key, img: img}
	}

	// 4. Reconstruct portable keys -> synthetic source UUIDs so we reuse the
	// exact transactional import pipeline with strict reference validation.
	secIDByKey := make(map[string]uuid.UUID, len(parsed.Course.Sections))
	srcSections := make([]course.Section, len(parsed.Course.Sections))
	for i, sec := range parsed.Course.Sections {
		if sec.Key == "" {
			return TransferResult{}, backupErr(CodeBackupInvalidSchema, "section key is required")
		}
		if _, dup := secIDByKey[sec.Key]; dup {
			return TransferResult{}, backupErr(CodeBackupInvalidSchema, "duplicate section key: "+sec.Key)
		}
		sid := uuid.New()
		secIDByKey[sec.Key] = sid
		srcSections[i] = course.Section{
			ID:        sid,
			Title:     sec.Title,
			Summary:   sec.Summary,
			Position:  sec.Position,
			IsVisible: sec.IsVisible,
		}
	}

	catIDByKey := make(map[string]uuid.UUID, len(parsed.QuestionBank.Categories))
	for _, c := range parsed.QuestionBank.Categories {
		if c.Key == "" {
			return TransferResult{}, backupErr(CodeBackupInvalidSchema, "question category key is required")
		}
		if _, dup := catIDByKey[c.Key]; dup {
			return TransferResult{}, backupErr(CodeBackupInvalidSchema, "duplicate question category key: "+c.Key)
		}
		catIDByKey[c.Key] = uuid.New()
	}
	bankCats := make([]quiz.QuestionCategory, len(parsed.QuestionBank.Categories))
	for i, c := range parsed.QuestionBank.Categories {
		var parentID *uuid.UUID
		if c.ParentKey != "" {
			pid, ok := catIDByKey[c.ParentKey]
			if !ok {
				return TransferResult{}, backupErr(CodeBackupInvalidSchema, "question category references unknown parent: "+c.ParentKey)
			}
			parentID = &pid
		}
		bankCats[i] = quiz.QuestionCategory{
			ID:          catIDByKey[c.Key],
			ParentID:    parentID,
			Name:        c.Name,
			Description: c.Description,
			Position:    c.Position,
			IsDefault:   c.IsDefault,
		}
	}

	qIDByKey := make(map[string]uuid.UUID, len(parsed.QuestionBank.Questions))
	bankQs := make([]quiz.Question, len(parsed.QuestionBank.Questions))
	for i, q := range parsed.QuestionBank.Questions {
		if q.Key == "" {
			return TransferResult{}, backupErr(CodeBackupInvalidSchema, "question key is required")
		}
		if _, dup := qIDByKey[q.Key]; dup {
			return TransferResult{}, backupErr(CodeBackupInvalidSchema, "duplicate question key: "+q.Key)
		}
		qid := uuid.New()
		qIDByKey[q.Key] = qid
		var catID *uuid.UUID
		if q.CategoryKey != "" {
			cid, ok := catIDByKey[q.CategoryKey]
			if !ok {
				return TransferResult{}, backupErr(CodeBackupInvalidSchema, "question references unknown category: "+q.CategoryKey)
			}
			catID = &cid
		}
		bankQs[i] = quiz.Question{
			ID:            qid,
			CategoryID:    catID,
			Kind:          q.Kind,
			Prompt:        q.Prompt,
			Payload:       q.Payload,
			DefaultPoints: q.DefaultPoints,
			Tags:          q.Tags,
		}
	}
	bank := quiz.BankTransfer{Categories: bankCats, Questions: bankQs}

	// 5. Write validated storage objects (with guaranteed deferred rollback cleanup).
	newCourseID, err := uuid.NewV7()
	if err != nil {
		return TransferResult{}, fmt.Errorf("coursetransfer.RestoreBackup: %w", err)
	}

	var writtenKeys []string
	committed := false
	defer func() {
		if !committed {
			s.cleanupStorageKeys(ctx, writtenKeys)
		}
	}()

	var newCoverKey *string
	if validatedCover != nil {
		name, nameErr := imagecheck.ObjectName(validatedCover.Format)
		if nameErr != nil {
			return TransferResult{}, fmt.Errorf("coursetransfer.RestoreBackup: %w", nameErr)
		}
		dstKey := courseImageStoragePrefix + name
		if _, putErr := s.deps.Files.Put(ctx, dstKey, bytes.NewReader(validatedCover.Data), int64(len(validatedCover.Data)), validatedCover.ContentType); putErr != nil {
			return TransferResult{}, fmt.Errorf("coursetransfer.RestoreBackup: cover image: %w", putErr)
		}
		writtenKeys = append(writtenKeys, dstKey)
		newCoverKey = &dstKey
	}

	urlMap := make(map[string]string, len(validatedMedias))
	newMedia := make([]activity.CourseMedia, 0, len(validatedMedias))
	for _, vm := range validatedMedias {
		newFilename, nameErr := imagecheck.ObjectName(vm.img.Format)
		if nameErr != nil {
			return TransferResult{}, fmt.Errorf("coursetransfer.RestoreBackup: %w", nameErr)
		}
		mediaID, idErr := uuid.NewV7()
		if idErr != nil {
			return TransferResult{}, fmt.Errorf("coursetransfer.RestoreBackup: %w", idErr)
		}
		dstKey := fmt.Sprintf("courses/%s/media/%s", newCourseID, newFilename)
		info, putErr := s.deps.Files.Put(ctx, dstKey, bytes.NewReader(vm.img.Data), int64(len(vm.img.Data)), vm.img.ContentType)
		if putErr != nil {
			return TransferResult{}, fmt.Errorf("coursetransfer.RestoreBackup: media: %w", putErr)
		}
		writtenKeys = append(writtenKeys, dstKey)
		urlMap[mediaPlaceholder(vm.key)] = mediaURL(newFilename)
		newMedia = append(newMedia, activity.CourseMedia{
			ID:          mediaID,
			CourseID:    newCourseID,
			Filename:    newFilename,
			StorageKey:  dstKey,
			ContentType: vm.img.ContentType,
			SizeBytes:   info.Size,
			Width:       int32(vm.img.Width),  // #nosec G115 -- bounded by maxInlineMediaDimension
			Height:      int32(vm.img.Height), // #nosec G115 -- bounded by maxInlineMediaDimension
			UploadedBy:  actorID,
		})
	}

	// Build prepared activities, validating & storing files and M7-03 packages.
	actSrcIDByKey := make(map[string]uuid.UUID, len(parsed.Activities.Activities))
	actMap := make(map[uuid.UUID]uuid.UUID, len(parsed.Activities.Activities))
	prepared := make([]preparedActivity, len(parsed.Activities.Activities))
	for i, rec := range parsed.Activities.Activities {
		if rec.Key == "" {
			return TransferResult{}, backupErr(CodeBackupInvalidSchema, "activity key is required")
		}
		if _, dup := actSrcIDByKey[rec.Key]; dup {
			return TransferResult{}, backupErr(CodeBackupInvalidSchema, "duplicate activity key: "+rec.Key)
		}
		srcSecID, ok := secIDByKey[rec.SectionKey]
		if !ok {
			return TransferResult{}, backupErr(CodeBackupInvalidSchema, "activity references unknown section: "+rec.SectionKey)
		}
		srcActID := uuid.New()
		actSrcIDByKey[rec.Key] = srcActID
		newActID, idErr := uuid.NewV7()
		if idErr != nil {
			return TransferResult{}, fmt.Errorf("coursetransfer.RestoreBackup: %w", idErr)
		}
		actMap[srcActID] = newActID

		pa, keys, prepErr := s.prepareRestoredActivity(ctx, actorID, newCourseID, newActID, srcActID, srcSecID, rec, parsed, catIDByKey, qIDByKey)
		writtenKeys = append(writtenKeys, keys...)
		if prepErr != nil {
			return TransferResult{}, fmt.Errorf("coursetransfer.RestoreBackup: %w", prepErr)
		}
		prepared[i] = pa
	}

	// Map completion rules & prerequisites.
	comp := completion.CourseTransfer{
		Rules: make([]completion.Rule, 0, len(parsed.Course.CompletionRules)),
		Edges: make([]completion.PrerequisiteEdge, 0, len(parsed.Course.Prerequisites)),
	}
	for _, r := range parsed.Course.CompletionRules {
		srcID, ok := actSrcIDByKey[r.ActivityKey]
		if !ok {
			return TransferResult{}, backupErr(CodeBackupInvalidSchema, "completion rule references unknown activity: "+r.ActivityKey)
		}
		comp.Rules = append(comp.Rules, completion.Rule{
			ActivityID:      srcID,
			Mode:            r.Mode,
			RequireView:     r.RequireView,
			RequireSubmit:   r.RequireSubmit,
			RequireGrade:    r.RequireGrade,
			MinGradePercent: r.MinGradePercent,
		})
	}
	for _, e := range parsed.Course.Prerequisites {
		srcActID, okA := actSrcIDByKey[e.ActivityKey]
		srcPreID, okP := actSrcIDByKey[e.PrerequisiteKey]
		if !okA || !okP {
			return TransferResult{}, backupErr(CodeBackupInvalidSchema, "prerequisite references unknown activity")
		}
		comp.Edges = append(comp.Edges, completion.PrerequisiteEdge{
			ActivityID:             srcActID,
			PrerequisiteActivityID: srcPreID,
		})
	}

	// Resolve course fields & overrides.
	rewriter := newURLRewriter(urlMap)
	forceLang, err := s.deps.Courses.ResolveForceLanguageForTransfer(ctx, parsed.Course.ForceLanguage)
	if err != nil {
		return TransferResult{}, fmt.Errorf("coursetransfer.RestoreBackup: %w", err)
	}

	title := parsed.Course.Title
	if input.Title != nil && strings.TrimSpace(*input.Title) != "" {
		title = strings.TrimSpace(*input.Title)
	}
	shortName := parsed.Course.ShortName
	if input.ShortName != nil && strings.TrimSpace(*input.ShortName) != "" {
		shortName = strings.TrimSpace(*input.ShortName)
	}
	explicitCode := input.Code != nil && strings.TrimSpace(*input.Code) != ""
	var code string
	if explicitCode {
		code = strings.TrimSpace(*input.Code)
	} else if shortName != "" {
		code = truncateRunes(shortName, maxCourseCodeRunes)
	} else {
		code = truncateRunes(parsed.Course.Code, maxCourseCodeRunes)
	}
	if code == "" {
		code = "RESTORED"
	}

	status := course.StatusDraft
	if input.Status != nil && *input.Status != "" {
		status = *input.Status
	}
	visibility := parsed.Course.Visibility
	if visibility == "" {
		visibility = course.VisibilityPublic
	}
	if input.Visibility != nil && *input.Visibility != "" {
		visibility = *input.Visibility
	}
	visible := parsed.Course.Visible
	if input.Visible != nil {
		visible = *input.Visible
	}

	targetCourse := course.Course{
		ID:                       newCourseID,
		CategoryID:               targetCatID,
		Code:                     code,
		Title:                    title,
		ShortName:                shortName,
		Summary:                  rewriter.replace(parsed.Course.Summary),
		Status:                   status,
		Visibility:               visibility,
		Visible:                  visible,
		StartDate:                parsed.Course.StartDate,
		EndDate:                  parsed.Course.EndDate,
		ImageStorageKey:          newCoverKey,
		CourseFormat:             parsed.Course.CourseFormat,
		HiddenSections:           parsed.Course.HiddenSections,
		CourseLayout:             parsed.Course.CourseLayout,
		ForceLanguage:            forceLang,
		AnnouncementsCount:       parsed.Course.AnnouncementsCount,
		ShowGrades:               parsed.Course.ShowGrades,
		ShowActivityDates:        parsed.Course.ShowActivityDates,
		MaxUploadBytes:           parsed.Course.MaxUploadBytes,
		CompletionEnabled:        parsed.Course.CompletionEnabled,
		ShowCompletionConditions: parsed.Course.ShowCompConditions,
		GroupMode:                parsed.Course.GroupMode,
		ForceGroupMode:           parsed.Course.ForceGroupMode,
		SelfEnrolEnabled:         parsed.Course.SelfEnrolEnabled,
		MaxStudents:              parsed.Course.MaxStudents,
		CreatedBy:                actorID,
	}

	targetSections := make([]course.Section, len(srcSections))
	for i, sec := range srcSections {
		sec.Summary = sanitizePlainOrHTML(rewriter.replace(sec.Summary))
		targetSections[i] = sec
	}

	result, announcements, err := s.persistTransferredCourse(
		ctx, actorID, targetCourse, parsed.Course.Tags, targetSections, srcSections,
		newMedia, bank, prepared, actMap, comp, rewriter, !explicitCode,
	)
	if err != nil {
		return TransferResult{}, fmt.Errorf("coursetransfer.RestoreBackup: %w", err)
	}
	committed = true
	s.announcePostCommit(ctx, actorID, announcements)
	s.logger.InfoContext(ctx, "course backup restored",
		slog.String("actor_id", actorID.String()),
		slog.String("course_id", result.Course.ID.String()),
		slog.String("code", result.Course.Code),
		slog.Int("sections", len(result.Sections)),
		slog.Int("activities", len(prepared)),
		slog.Int("questions", len(bank.Questions)),
		slog.Int("media_files", len(newMedia)),
	)
	return result, nil
}

func (s *Service) resolveRestoreCategory(ctx context.Context, explicit, fromArchive *uuid.UUID) (uuid.UUID, error) {
	if explicit != nil {
		if *explicit == uuid.Nil {
			return uuid.Nil, apperr.Invalid("category_id", "unknown category")
		}
		return *explicit, nil
	}
	if fromArchive != nil && *fromArchive != uuid.Nil {
		var exists bool
		err := s.deps.Tx.WithTx(ctx, func(tx pgx.Tx) error {
			var checkErr error
			exists, checkErr = s.deps.Courses.CategoryExistsInTx(ctx, tx, *fromArchive)
			return checkErr
		})
		if err != nil {
			return uuid.Nil, err
		}
		if exists {
			return *fromArchive, nil
		}
	}
	return uuid.Nil, apperr.Invalid("category_id", "is required")
}

func (s *Service) prepareRestoredActivity(
	ctx context.Context,
	actorID, targetCourseID, targetActivityID, srcActID, srcSecID uuid.UUID,
	rec ActivityRecord,
	parsed *parsedBackup,
	catIDByKey, qIDByKey map[string]uuid.UUID,
) (preparedActivity, []string, error) {
	snap := activitySnapshot{
		Activity: activity.Activity{
			ID:        srcActID,
			SectionID: srcSecID,
			Kind:      rec.Kind,
			Title:     rec.Title,
			Summary:   rec.Summary,
			Position:  rec.Position,
			IsVisible: rec.IsVisible,
		},
	}
	pa := preparedActivity{
		targetActivityID: targetActivityID,
		sourceSectionID:  srcSecID,
	}
	var keys []string

	switch rec.Kind {
	case activity.KindResource:
		if rec.Resource == nil {
			return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "resource activity missing resource payload")
		}
		res := activity.Resource{Type: rec.Resource.Type, ExternalURL: rec.Resource.ExternalURL}
		if res.Type == activity.ResourceFile {
			tmp, size, err := parsed.readEntryToTempFile(rec.Resource.AssetPath)
			if err != nil {
				return preparedActivity{}, keys, err
			}
			fname := storage.SanitizeFilename(rec.Resource.FileName)
			if fname == "" {
				fname = "file.bin"
			}
			ct := storage.ContentType(rec.Resource.MimeType, fname)
			dstKey := fmt.Sprintf("courses/%s/activities/%s/%s", targetCourseID, targetActivityID, uuid.NewString())
			putInfo, putErr := s.deps.Files.Put(ctx, dstKey, tmp, size, ct)
			cleanupErr := errors.Join(tmp.Close(), os.Remove(tmp.Name()))
			if cleanupErr != nil {
				s.logger.WarnContext(ctx, "coursetransfer: remove temp resource file", slog.Any("error", cleanupErr))
			}
			if putErr != nil {
				return preparedActivity{}, keys, fmt.Errorf("store resource file: %w", putErr)
			}
			keys = append(keys, dstKey)
			res.StorageKey = &dstKey
			res.FileName = &fname
			res.MimeType = &ct
			res.FileSize = &putInfo.Size
		}
		pa.owned.Resource = &res

	case activity.KindPage:
		if rec.Page == nil {
			return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "page activity missing page payload")
		}
		pa.owned.Page = &activity.Page{Format: rec.Page.Format, Body: rec.Page.Body}

	case activity.KindTextMedia:
		if rec.TextMedia == nil {
			return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "text_media activity missing text_media payload")
		}
		pa.owned.TextMedia = &activity.TextMedia{ContentHTML: rec.TextMedia.ContentHTML}

	case activity.KindFolder:
		if rec.Folder == nil {
			return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "folder activity missing folder payload")
		}
		if len(rec.Folder.Files) > activity.MaxFolderFiles {
			return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "folder exceeds maximum file count")
		}
		folderFiles := make([]activity.FolderFile, len(rec.Folder.Files))
		var folderTotal int64
		for j, f := range rec.Folder.Files {
			tmp, size, err := parsed.readEntryToTempFile(f.AssetPath)
			if err != nil {
				return preparedActivity{}, keys, err
			}
			folderTotal += size
			if folderTotal > activity.MaxFolderTotalBytes {
				cleanupErr := errors.Join(tmp.Close(), os.Remove(tmp.Name()))
				if cleanupErr != nil {
					s.logger.WarnContext(ctx, "coursetransfer: remove temp folder file", slog.Any("error", cleanupErr))
				}
				return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "folder exceeds total size limit")
			}
			fname := storage.SanitizeFilename(f.OriginalFilename)
			if fname == "" {
				fname = "file.bin"
			}
			ct := storage.ContentType(f.ContentType, fname)
			dstKey := fmt.Sprintf("courses/%s/activities/%s/folder/%s", targetCourseID, targetActivityID, uuid.NewString())
			putInfo, putErr := s.deps.Files.Put(ctx, dstKey, tmp, size, ct)
			cleanupErr := errors.Join(tmp.Close(), os.Remove(tmp.Name()))
			if cleanupErr != nil {
				s.logger.WarnContext(ctx, "coursetransfer: remove temp folder file", slog.Any("error", cleanupErr))
			}
			if putErr != nil {
				return preparedActivity{}, keys, fmt.Errorf("store folder file: %w", putErr)
			}
			keys = append(keys, dstKey)
			folderFiles[j] = activity.FolderFile{
				StorageKey:       dstKey,
				OriginalFilename: fname,
				ContentType:      ct,
				SizeBytes:        putInfo.Size,
			}
		}
		pa.owned.FolderFiles = folderFiles

	case activity.KindBook:
		if rec.Book == nil {
			return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "book activity missing book payload")
		}
		chapters := make([]activity.BookChapter, len(rec.Book.Chapters))
		for j, ch := range rec.Book.Chapters {
			chapters[j] = activity.BookChapter{
				Title:        ch.Title,
				ContentHTML:  ch.ContentHTML,
				IsSubchapter: ch.IsSubchapter,
				Hidden:       ch.Hidden,
			}
		}
		pa.owned.BookChapters = chapters

	case activity.KindAssignment:
		if rec.Assignment == nil {
			return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "assignment activity missing payload")
		}
		snap.Assignment = &assignment.Settings{
			Instructions:     rec.Assignment.Instructions,
			SubmissionType:   rec.Assignment.SubmissionType,
			MaxScore:         rec.Assignment.MaxScore,
			DueAt:            rec.Assignment.DueAt,
			AllowLate:        rec.Assignment.AllowLate,
			LateCutoffAt:     rec.Assignment.LateCutoffAt,
			MaxFileSizeBytes: rec.Assignment.MaxFileSizeBytes,
		}

	case activity.KindQuiz:
		if rec.Quiz == nil {
			return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "quiz activity missing payload")
		}
		qSecIDByKey := make(map[string]uuid.UUID, len(rec.Quiz.Sections))
		qSecs := make([]quiz.Section, len(rec.Quiz.Sections))
		for j, qs := range rec.Quiz.Sections {
			sid := uuid.New()
			qSecIDByKey[qs.Key] = sid
			qSecs[j] = quiz.Section{
				ID:               sid,
				Title:            qs.Title,
				Position:         qs.Position,
				MaxScore:         qs.MaxScore,
				PassingScore:     qs.PassingScore,
				ShuffleQuestions: qs.ShuffleQuestions,
			}
		}
		qSlots := make([]quiz.QuizQuestion, len(rec.Quiz.Slots))
		for j, sl := range rec.Quiz.Slots {
			slot := quiz.QuizQuestion{
				SlotType:             sl.SlotType,
				IncludeSubcategories: sl.IncludeSubcategories,
				Position:             sl.Position,
				PageNumber:           sl.PageNumber,
				Points:               sl.Points,
			}
			if sl.SectionKey != "" {
				sid, ok := qSecIDByKey[sl.SectionKey]
				if !ok {
					return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "quiz slot references unknown section: "+sl.SectionKey)
				}
				slot.SectionID = &sid
			}
			if sl.SlotType == quiz.SlotRandom {
				cid, ok := catIDByKey[sl.CategoryKey]
				if !ok {
					return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "quiz random slot references unknown category: "+sl.CategoryKey)
				}
				slot.CategoryID = &cid
			} else {
				qid, ok := qIDByKey[sl.QuestionKey]
				if !ok {
					return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "quiz slot references unknown question: "+sl.QuestionKey)
				}
				slot.SlotType = quiz.SlotFixed
				slot.QuestionID = qid
			}
			qSlots[j] = slot
		}
		snap.Quiz = &quiz.QuizTransfer{
			Settings: quiz.Settings{
				Instructions:     rec.Quiz.Instructions,
				TimeLimitSeconds: rec.Quiz.TimeLimitSeconds,
				OpenAt:           rec.Quiz.OpenAt,
				CloseAt:          rec.Quiz.CloseAt,
				MaxAttempts:      rec.Quiz.MaxAttempts,
				GradingMethod:    rec.Quiz.GradingMethod,
				ExamMode:         rec.Quiz.ExamMode,
				ShuffleQuestions: rec.Quiz.ShuffleQuestions,
				ShuffleOptions:   rec.Quiz.ShuffleOptions,
				MixSections:      rec.Quiz.MixSections,
				ShowResultsMode:  rec.Quiz.ShowResultsMode,
				MaxScore:         rec.Quiz.MaxScore,
			},
			Sections: qSecs,
			Slots:    qSlots,
		}

	case activity.KindForum:
		if rec.Forum == nil {
			return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "forum activity missing payload")
		}
		snap.Forum = &forum.Settings{Type: rec.Forum.Type, AllowStudentThreads: rec.Forum.AllowStudentThreads}

	case activity.KindChoice:
		if rec.Choice == nil {
			return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "choice activity missing payload")
		}
		opts := make([]choice.Option, len(rec.Choice.Options))
		for j, o := range rec.Choice.Options {
			opts[j] = choice.Option{Label: o.Label, MaxAnswers: o.MaxAnswers}
		}
		snap.Choice = &choice.TransferData{
			Settings: choice.Settings{
				AllowUpdate:   rec.Choice.AllowUpdate,
				AllowMultiple: rec.Choice.AllowMultiple,
				ShowResults:   rec.Choice.ShowResults,
				ShowNames:     rec.Choice.ShowNames,
				OpenAt:        rec.Choice.OpenAt,
				CloseAt:       rec.Choice.CloseAt,
			},
			Options: opts,
		}

	case activity.KindAttendance:
		// No settings table; base activity row only.

	case activity.KindFeedback:
		if rec.Feedback == nil {
			return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "feedback activity missing payload")
		}
		qs := make([]feedback.Question, len(rec.Feedback.Questions))
		for j, q := range rec.Feedback.Questions {
			opts := make([]feedback.Option, len(q.Options))
			for k, lbl := range q.Options {
				opts[k] = feedback.Option{Label: lbl}
			}
			qs[j] = feedback.Question{
				Kind:      q.Kind,
				Prompt:    q.Prompt,
				Required:  q.Required,
				Options:   opts,
				RatingMax: q.RatingMax,
			}
		}
		snap.Feedback = &feedback.TransferData{
			Settings: feedback.Settings{
				Anonymous:     rec.Feedback.Anonymous,
				AllowMultiple: rec.Feedback.AllowMultiple,
				ShowSummary:   rec.Feedback.ShowSummary,
				OpenAt:        rec.Feedback.OpenAt,
				CloseAt:       rec.Feedback.CloseAt,
			},
			Questions: qs,
		}

	case activity.KindGlossary:
		if rec.Glossary == nil {
			return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "glossary activity missing payload")
		}
		snap.Glossary = &glossary.Settings{
			RequireApproval:        rec.Glossary.RequireApproval,
			AllowStudentEntries:    rec.Glossary.AllowStudentEntries,
			AllowDuplicateConcepts: rec.Glossary.AllowDuplicateConcepts,
		}

	case activity.KindStickyNotes:
		if rec.StickyNotes == nil {
			return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "sticky_notes activity missing payload")
		}
		cols := make([]stickynotes.Column, len(rec.StickyNotes.Columns))
		for j, c := range rec.StickyNotes.Columns {
			cols[j] = stickynotes.Column{Title: c.Title, Tone: c.Tone}
		}
		snap.StickyNotes = &stickynotes.TransferData{
			Settings: stickynotes.Settings{
				AllowVotes:       rec.StickyNotes.AllowVotes,
				AnonymousAuthors: rec.StickyNotes.AnonymousAuthors,
				MaxNotesPerUser:  rec.StickyNotes.MaxNotesPerUser,
				Locked:           rec.StickyNotes.Locked,
			},
			Columns: cols,
		}

	case activity.KindWiki:
		if rec.Wiki == nil {
			return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "wiki activity missing payload")
		}
		snap.Wiki = &wiki.Settings{FirstPageTitle: rec.Wiki.FirstPageTitle, Locked: rec.Wiki.Locked}

	case activity.KindLesson:
		if rec.Lesson == nil {
			return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "lesson activity missing payload")
		}
		lpIDByKey := make(map[string]uuid.UUID, len(rec.Lesson.Pages))
		for _, p := range rec.Lesson.Pages {
			if p.Key == "" {
				return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "lesson page key is required")
			}
			if _, dup := lpIDByKey[p.Key]; dup {
				return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "duplicate lesson page key: "+p.Key)
			}
			lpIDByKey[p.Key] = uuid.New()
		}
		pages := make([]lesson.Page, len(rec.Lesson.Pages))
		for j, p := range rec.Lesson.Pages {
			branches := make([]lesson.Branch, len(p.Branches))
			for k, b := range p.Branches {
				var jumpTarget *uuid.UUID
				if b.JumpTargetKey != "" {
					tid, ok := lpIDByKey[b.JumpTargetKey]
					if !ok {
						return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "lesson branch references unknown page: "+b.JumpTargetKey)
					}
					jumpTarget = &tid
				}
				branches[k] = lesson.Branch{
					Label:        b.Label,
					AnswerText:   b.AnswerText,
					ResponseHTML: b.ResponseHTML,
					IsCorrect:    b.IsCorrect,
					Score:        b.Score,
					JumpType:     b.JumpType,
					JumpTarget:   jumpTarget,
				}
			}
			pages[j] = lesson.Page{
				ID:           lpIDByKey[p.Key],
				Kind:         p.Kind,
				QuestionType: p.QuestionType,
				Title:        p.Title,
				BodyHTML:     p.BodyHTML,
				Branches:     branches,
			}
		}
		snap.Lesson = &lesson.TransferData{
			Settings: lesson.Settings{
				MaxScore:      rec.Lesson.MaxScore,
				MaxAttempts:   rec.Lesson.MaxAttempts,
				AllowReview:   rec.Lesson.AllowReview,
				GradingMethod: rec.Lesson.GradingMethod,
				OpenAt:        rec.Lesson.OpenAt,
				CloseAt:       rec.Lesson.CloseAt,
			},
			Pages: pages,
		}

	case activity.KindWorkshop:
		if rec.Workshop == nil {
			return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "workshop activity missing payload")
		}
		crits := make([]workshop.Criterion, len(rec.Workshop.Criteria))
		for j, c := range rec.Workshop.Criteria {
			crits[j] = workshop.Criterion{
				Title:       c.Title,
				Description: c.Description,
				MaxPoints:   c.MaxPoints,
				Weight:      c.Weight,
			}
		}
		snap.Workshop = &workshop.TransferData{
			Settings: workshop.Settings{
				SubmissionMaxScore:         rec.Workshop.SubmissionMaxScore,
				AssessmentMaxScore:         rec.Workshop.AssessmentMaxScore,
				PeersPerSubmission:         rec.Workshop.PeersPerSubmission,
				AllowLateSubmissions:       rec.Workshop.AllowLateSubmissions,
				AnonymousPeerReview:        rec.Workshop.AnonymousPeerReview,
				SubmissionStartAt:          rec.Workshop.SubmissionStartAt,
				SubmissionEndAt:            rec.Workshop.SubmissionEndAt,
				AssessmentStartAt:          rec.Workshop.AssessmentStartAt,
				AssessmentEndAt:            rec.Workshop.AssessmentEndAt,
				InstructionsHTML:           rec.Workshop.InstructionsHTML,
				AssessmentInstructionsHTML: rec.Workshop.AssessmentInstructionsHTML,
			},
			Criteria: crits,
		}

	case activity.KindDatabase:
		if rec.Database == nil {
			return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "database activity missing payload")
		}
		fields := make([]database.Field, len(rec.Database.Fields))
		for j, f := range rec.Database.Fields {
			fields[j] = database.Field{
				Name:        f.Name,
				FieldType:   f.FieldType,
				Description: f.Description,
				Required:    f.Required,
				ShowInList:  f.ShowInList,
				Options:     f.Options,
			}
		}
		snap.Database = &database.TransferData{
			Settings: database.Settings{
				RequireApproval:     rec.Database.RequireApproval,
				AllowStudentEntries: rec.Database.AllowStudentEntries,
				MaxEntriesPerUser:   rec.Database.MaxEntriesPerUser,
				OpenAt:              rec.Database.OpenAt,
				CloseAt:             rec.Database.CloseAt,
			},
			Fields: fields,
		}

	case activity.KindImscp:
		if rec.Imscp == nil {
			return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "imscp activity missing payload")
		}
		tmp, size, err := parsed.readEntryToTempFile(rec.Imscp.AssetPath)
		if err != nil {
			return preparedActivity{}, keys, err
		}
		fname := rec.Imscp.Filename
		if !strings.HasSuffix(strings.ToLower(fname), ".zip") {
			fname = "package.zip"
		}
		pkg, files, written, valErr := s.deps.Imscps.StoreValidatedZipForTransfer(ctx, actorID, targetCourseID, targetActivityID, imscp.Upload{
			Filename: fname,
			Size:     size,
			Content:  tmp,
		})
		cleanupErr := errors.Join(tmp.Close(), os.Remove(tmp.Name()))
		if cleanupErr != nil {
			s.logger.WarnContext(ctx, "coursetransfer: remove temp imscp package", slog.Any("error", cleanupErr))
		}
		keys = append(keys, written...)
		if valErr != nil {
			return preparedActivity{}, keys, valErr
		}
		pa.imscpPkg = &pkg
		pa.imscpFiles = files

	case activity.KindScorm:
		if rec.Scorm == nil {
			return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "scorm activity missing payload")
		}
		tmp, size, err := parsed.readEntryToTempFile(rec.Scorm.AssetPath)
		if err != nil {
			return preparedActivity{}, keys, err
		}
		fname := rec.Scorm.Filename
		if !strings.HasSuffix(strings.ToLower(fname), ".zip") {
			fname = "scorm.zip"
		}
		pkg, files, written, valErr := s.deps.Scorms.StoreValidatedZipForTransfer(ctx, actorID, targetCourseID, targetActivityID, scorm.Settings{
			MaxScore:      rec.Scorm.MaxScore,
			MaxAttempts:   rec.Scorm.MaxAttempts,
			GradingMethod: rec.Scorm.GradingMethod,
			PassingScore:  rec.Scorm.PassingScore,
			OpenAt:        rec.Scorm.OpenAt,
			CloseAt:       rec.Scorm.CloseAt,
		}, scorm.Upload{
			Filename: fname,
			Size:     size,
			Content:  tmp,
		})
		cleanupErr := errors.Join(tmp.Close(), os.Remove(tmp.Name()))
		if cleanupErr != nil {
			s.logger.WarnContext(ctx, "coursetransfer: remove temp scorm package", slog.Any("error", cleanupErr))
		}
		keys = append(keys, written...)
		if valErr != nil {
			return preparedActivity{}, keys, valErr
		}
		pa.scormPkg = &pkg
		pa.scormFiles = files

	case activity.KindH5p:
		if rec.H5p == nil {
			return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "h5p activity missing payload")
		}
		tmp, size, err := parsed.readEntryToTempFile(rec.H5p.AssetPath)
		if err != nil {
			return preparedActivity{}, keys, err
		}
		fname := rec.H5p.Filename
		if !strings.HasSuffix(strings.ToLower(fname), ".h5p") {
			fname = "content.h5p"
		}
		pkg, files, written, valErr := s.deps.H5ps.StoreValidatedZipForTransfer(ctx, actorID, targetCourseID, targetActivityID, h5p.Window{
			OpenAt:  rec.H5p.OpenAt,
			CloseAt: rec.H5p.CloseAt,
		}, h5p.Upload{
			Filename: fname,
			Size:     size,
			Content:  tmp,
		})
		cleanupErr := errors.Join(tmp.Close(), os.Remove(tmp.Name()))
		if cleanupErr != nil {
			s.logger.WarnContext(ctx, "coursetransfer: remove temp h5p package", slog.Any("error", cleanupErr))
		}
		keys = append(keys, written...)
		if valErr != nil {
			return preparedActivity{}, keys, valErr
		}
		pa.h5pPkg = &pkg
		pa.h5pFiles = files

	default:
		return preparedActivity{}, keys, backupErr(CodeBackupInvalidSchema, "unsupported activity kind: "+rec.Kind)
	}

	pa.source = snap
	return pa, keys, nil
}

// ---- Shared atomic persistence & post-commit announcements ----

type postCommitAnnouncements struct {
	course      course.Course
	teacher     course.Enrollment
	activities  []activity.Activity
	assignments []struct {
		activity activity.Activity
		settings assignment.Settings
	}
	lessons []struct {
		activity activity.Activity
		settings lesson.Settings
	}
	workshops []struct {
		activity activity.Activity
		settings workshop.Settings
	}
	scorms []struct {
		activity activity.Activity
		settings scorm.Settings
	}
}

func (s *Service) persistTransferredCourse(
	ctx context.Context,
	actorID uuid.UUID,
	targetCourse course.Course,
	tags []string,
	targetSections []course.Section,
	sourceSections []course.Section,
	newMedia []activity.CourseMedia,
	sourceBank quiz.BankTransfer,
	prepared []preparedActivity,
	actMap map[uuid.UUID]uuid.UUID,
	sourceCompletion completion.CourseTransfer,
	rewriter urlRewriter,
	autoDedupeCode bool,
) (TransferResult, postCommitAnnouncements, error) {
	var result TransferResult
	var ann postCommitAnnouncements

	// Rewrite question bank HTML fields once before entering transaction.
	rewrittenBank := quiz.BankTransfer{
		Categories: make([]quiz.QuestionCategory, len(sourceBank.Categories)),
		Questions:  make([]quiz.Question, len(sourceBank.Questions)),
	}
	for i, c := range sourceBank.Categories {
		c.Description = rewriter.replace(c.Description)
		rewrittenBank.Categories[i] = c
	}
	for i, q := range sourceBank.Questions {
		q.Prompt = rewriter.replace(q.Prompt)
		q.Payload = rewriter.rewriteQuizPayload(q.Payload)
		rewrittenBank.Questions[i] = q
	}

	err := s.deps.Tx.WithTx(ctx, func(tx pgx.Tx) error {
		if autoDedupeCode {
			uniqueCode, codeErr := s.ensureUniqueCodeInTx(ctx, tx, targetCourse.Code)
			if codeErr != nil {
				return codeErr
			}
			targetCourse.Code = uniqueCode
		}

		createdCourse, teacher, createdSections, err := s.deps.Courses.CreateTransferredCourseInTx(
			ctx, tx, actorID, targetCourse, tags, targetSections,
		)
		if err != nil {
			return err
		}
		ann.course = createdCourse
		ann.teacher = teacher
		result = TransferResult{Course: createdCourse, Sections: createdSections}

		secMap := make(map[uuid.UUID]uuid.UUID, len(sourceSections))
		for i, srcSec := range sourceSections {
			secMap[srcSec.ID] = createdSections[i].ID
		}

		for _, m := range newMedia {
			if _, mediaErr := s.deps.Activities.CreateCourseMediaInTx(ctx, tx, m); mediaErr != nil {
				return mediaErr
			}
		}

		catMap, qMap, err := s.deps.Quizzes.ImportBankInTx(ctx, tx, createdCourse.ID, actorID, rewrittenBank)
		if err != nil {
			return err
		}

		activityKinds := make(map[uuid.UUID]string, len(prepared))
		for _, pa := range prepared {
			targetSecID, ok := secMap[pa.sourceSectionID]
			if !ok {
				return apperr.Invalid("section_id", "activity references unknown section")
			}
			baseAct, createErr := s.deps.Activities.CreateBaseActivityInTx(ctx, tx, activity.Activity{
				ID:        pa.targetActivityID,
				CourseID:  createdCourse.ID,
				SectionID: targetSecID,
				Kind:      pa.source.Activity.Kind,
				Title:     pa.source.Activity.Title,
				Summary:   sanitizePlainOrHTML(rewriter.replace(pa.source.Activity.Summary)),
				IsVisible: pa.source.Activity.IsVisible,
				CreatedBy: actorID,
			})
			if createErr != nil {
				return createErr
			}
			activityKinds[baseAct.ID] = baseAct.Kind
			ann.activities = append(ann.activities, baseAct)

			switch baseAct.Kind {
			case activity.KindResource, activity.KindPage, activity.KindTextMedia, activity.KindFolder, activity.KindBook:
				owned := pa.owned
				if owned.Page != nil {
					p := *owned.Page
					p.Body = rewriter.replace(p.Body)
					owned.Page = &p
				}
				if owned.TextMedia != nil {
					tm := *owned.TextMedia
					tm.ContentHTML = rewriter.replace(tm.ContentHTML)
					owned.TextMedia = &tm
				}
				if len(owned.BookChapters) > 0 {
					chs := make([]activity.BookChapter, len(owned.BookChapters))
					for j, ch := range owned.BookChapters {
						ch.ContentHTML = rewriter.replace(ch.ContentHTML)
						chs[j] = ch
					}
					owned.BookChapters = chs
				}
				if err = s.deps.Activities.CreateOwnedDetailInTx(ctx, tx, baseAct, owned); err != nil {
					return err
				}

			case activity.KindAssignment:
				settings := *pa.source.Assignment
				settings.Instructions = rewriter.replace(settings.Instructions)
				saved, impErr := s.deps.Assignments.ImportInTx(ctx, tx, baseAct.ID, settings, createdCourse.MaxUploadBytes)
				if impErr != nil {
					return impErr
				}
				ann.assignments = append(ann.assignments, struct {
					activity activity.Activity
					settings assignment.Settings
				}{activity: baseAct, settings: saved})

			case activity.KindQuiz:
				qd := *pa.source.Quiz
				qd.Settings.Instructions = rewriter.replace(qd.Settings.Instructions)
				if err = s.deps.Quizzes.ImportQuizInTx(ctx, tx, createdCourse.ID, baseAct.ID, qd, catMap, qMap); err != nil {
					return err
				}

			case activity.KindForum:
				if _, err = s.deps.Forums.ImportInTx(ctx, tx, baseAct.ID, *pa.source.Forum); err != nil {
					return err
				}

			case activity.KindChoice:
				if err = s.deps.Choices.ImportInTx(ctx, tx, baseAct.ID, *pa.source.Choice); err != nil {
					return err
				}

			case activity.KindAttendance:
				// Base activity row only; 0 sessions/records.

			case activity.KindFeedback:
				if err = s.deps.Feedbacks.ImportInTx(ctx, tx, baseAct.ID, *pa.source.Feedback); err != nil {
					return err
				}

			case activity.KindGlossary:
				if err = s.deps.Glossaries.ImportInTx(ctx, tx, baseAct.ID, *pa.source.Glossary); err != nil {
					return err
				}

			case activity.KindStickyNotes:
				if err = s.deps.StickyNotes.ImportInTx(ctx, tx, baseAct.ID, *pa.source.StickyNotes); err != nil {
					return err
				}

			case activity.KindWiki:
				if err = s.deps.Wikis.ImportInTx(ctx, tx, baseAct.ID, actorID, *pa.source.Wiki); err != nil {
					return err
				}

			case activity.KindLesson:
				ld := *pa.source.Lesson
				pages := make([]lesson.Page, len(ld.Pages))
				for j, p := range ld.Pages {
					p.BodyHTML = rewriter.replace(p.BodyHTML)
					branches := make([]lesson.Branch, len(p.Branches))
					for k, b := range p.Branches {
						b.ResponseHTML = rewriter.replace(b.ResponseHTML)
						branches[k] = b
					}
					p.Branches = branches
					pages[j] = p
				}
				ld.Pages = pages
				saved, impErr := s.deps.Lessons.ImportInTx(ctx, tx, baseAct.ID, ld)
				if impErr != nil {
					return impErr
				}
				ann.lessons = append(ann.lessons, struct {
					activity activity.Activity
					settings lesson.Settings
				}{activity: baseAct, settings: saved})

			case activity.KindWorkshop:
				wd := *pa.source.Workshop
				wd.Settings.InstructionsHTML = rewriter.replace(wd.Settings.InstructionsHTML)
				wd.Settings.AssessmentInstructionsHTML = rewriter.replace(wd.Settings.AssessmentInstructionsHTML)
				saved, impErr := s.deps.Workshops.ImportInTx(ctx, tx, baseAct.ID, wd)
				if impErr != nil {
					return impErr
				}
				ann.workshops = append(ann.workshops, struct {
					activity activity.Activity
					settings workshop.Settings
				}{activity: baseAct, settings: saved})

			case activity.KindDatabase:
				if err = s.deps.Databases.ImportInTx(ctx, tx, baseAct.ID, *pa.source.Database); err != nil {
					return err
				}

			case activity.KindImscp:
				if err = s.deps.Imscps.CreatePackageInTx(ctx, tx, *pa.imscpPkg, pa.imscpFiles); err != nil {
					return err
				}

			case activity.KindScorm:
				if err = s.deps.Scorms.CreatePackageInTx(ctx, tx, *pa.scormPkg, pa.scormFiles); err != nil {
					return err
				}
				ann.scorms = append(ann.scorms, struct {
					activity activity.Activity
					settings scorm.Settings
				}{activity: baseAct, settings: pa.scormPkg.Settings})

			case activity.KindH5p:
				if err = s.deps.H5ps.CreatePackageInTx(ctx, tx, *pa.h5pPkg, pa.h5pFiles); err != nil {
					return err
				}
			}
		}

		// Remap completion rules & prerequisite edges to new activity IDs.
		mappedComp := completion.CourseTransfer{
			Rules: make([]completion.Rule, 0, len(sourceCompletion.Rules)),
			Edges: make([]completion.PrerequisiteEdge, 0, len(sourceCompletion.Edges)),
		}
		for _, r := range sourceCompletion.Rules {
			if newID, ok := actMap[r.ActivityID]; ok {
				r.ActivityID = newID
				mappedComp.Rules = append(mappedComp.Rules, r)
			}
		}
		for _, e := range sourceCompletion.Edges {
			newAct, okA := actMap[e.ActivityID]
			newPre, okP := actMap[e.PrerequisiteActivityID]
			if okA && okP {
				mappedComp.Edges = append(mappedComp.Edges, completion.PrerequisiteEdge{
					ActivityID:             newAct,
					PrerequisiteActivityID: newPre,
				})
			}
		}
		return s.deps.Completions.ImportCourseTransferInTx(ctx, tx, mappedComp, activityKinds)
	})
	if err != nil {
		return TransferResult{}, postCommitAnnouncements{}, err
	}
	return result, ann, nil
}

func (s *Service) announcePostCommit(ctx context.Context, actorID uuid.UUID, ann postCommitAnnouncements) {
	s.deps.Courses.AnnounceTransferredCourse(ctx, actorID, ann.course, ann.teacher)
	for _, act := range ann.activities {
		s.deps.Activities.AnnounceCreated(ctx, act, actorID)
	}
	for _, a := range ann.assignments {
		s.deps.Assignments.AnnounceTransferred(ctx, ann.course.ID, a.activity.ID, a.activity.Title, a.settings, actorID)
	}
	for _, l := range ann.lessons {
		s.deps.Lessons.AnnounceTransferred(ctx, ann.course.ID, l.activity.ID, l.activity.Title, l.settings)
	}
	for _, w := range ann.workshops {
		s.deps.Workshops.AnnounceTransferred(ctx, ann.course.ID, w.activity.ID, w.activity.Title, w.settings)
	}
	for _, sc := range ann.scorms {
		s.deps.Scorms.AnnounceTransferred(ctx, ann.course.ID, sc.activity.ID, sc.activity.Title, sc.settings)
	}
}

func (s *Service) ensureUniqueCodeInTx(ctx context.Context, tx pgx.Tx, candidate string) (string, error) {
	base := truncateRunes(strings.TrimSpace(candidate), maxCourseCodeRunes)
	if base == "" {
		base = "RESTORED"
	}
	taken, err := s.deps.Courses.CourseCodeExistsInTx(ctx, tx, base)
	if err != nil {
		return "", err
	}
	if !taken {
		return base, nil
	}
	prefix := truncateRunes(base, maxCourseCodeRunes-7)
	for range 10 {
		var buf [2]byte
		if _, randErr := rand.Read(buf[:]); randErr != nil {
			return "", fmt.Errorf("coursetransfer.ensureUniqueCodeInTx: %w", randErr)
		}
		tryCode := fmt.Sprintf("%s-R%s", prefix, strings.ToUpper(hex.EncodeToString(buf[:])))
		taken, err = s.deps.Courses.CourseCodeExistsInTx(ctx, tx, tryCode)
		if err != nil {
			return "", err
		}
		if !taken {
			return tryCode, nil
		}
	}
	return "", apperr.Conflict(course.CodeCourseCodeTaken, "a course with that code already exists")
}

func deriveCourseCode(explicit *string, shortName string) string {
	if explicit != nil && strings.TrimSpace(*explicit) != "" {
		return strings.TrimSpace(*explicit)
	}
	return truncateRunes(strings.TrimSpace(shortName), maxCourseCodeRunes)
}

func truncateRunes(s string, maxLen int) string {
	if utf8.RuneCountInString(s) <= maxLen {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxLen])
}

// sanitizePlainOrHTML sanitizes HTML if raw appears to contain markup tags
// while leaving plain text untouched (avoiding entity escaping of plain '&').
func sanitizePlainOrHTML(raw string) string {
	if strings.ContainsAny(raw, "<>") {
		return sanitize.HTML(raw)
	}
	return raw
}
