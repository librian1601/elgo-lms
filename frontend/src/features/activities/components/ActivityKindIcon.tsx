import {
  BookA,
  BookMarked,
  BookOpenText,
  BookText,
  CalendarCheck2,
  ClipboardList,
  Database,
  FileImage,
  FileText,
  FolderOpen,
  Link2,
  ListChecks,
  MessagesSquare,
  MousePointerClick,
  Package,
  PackageCheck,
  Route,
  Scale,
  Smile,
  StickyNote,
  Vote,
} from 'lucide-react'
import { cn } from '../../../components/ui/cn.ts'
import type { Activity, ActivityKind } from '../types.ts'

export type ActivityIconSize = 'sm' | 'md'

export interface ActivityKindIconProps {
  readonly activity: Pick<Activity, 'kind' | 'resource'>
  readonly size?: ActivityIconSize
  readonly className?: string
}

const TINT_CLASSES: Readonly<Record<ActivityKind, string>> = {
  page: 'bg-activity-page-bg text-activity-page-fg',
  resource: 'bg-activity-resource-bg text-activity-resource-fg',
  assignment: 'bg-activity-assignment-bg text-activity-assignment-fg',
  quiz: 'bg-activity-quiz-bg text-activity-quiz-fg',
  text_media: 'bg-activity-text-media-bg text-activity-text-media-fg',
  folder: 'bg-activity-folder-bg text-activity-folder-fg',
  book: 'bg-activity-book-bg text-activity-book-fg',
  forum: 'bg-activity-forum-bg text-activity-forum-fg',
  choice: 'bg-activity-choice-bg text-activity-choice-fg',
  attendance: 'bg-activity-attendance-bg text-activity-attendance-fg',
  feedback: 'bg-activity-feedback-bg text-activity-feedback-fg',
  glossary: 'bg-activity-glossary-bg text-activity-glossary-fg',
  sticky_notes: 'bg-activity-sticky-notes-bg text-activity-sticky-notes-fg',
  wiki: 'bg-activity-wiki-bg text-activity-wiki-fg',
  lesson: 'bg-activity-lesson-bg text-activity-lesson-fg',
  workshop: 'bg-activity-workshop-bg text-activity-workshop-fg',
  database: 'bg-activity-database-bg text-activity-database-fg',
  imscp: 'bg-activity-imscp-bg text-activity-imscp-fg',
  scorm: 'bg-activity-scorm-bg text-activity-scorm-fg',
  h5p: 'bg-activity-h5p-bg text-activity-h5p-fg',
}

const BOX_SIZE_CLASSES: Readonly<Record<ActivityIconSize, string>> = {
  sm: 'h-6 w-6 rounded-sm',
  md: 'h-8 w-8 rounded-sm',
}

const ICON_SIZE_CLASSES: Readonly<Record<ActivityIconSize, string>> = {
  sm: 'h-3.5 w-3.5',
  md: 'h-4 w-4',
}

/** Tinted semantic activity icon container using Warm Studio Campus activity tokens. */
export function ActivityKindIcon({ activity, size = 'md', className }: ActivityKindIconProps) {
  const Icon =
    activity.kind === 'assignment'
      ? ClipboardList
      : activity.kind === 'quiz'
        ? ListChecks
        : activity.kind === 'page'
          ? BookOpenText
          : activity.kind === 'text_media'
            ? FileImage
            : activity.kind === 'folder'
              ? FolderOpen
              : activity.kind === 'book'
                ? BookMarked
                : activity.kind === 'forum'
                  ? MessagesSquare
                  : activity.kind === 'choice'
                    ? Vote
                    : activity.kind === 'attendance'
                      ? CalendarCheck2
                      : activity.kind === 'feedback'
                        ? Smile
                        : activity.kind === 'glossary'
                          ? BookA
                          : activity.kind === 'sticky_notes'
                            ? StickyNote
                            : activity.kind === 'wiki'
                              ? BookText
                              : activity.kind === 'lesson'
                                ? Route
                                : activity.kind === 'workshop'
                                  ? Scale
                                  : activity.kind === 'database'
                                    ? Database
                                    : activity.kind === 'imscp'
                                      ? Package
                                      : activity.kind === 'scorm'
                                        ? PackageCheck
                                        : activity.kind === 'h5p'
                                          ? MousePointerClick
                                          : activity.resource?.resource_type === 'url'
                                            ? Link2
                                            : FileText

  return (
    <span
      aria-hidden="true"
      className={cn(
        'inline-flex shrink-0 items-center justify-center',
        TINT_CLASSES[activity.kind],
        BOX_SIZE_CLASSES[size],
        className,
      )}
    >
      <Icon className={ICON_SIZE_CLASSES[size]} />
    </span>
  )
}
