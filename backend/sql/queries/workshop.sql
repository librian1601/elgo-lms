-- Queries owned by modules/workshop: workshop_settings, workshop_criteria,
-- workshop_submissions, workshop_assessments and workshop_assessment_scores.
-- Activities, enrolments and users are asked for through the module's
-- interfaces, never joined here.
--
-- Lock order inside a transaction: workshop_settings (FOR SHARE or FOR UPDATE),
-- then submission slot / submission, then assessment.

-- Settings --------------------------------------------------------------------

-- name: CreateWorkshopSettings :one
INSERT INTO workshop_settings (
    activity_id, phase, submission_max_score, assessment_max_score,
    peers_per_submission, allow_late_submissions, anonymous_peer_review,
    submission_start_at, submission_end_at, assessment_start_at, assessment_end_at,
    instructions_html, assessment_instructions_html
)
VALUES (
    @activity_id, @phase, @submission_max_score, @assessment_max_score,
    @peers_per_submission, @allow_late_submissions, @anonymous_peer_review,
    @submission_start_at, @submission_end_at, @assessment_start_at, @assessment_end_at,
    @instructions_html, @assessment_instructions_html
)
RETURNING activity_id, phase, submission_max_score, assessment_max_score,
          peers_per_submission, allow_late_submissions, anonymous_peer_review,
          submission_start_at, submission_end_at, assessment_start_at, assessment_end_at,
          instructions_html, assessment_instructions_html, metadata, created_at, updated_at;

-- name: GetWorkshopSettings :one
SELECT activity_id, phase, submission_max_score, assessment_max_score,
       peers_per_submission, allow_late_submissions, anonymous_peer_review,
       submission_start_at, submission_end_at, assessment_start_at, assessment_end_at,
       instructions_html, assessment_instructions_html, metadata, created_at, updated_at
FROM workshop_settings
WHERE activity_id = @activity_id;

-- name: LockWorkshopSettings :one
SELECT activity_id, phase, submission_max_score, assessment_max_score,
       peers_per_submission, allow_late_submissions, anonymous_peer_review,
       submission_start_at, submission_end_at, assessment_start_at, assessment_end_at,
       instructions_html, assessment_instructions_html, metadata, created_at, updated_at
FROM workshop_settings
WHERE activity_id = @activity_id
FOR UPDATE;

-- name: ShareWorkshopSettings :one
SELECT activity_id, phase, submission_max_score, assessment_max_score,
       peers_per_submission, allow_late_submissions, anonymous_peer_review,
       submission_start_at, submission_end_at, assessment_start_at, assessment_end_at,
       instructions_html, assessment_instructions_html, metadata, created_at, updated_at
FROM workshop_settings
WHERE activity_id = @activity_id
FOR SHARE;

-- name: UpdateWorkshopSettings :one
UPDATE workshop_settings
SET submission_max_score = @submission_max_score,
    assessment_max_score = @assessment_max_score,
    peers_per_submission = @peers_per_submission,
    allow_late_submissions = @allow_late_submissions,
    anonymous_peer_review = @anonymous_peer_review,
    submission_start_at = @submission_start_at,
    submission_end_at = @submission_end_at,
    assessment_start_at = @assessment_start_at,
    assessment_end_at = @assessment_end_at,
    instructions_html = @instructions_html,
    assessment_instructions_html = @assessment_instructions_html,
    updated_at = NOW()
WHERE activity_id = @activity_id
RETURNING activity_id, phase, submission_max_score, assessment_max_score,
          peers_per_submission, allow_late_submissions, anonymous_peer_review,
          submission_start_at, submission_end_at, assessment_start_at, assessment_end_at,
          instructions_html, assessment_instructions_html, metadata, created_at, updated_at;

-- name: UpdateWorkshopPhase :one
UPDATE workshop_settings
SET phase = @phase,
    updated_at = NOW()
