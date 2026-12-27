import { useI18n } from '../../../core/i18n/index.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { useActivityMutations } from '../hooks/useActivityQueries.ts'
import type { Activity } from '../types.ts'

export interface DeleteActivityDialogProps {
  readonly activity: Activity
  readonly onDeleted?: () => Promise<void>
  readonly onClose: () => void
}

export function DeleteActivityDialog({ activity, onDeleted, onClose }: DeleteActivityDialogProps) {
  const { t } = useI18n()
  const { remove } = useActivityMutations(activity.course_id)
  const title =
    activity.kind === 'assignment'
      ? t('activity.delete.titleAssignment')
      : activity.kind === 'quiz'
        ? t('activity.delete.titleQuiz')
        : activity.kind === 'forum'
          ? t('activity.delete.titleForum')
          : activity.kind === 'choice'
            ? t('activity.delete.titleChoice')
            : activity.kind === 'attendance'
              ? t('activity.delete.titleAttendance')
              : activity.kind === 'feedback'
                ? t('activity.delete.titleFeedback')
                : activity.kind === 'glossary'
                  ? t('activity.delete.titleGlossary')
                  : activity.kind === 'sticky_notes'
                    ? t('activity.delete.titleStickyNotes')
                    : activity.kind === 'wiki'
                      ? t('activity.delete.titleWiki')
                      : activity.kind === 'lesson'
                        ? t('activity.delete.titleLesson')
                        : activity.kind === 'workshop'
                          ? t('activity.delete.titleWorkshop')
                          : activity.kind === 'database'
                            ? t('activity.delete.titleDatabase')
                            : activity.kind === 'imscp'
                              ? t('activity.delete.titleImscp')
                              : activity.kind === 'scorm'
                                ? t('activity.delete.titleScorm')
                                : activity.kind === 'h5p'
                                  ? t('activity.delete.titleH5p')
                                  : t('activity.delete.titleMaterial')

  return (
    <ConfirmDialog
      title={title}
      confirmLabel={title}
      pendingLabel={t('common.deleting')}
      errorByStatus={{ 403: t('activity.delete.forbidden') }}
      onConfirm={async () => {
        await remove.mutateAsync(activity.id)
        await onDeleted?.()
      }}
      onClose={onClose}
    >
      <p>
        {t('activity.delete.bodyPrefix')}{' '}
        <span className="font-semibold">{activity.title}</span> {t('activity.delete.bodySuffix')}
      </p>
      {activity.kind === 'assignment' && (
        <p className="text-text-muted">{t('activity.delete.assignmentNote')}</p>
      )}
      {activity.kind === 'quiz' && (
        <p className="text-text-muted">{t('activity.delete.quizNote')}</p>
      )}
      {activity.kind === 'forum' && (
        <p className="text-text-muted">{t('activity.delete.forumNote')}</p>
      )}
      {activity.kind === 'choice' && (
        <p className="text-text-muted">{t('activity.delete.choiceNote')}</p>
      )}
      {activity.kind === 'attendance' && (
        <p className="text-text-muted">{t('activity.delete.attendanceNote')}</p>
      )}
      {activity.kind === 'feedback' && (
        <p className="text-text-muted">{t('activity.delete.feedbackNote')}</p>
      )}
      {activity.kind === 'glossary' && (
        <p className="text-text-muted">{t('activity.delete.glossaryNote')}</p>
      )}
      {activity.kind === 'sticky_notes' && (
        <p className="text-text-muted">{t('activity.delete.stickyNotesNote')}</p>
      )}
      {activity.kind === 'wiki' && (
        <p className="text-text-muted">{t('activity.delete.wikiNote')}</p>
      )}
      {activity.kind === 'lesson' && (
        <p className="text-text-muted">{t('activity.delete.lessonNote')}</p>
      )}
      {activity.kind === 'workshop' && (
        <p className="text-text-muted">{t('activity.delete.workshopNote')}</p>
      )}
      {activity.kind === 'database' && (
        <p className="text-text-muted">{t('activity.delete.databaseNote')}</p>
      )}
      {activity.kind === 'imscp' && (
        <p className="text-text-muted">{t('activity.delete.imscpNote')}</p>
      )}
      {activity.kind === 'scorm' && (
        <p className="text-text-muted">{t('activity.delete.scormNote')}</p>
      )}
      {activity.kind === 'h5p' && (
        <p className="text-text-muted">{t('activity.delete.h5pNote')}</p>
      )}
    </ConfirmDialog>
  )
}
