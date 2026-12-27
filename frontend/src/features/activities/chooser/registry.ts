import {
  BookA,
  BookMarked,
  BookOpenText,
  BookText,
  CalendarCheck2,
  ClipboardList,
  FileImage,
  FileText,
  FolderOpen,
  Link2,
  ListChecks,
  MessagesSquare,
  Smile,
  StickyNote,
  Vote,
} from 'lucide-react'
import type { LucideIcon } from 'lucide-react'
import type { ActivityModuleKey, ActivityToneToken } from './chooserLogic.ts'

export const MODULE_TONE_CLASSES: Readonly<Record<ActivityToneToken, string>> = {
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
}

export const MODULE_ICONS: Readonly<Record<ActivityModuleKey, LucideIcon>> = {
  assignment: ClipboardList,
  quiz: ListChecks,
  file: FileText,
  page: BookOpenText,
  url: Link2,
  text_media: FileImage,
  folder: FolderOpen,
  book: BookMarked,
  forum: MessagesSquare,
  choice: Vote,
  attendance: CalendarCheck2,
  feedback: Smile,
  glossary: BookA,
  sticky_notes: StickyNote,
  wiki: BookText,
}