WHERE activity_id = @activity_id
RETURNING activity_id, phase, submission_max_score, assessment_max_score,
          peers_per_submission, allow_late_submissions, anonymous_peer_review,
          submission_start_at, submission_end_at, assessment_start_at, assessment_end_at,
          instructions_html, assessment_instructions_html, metadata, created_at, updated_at;

-- Criteria --------------------------------------------------------------------

-- name: ListWorkshopCriteria :many
SELECT id, activity_id, position, title, description, max_points, weight,
       metadata, created_at, updated_at
FROM workshop_criteria
WHERE activity_id = @activity_id
ORDER BY position, id;

-- name: GetWorkshopCriterion :one
SELECT id, activity_id, position, title, description, max_points, weight,
       metadata, created_at, updated_at
FROM workshop_criteria
WHERE id = @id AND activity_id = @activity_id;

-- name: CountWorkshopCriteria :one
SELECT COUNT(*)::int4
FROM workshop_criteria
WHERE activity_id = @activity_id;

-- name: CreateWorkshopCriterion :one
INSERT INTO workshop_criteria (id, activity_id, position, title, description, max_points, weight)
SELECT @id, @activity_id,
       (SELECT COALESCE(MAX(c.position) + 1, 0) FROM workshop_criteria AS c WHERE c.activity_id = @activity_id)::int4,
       @title, @description, @max_points, @weight
RETURNING id, activity_id, position, title, description, max_points, weight,
          metadata, created_at, updated_at;

-- name: UpdateWorkshopCriterion :one
UPDATE workshop_criteria
SET title = @title,
    description = @description,
    max_points = @max_points,
    weight = @weight,
    updated_at = NOW()
WHERE id = @id AND activity_id = @activity_id
RETURNING id, activity_id, position, title, description, max_points, weight,
          metadata, created_at, updated_at;

-- name: DeleteWorkshopCriterion :execrows
DELETE FROM workshop_criteria
WHERE id = @id AND activity_id = @activity_id;

-- name: ReorderWorkshopCriteria :execrows
UPDATE workshop_criteria
SET position = array_position(@criterion_ids::uuid[], id) - 1,
    updated_at = NOW()
WHERE activity_id = @activity_id AND id = ANY(@criterion_ids::uuid[]);

-- name: WorkshopCriterionHasScores :one
SELECT EXISTS (
    SELECT 1 FROM workshop_assessment_scores
    WHERE criterion_id = @criterion_id
);

-- name: WorkshopHasSubmittedAssessments :one
SELECT EXISTS (
    SELECT 1 FROM workshop_assessments
    WHERE activity_id = @activity_id AND status = 'submitted'
);

-- Submissions -----------------------------------------------------------------

-- name: LockWorkshopSubmissionSlot :exec
SELECT pg_advisory_xact_lock(hashtextextended(@lock_name::text, 0));

-- name: GetWorkshopSubmissionByAuthor :one
SELECT id, activity_id, author_id, title, content_html,
       attachment_key, attachment_name, attachment_size, attachment_mime,
       submitted_at, updated_at, override_grade, teacher_feedback,
       computed_grade, graded_at, metadata
FROM workshop_submissions
WHERE activity_id = @activity_id AND author_id = @author_id;

-- name: GetWorkshopSubmission :one
SELECT id, activity_id, author_id, title, content_html,
       attachment_key, attachment_name, attachment_size, attachment_mime,
       submitted_at, updated_at, override_grade, teacher_feedback,
       computed_grade, graded_at, metadata
FROM workshop_submissions
WHERE id = @id AND activity_id = @activity_id;

-- name: LockWorkshopSubmission :one
SELECT id, activity_id, author_id, title, content_html,
       attachment_key, attachment_name, attachment_size, attachment_mime,
       submitted_at, updated_at, override_grade, teacher_feedback,
       computed_grade, graded_at, metadata
FROM workshop_submissions
WHERE id = @id AND activity_id = @activity_id
FOR UPDATE;

-- name: ListWorkshopSubmissions :many
SELECT id, activity_id, author_id, title, content_html,
       attachment_key, attachment_name, attachment_size, attachment_mime,
       submitted_at, updated_at, override_grade, teacher_feedback,
       computed_grade, graded_at, metadata
FROM workshop_submissions
WHERE activity_id = @activity_id
ORDER BY submitted_at ASC, id ASC;

-- name: CreateWorkshopSubmission :one
INSERT INTO workshop_submissions (
    id, activity_id, author_id, title, content_html,
    attachment_key, attachment_name, attachment_size, attachment_mime,
    submitted_at, updated_at
)
VALUES (
    @id, @activity_id, @author_id, @title, @content_html,
    @attachment_key, @attachment_name, @attachment_size, @attachment_mime,
    @submitted_at, @submitted_at
)
RETURNING id, activity_id, author_id, title, content_html,
          attachment_key, attachment_name, attachment_size, attachment_mime,
          submitted_at, updated_at, override_grade, teacher_feedback,
          computed_grade, graded_at, metadata;

-- name: UpdateWorkshopSubmission :one
UPDATE workshop_submissions
SET title = @title,
    content_html = @content_html,
    attachment_key = @attachment_key,
    attachment_name = @attachment_name,
    attachment_size = @attachment_size,
    attachment_mime = @attachment_mime,
    submitted_at = @submitted_at,
    updated_at = NOW()
WHERE id = @id AND activity_id = @activity_id
RETURNING id, activity_id, author_id, title, content_html,
          attachment_key, attachment_name, attachment_size, attachment_mime,
          submitted_at, updated_at, override_grade, teacher_feedback,
          computed_grade, graded_at, metadata;

-- name: UpdateWorkshopSubmissionOverride :one
UPDATE workshop_submissions
SET override_grade = @override_grade,
    teacher_feedback = @teacher_feedback,
    graded_at = @graded_at,
    updated_at = NOW()
WHERE id = @id AND activity_id = @activity_id
RETURNING id, activity_id, author_id, title, content_html,
          attachment_key, attachment_name, attachment_size, attachment_mime,
          submitted_at, updated_at, override_grade, teacher_feedback,
          computed_grade, graded_at, metadata;

-- name: UpdateWorkshopSubmissionComputedGrade :exec
UPDATE workshop_submissions
SET computed_grade = @computed_grade,
    graded_at = @graded_at,
    updated_at = NOW()
WHERE id = @id AND activity_id = @activity_id;

-- name: ListWorkshopStorageKeys :many
SELECT attachment_key
FROM workshop_submissions
WHERE attachment_key IS NOT NULL;

-- name: ListScopeWorkshopFiles :many
SELECT activity_id, author_id, attachment_key, COALESCE(attachment_size, 0)::bigint AS size_bytes
FROM workshop_submissions
WHERE attachment_key IS NOT NULL
  AND (activity_id = ANY(@activity_ids::uuid[]) OR author_id = ANY(@author_ids::uuid[]));

-- Assessments -----------------------------------------------------------------

-- name: CreateWorkshopAssessment :one
INSERT INTO workshop_assessments (id, activity_id, submission_id, reviewer_id, status)
VALUES (@id, @activity_id, @submission_id, @reviewer_id, 'pending')
ON CONFLICT (submission_id, reviewer_id) DO NOTHING
RETURNING id, activity_id, submission_id, reviewer_id, status, overall_feedback,
          total_score, grading_grade, override_grading_grade, submitted_at, graded_at,
          metadata, created_at, updated_at;

-- name: GetWorkshopAssessment :one
SELECT id, activity_id, submission_id, reviewer_id, status, overall_feedback,
       total_score, grading_grade, override_grading_grade, submitted_at, graded_at,
       metadata, created_at, updated_at
FROM workshop_assessments
WHERE id = @id AND activity_id = @activity_id;

-- name: LockWorkshopAssessment :one
SELECT id, activity_id, submission_id, reviewer_id, status, overall_feedback,
       total_score, grading_grade, override_grading_grade, submitted_at, graded_at,
       metadata, created_at, updated_at
FROM workshop_assessments
WHERE id = @id AND activity_id = @activity_id
FOR UPDATE;

-- name: DeleteWorkshopPendingAssessment :execrows
DELETE FROM workshop_assessments
WHERE id = @id AND activity_id = @activity_id AND status = 'pending';

-- name: ListWorkshopAssessments :many
SELECT id, activity_id, submission_id, reviewer_id, status, overall_feedback,
       total_score, grading_grade, override_grading_grade, submitted_at, graded_at,
       metadata, created_at, updated_at
FROM workshop_assessments
WHERE activity_id = @activity_id
ORDER BY created_at ASC, id ASC;

-- name: ListWorkshopAssessmentsByReviewer :many
SELECT id, activity_id, submission_id, reviewer_id, status, overall_feedback,
       total_score, grading_grade, override_grading_grade, submitted_at, graded_at,
       metadata, created_at, updated_at
FROM workshop_assessments
WHERE activity_id = @activity_id AND reviewer_id = @reviewer_id
ORDER BY created_at ASC, id ASC;

-- name: ListWorkshopAssessmentsBySubmission :many
SELECT id, activity_id, submission_id, reviewer_id, status, overall_feedback,
       total_score, grading_grade, override_grading_grade, submitted_at, graded_at,
       metadata, created_at, updated_at
FROM workshop_assessments
WHERE activity_id = @activity_id AND submission_id = @submission_id
ORDER BY created_at ASC, id ASC;

-- name: SubmitWorkshopAssessment :one
UPDATE workshop_assessments
SET status = 'submitted',
    overall_feedback = @overall_feedback,
    total_score = @total_score,
    submitted_at = COALESCE(submitted_at, @submitted_at),
    updated_at = NOW()
WHERE id = @id AND activity_id = @activity_id
RETURNING id, activity_id, submission_id, reviewer_id, status, overall_feedback,
          total_score, grading_grade, override_grading_grade, submitted_at, graded_at,
          metadata, created_at, updated_at;

-- name: UpdateWorkshopAssessmentGradingGrade :exec
UPDATE workshop_assessments
SET grading_grade = @grading_grade,
    graded_at = @graded_at,
    updated_at = NOW()
WHERE id = @id AND activity_id = @activity_id;

-- name: UpdateWorkshopReviewerOverrideGrade :execrows
UPDATE workshop_assessments
SET override_grading_grade = @override_grading_grade,
    graded_at = @graded_at,
    updated_at = NOW()
WHERE activity_id = @activity_id AND reviewer_id = @reviewer_id;

-- Assessment Scores -----------------------------------------------------------

-- name: ListWorkshopAssessmentScores :many
SELECT id, assessment_id, criterion_id, points, comment, metadata, created_at, updated_at
FROM workshop_assessment_scores
WHERE assessment_id = @assessment_id
ORDER BY criterion_id ASC;

-- name: ListWorkshopAllAssessmentScores :many
SELECT s.id, s.assessment_id, s.criterion_id, s.points, s.comment, s.metadata, s.created_at, s.updated_at
FROM workshop_assessment_scores AS s
JOIN workshop_assessments AS a ON a.id = s.assessment_id
WHERE a.activity_id = @activity_id
ORDER BY s.assessment_id ASC, s.criterion_id ASC;

-- name: UpsertWorkshopAssessmentScore :one
INSERT INTO workshop_assessment_scores (id, assessment_id, criterion_id, points, comment)
VALUES (@id, @assessment_id, @criterion_id, @points, @comment)
ON CONFLICT (assessment_id, criterion_id) DO UPDATE
SET points = EXCLUDED.points,
    comment = EXCLUDED.comment,
    updated_at = NOW()
RETURNING id, assessment_id, criterion_id, points, comment, metadata, created_at, updated_at;
