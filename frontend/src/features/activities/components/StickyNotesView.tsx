import {
  ChevronLeft,
  ChevronRight,
  Lock,
  Pencil,
  Plus,
  ThumbsUp,
  Trash2,
  Unlock,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import {
  Button,
  cn,
  Dialog,
  Input,
  Select,
  StatusIndicator,
  Textarea,
} from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import {
  MAX_COLUMN_TITLE,
  MAX_COLUMNS,
  MAX_NOTE_BODY,
  moveColumnInOrder,
  resolveNoteAuthorDisplay,
  STICKY_NOTE_TONES,
  validateColumnTitle,
  validateNoteBody,
} from '../stickynotes/guards.ts'
import type {
  StickyNote,
  StickyNoteColumn,
  StickyNoteColumnTone,
  StickyNotesBoard,
} from '../stickynotes/types.ts'
import {
  useStickyNotesMutations,
  useStickyNotesQuery,
} from '../stickynotes/useStickyNotesQueries.ts'

export interface StickyNotesViewProps {
  readonly courseId: string
  readonly activityId: string
}

const COLUMN_HEADER_TONE_CLASSES: Readonly<Record<StickyNoteColumnTone, string>> = {
  neutral: 'bg-surface-muted text-foreground',
  accent: 'bg-accent-soft text-accent-foreground',
  info: 'bg-activity-wiki-bg text-activity-wiki-fg',
  success: 'bg-success-soft text-success-foreground',
  warning: 'bg-warning-soft text-warning-foreground',
}

interface ColumnDialogProps {
  readonly activityId: string
  readonly column?: StickyNoteColumn
  readonly onClose: () => void
}

function ColumnDialog({ activityId, column, onClose }: ColumnDialogProps) {
  const { t, locale } = useI18n()
  const { createColumn, updateColumn } = useStickyNotesMutations(activityId)
  const [title, setTitle] = useState(column?.title ?? '')
  const [tone, setTone] = useState<StickyNoteColumnTone>(column?.tone ?? 'neutral')
  const [error, setError] = useState<string | null>(null)
  const [titleError, setTitleError] = useState<string | undefined>(undefined)

  const toneOptions = STICKY_NOTE_TONES.map((value) => ({
    value,
    label:
      value === 'neutral'
        ? t('activity.stickyNotes.toneNeutral')
        : value === 'accent'
          ? t('activity.stickyNotes.toneAccent')
          : value === 'info'
            ? t('activity.stickyNotes.toneInfo')
            : value === 'success'
              ? t('activity.stickyNotes.toneSuccess')
              : t('activity.stickyNotes.toneWarning'),
  }))

  const pending = createColumn.isPending || updateColumn.isPending

  const handleSubmit = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setError(null)
    const problem = validateColumnTitle(title)
    if (problem !== null) {
      setTitleError(
        problem === 'required'
          ? t('activity.stickyNotes.columnTitleRequired')
          : t('activity.stickyNotes.columnTitleTooLong', { max: MAX_COLUMN_TITLE }),
      )
      return
    }
    setTitleError(undefined)
    try {
      if (column !== undefined) {
        await updateColumn.mutateAsync({ columnId: column.id, body: { title: title.trim(), tone } })
      } else {
        await createColumn.mutateAsync({ title: title.trim(), tone })
      }
      onClose()
    } catch (cause: unknown) {
      const formErr = toFormError(
        cause,
        undefined,
        {
          sticky_notes_too_many_columns: t('activity.stickyNotes.errTooManyColumns', {
            max: MAX_COLUMNS,
          }),
        },
        locale,
      )
      setError(formErr.message)
      setTitleError(formErr.fields['title'])
    }
  }

  return (
    <Dialog
      open
      title={
        column !== undefined
          ? t('activity.stickyNotes.columnFormEditTitle')
          : t('activity.stickyNotes.columnFormCreateTitle')
      }
      onClose={onClose}
    >
      <form onSubmit={(event) => void handleSubmit(event)} className="space-y-4">
        {error !== null && <ErrorNotice message={error} />}
        <Input
          label={t('activity.stickyNotes.columnTitleLabel')}
          name="column_title"
          value={title}
          onChange={(event) => setTitle(event.target.value)}
          placeholder={t('activity.stickyNotes.columnTitlePlaceholder')}
          error={titleError}
          maxLength={MAX_COLUMN_TITLE}
          autoComplete="off"
          required
        />
        <Select
          label={t('activity.stickyNotes.columnToneLabel')}
          name="column_tone"
          value={tone}
          options={toneOptions}
          onChange={(event) => {
            const next = event.target.value
            if (
              next === 'neutral' ||
              next === 'accent' ||
              next === 'info' ||
              next === 'success' ||
              next === 'warning'
            ) {
              setTone(next)
            }
          }}
        />
        <div className="flex justify-end gap-2 pt-2">
          <Button variant="secondary" size="sm" onClick={onClose} disabled={pending}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" variant="primary" size="sm" loading={pending}>
            {t('activity.stickyNotes.saveColumn')}
          </Button>
        </div>
      </form>
    </Dialog>
  )
}

interface NoteCardProps {
  readonly note: StickyNote
  readonly columns: readonly StickyNoteColumn[]
  readonly board: StickyNotesBoard
  readonly voting: boolean
  readonly onVote: () => void
  readonly onUpdate: (body: { readonly body?: string; readonly column_id?: string }) => Promise<void>
  readonly onRequestDelete: () => void
}

function NoteCard({
  note,
  columns,
  board,
  voting,
  onVote,
  onUpdate,
  onRequestDelete,
}: NoteCardProps) {
  const { t, locale } = useI18n()
  const [editing, setEditing] = useState(false)
  const [draftBody, setDraftBody] = useState(note.body)
  const [draftColId, setDraftColId] = useState(note.column_id)
  const [saving, setSaving] = useState(false)
  const [editError, setEditError] = useState<string | null>(null)

  const authorDisplay = resolveNoteAuthorDisplay(note, board.anonymous_authors, board.can_manage)
  const authorLabel =
    authorDisplay.kind === 'named'
      ? authorDisplay.name
      : authorDisplay.kind === 'self_anonymous'
        ? t('activity.stickyNotes.authorSelfAnonymous')
        : authorDisplay.kind === 'anonymous'
          ? t('activity.stickyNotes.authorAnonymous')
          : t('activity.stickyNotes.authorGone')

  const columnOptions = columns.map((col) => ({ value: col.id, label: col.title }))

  const openEdit = () => {
    setDraftBody(note.body)
    setDraftColId(note.column_id)
    setEditError(null)
    setEditing(true)
  }

  const handleSave = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const problem = validateNoteBody(draftBody)
    if (problem !== null) {
      setEditError(
        problem === 'required'
          ? t('activity.stickyNotes.noteBodyRequired')
          : t('activity.stickyNotes.noteBodyTooLong', { max: MAX_NOTE_BODY }),
      )
      return
    }
    setSaving(true)
    setEditError(null)
    try {
      await onUpdate({
        body: draftBody.trim(),
        ...(draftColId !== note.column_id ? { column_id: draftColId } : {}),
      })
      setEditing(false)
    } catch (cause: unknown) {
      setEditError(
        toFormError(
          cause,
          undefined,
          { sticky_notes_locked: t('activity.stickyNotes.errLocked') },
          locale,
        ).message,
      )
    } finally {
      setSaving(false)
    }
  }

  const handleQuickMove = async (nextColumnId: string) => {
    if (nextColumnId === note.column_id) {
      return
    }
    setSaving(true)
    setEditError(null)
    try {
      await onUpdate({ column_id: nextColumnId })
    } catch (cause: unknown) {
      setEditError(
        toFormError(
          cause,
          undefined,
          { sticky_notes_locked: t('activity.stickyNotes.errLocked') },
          locale,
        ).message,
      )
    } finally {
      setSaving(false)
    }
  }

  if (editing) {
    return (
      <form
        onSubmit={(event) => void handleSave(event)}
        className="space-y-3 rounded-md bg-surface p-3.5 shadow-card"
      >
        {editError !== null && (
          <p role="alert" className="text-xs text-danger">
            {editError}
          </p>
        )}
        <Textarea
          label={t('activity.stickyNotes.noteBodyLabel')}
          name={`edit-note-${note.id}`}
          rows={3}
          value={draftBody}
          onChange={(event) => setDraftBody(event.target.value)}
          maxLength={MAX_NOTE_BODY}
        />
        {note.can_move && columns.length > 1 && (
          <Select
            label={t('activity.stickyNotes.moveNoteLabel')}
            name={`move-note-${note.id}`}
            value={draftColId}
            options={columnOptions}
            onChange={(event) => setDraftColId(event.target.value)}
          />
        )}
        <div className="flex justify-end gap-1.5">
          <Button
            variant="ghost"
            size="sm"
            onClick={() => setEditing(false)}
            disabled={saving}
          >
            {t('common.cancel')}
          </Button>
          <Button type="submit" variant="primary" size="sm" loading={saving}>
            {t('common.save')}
          </Button>
        </div>
      </form>
    )
  }

  return (
    <article className="space-y-3 rounded-md bg-surface p-3.5 shadow-card transition-shadow hover:shadow-card-hover">
      {editError !== null && (
        <p role="alert" className="text-xs text-danger">
          {editError}
        </p>
      )}
      <p className="text-sm whitespace-pre-wrap wrap-anywhere text-foreground">{note.body}</p>

      <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border pt-2.5">
        <span className="min-w-0 truncate text-xs text-text-muted">{authorLabel}</span>

        <div className="flex shrink-0 items-center gap-1">
          {board.allow_votes && (
            <button
              type="button"
              disabled={!board.can_vote || voting}
              aria-pressed={note.my_voted}
              aria-label={
                note.my_voted
                  ? t('activity.stickyNotes.unvoteAria', { count: note.vote_count })
                  : t('activity.stickyNotes.voteAria', { count: note.vote_count })
              }
              onClick={onVote}
              className={cn(
                'inline-flex h-7 cursor-pointer items-center gap-1 rounded-sm border px-2 text-xs font-medium tabular-nums transition-colors',
                'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                'disabled:cursor-not-allowed disabled:opacity-55',
                note.my_voted
                  ? 'border-primary bg-primary text-primary-foreground'
                  : 'border-border bg-surface text-text-muted hover:bg-surface-muted hover:text-foreground',
              )}
            >
              <ThumbsUp className="h-3 w-3" aria-hidden="true" />
              <span>{note.vote_count}</span>
            </button>
          )}
          {note.can_edit && (
            <Button
              variant="ghost"
              size="sm"
              aria-label={t('activity.stickyNotes.editNoteAria')}
              onClick={openEdit}
            >
              <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
            </Button>
          )}
          {note.can_delete && (
            <Button
              variant="ghost-danger"
              size="sm"
              aria-label={t('activity.stickyNotes.deleteNoteAria')}
              onClick={onRequestDelete}
            >
              <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
            </Button>
          )}
        </div>
      </div>

      {note.can_move && columns.length > 1 && (
        <div className="pt-0.5">
          <Select
            label={t('activity.stickyNotes.moveNoteLabel')}
            name={`quick-move-${note.id}`}
            value={note.column_id}
            options={columnOptions}
            disabled={saving}
            onChange={(event) => void handleQuickMove(event.target.value)}
          />
        </div>
      )}
    </article>
  )
}

interface ColumnLaneProps {
  readonly column: StickyNoteColumn
  readonly index: number
  readonly totalColumns: number
  readonly board: StickyNotesBoard
  readonly votingNoteId: string | null
  readonly reordering: boolean
  readonly onMoveColumn: (offset: -1 | 1) => void
  readonly onEditColumn: () => void
  readonly onDeleteColumn: () => void
  readonly onCreateNote: (body: string) => Promise<void>
  readonly onUpdateNote: (
    noteId: string,
    body: { readonly body?: string; readonly column_id?: string },
  ) => Promise<void>
  readonly onDeleteNote: (note: StickyNote) => void
  readonly onVoteNote: (noteId: string) => void
}

function ColumnLane({
  column,
  index,
  totalColumns,
  board,
  votingNoteId,
  reordering,
  onMoveColumn,
  onEditColumn,
  onDeleteColumn,
  onCreateNote,
  onUpdateNote,
  onDeleteNote,
  onVoteNote,
}: ColumnLaneProps) {
  const { t, locale } = useI18n()
  const [composing, setComposing] = useState(false)
  const [body, setBody] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [composeError, setComposeError] = useState<string | null>(null)

  const handleAddNote = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const problem = validateNoteBody(body)
    if (problem !== null) {
      setComposeError(
        problem === 'required'
          ? t('activity.stickyNotes.noteBodyRequired')
          : t('activity.stickyNotes.noteBodyTooLong', { max: MAX_NOTE_BODY }),
      )
      return
    }
    setSubmitting(true)
    setComposeError(null)
    try {
      await onCreateNote(body.trim())
      setBody('')
      setComposing(false)
    } catch (cause: unknown) {
      setComposeError(
        toFormError(
          cause,
          undefined,
          {
            sticky_notes_locked: t('activity.stickyNotes.errLocked'),
            sticky_notes_limit_reached: t('activity.stickyNotes.errLimitReached'),
            rate_limited: t('activity.stickyNotes.errRateLimited'),
          },
          locale,
        ).message,
      )
    } finally {
      setSubmitting(false)
    }
  }

  const countLabel =
    column.notes.length === 1
      ? t('activity.stickyNotes.noteCountOne')
      : t('activity.stickyNotes.noteCount', { count: column.notes.length })

  return (
    <section
      aria-label={column.title}
      className="flex w-full shrink-0 flex-col overflow-hidden rounded-md border border-border bg-surface-muted/55 sm:w-80"
    >
      <header
        className={cn(
          'flex items-start justify-between gap-2 border-b border-border px-3.5 py-3',
          COLUMN_HEADER_TONE_CLASSES[column.tone],
        )}
      >
        <div className="min-w-0">
          <h2 className="font-display text-base font-medium wrap-anywhere">{column.title}</h2>
          <p className="text-xs tabular-nums opacity-80">{countLabel}</p>
        </div>

        {board.can_manage && (
          <div className="flex shrink-0 items-center gap-0.5">
            <Button
              variant="ghost"
              size="sm"
              disabled={reordering || index === 0}
              aria-label={t('activity.stickyNotes.moveColumnLeft', { title: column.title })}
              onClick={() => onMoveColumn(-1)}
            >
              <ChevronLeft className="h-3.5 w-3.5" aria-hidden="true" />
            </Button>
            <Button
              variant="ghost"
              size="sm"
              disabled={reordering || index === totalColumns - 1}
              aria-label={t('activity.stickyNotes.moveColumnRight', { title: column.title })}
              onClick={() => onMoveColumn(1)}
            >
              <ChevronRight className="h-3.5 w-3.5" aria-hidden="true" />
            </Button>
            <Button
              variant="ghost"
              size="sm"
              aria-label={t('activity.stickyNotes.editColumnAria', { title: column.title })}
              onClick={onEditColumn}
            >
              <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
            </Button>
            <Button
              variant="ghost-danger"
              size="sm"
              aria-label={t('activity.stickyNotes.deleteColumnAria', { title: column.title })}
              onClick={onDeleteColumn}
            >
              <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
            </Button>
          </div>
        )}
      </header>

      <div className="flex-1 space-y-3 p-3">
        {column.notes.length === 0 ? (
          <p className="py-2 text-xs text-text-muted">{t('activity.stickyNotes.columnEmpty')}</p>
        ) : (
          column.notes.map((note) => (
            <NoteCard
              key={note.id}
              note={note}
              columns={board.columns}
              board={board}
              voting={votingNoteId === note.id}
              onVote={() => onVoteNote(note.id)}
              onUpdate={(changes) => onUpdateNote(note.id, changes)}
              onRequestDelete={() => onDeleteNote(note)}
            />
          ))
        )}

        {board.can_add_note &&
          (composing ? (
            <form
              onSubmit={(event) => void handleAddNote(event)}
              className="space-y-2.5 rounded-md bg-surface p-3 shadow-card"
            >
              {composeError !== null && (
                <p role="alert" className="text-xs text-danger">
                  {composeError}
                </p>
              )}
              <Textarea
                label={t('activity.stickyNotes.noteBodyLabel')}
                name={`new-note-${column.id}`}
                rows={3}
                value={body}
                onChange={(event) => setBody(event.target.value)}
                placeholder={t('activity.stickyNotes.noteBodyPlaceholder')}
                maxLength={MAX_NOTE_BODY}
              />
              <div className="flex items-center justify-between gap-2">
                <span className="font-mono text-xs tabular-nums text-text-muted">
                  {[...body.trim()].length}/{MAX_NOTE_BODY}
                </span>
                <div className="flex gap-1.5">
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => {
                      setComposing(false)
                      setComposeError(null)
                    }}
                    disabled={submitting}
                  >
                    {t('common.cancel')}
                  </Button>
                  <Button type="submit" variant="primary" size="sm" loading={submitting}>
                    {submitting
                      ? t('activity.stickyNotes.postingNote')
                      : t('activity.stickyNotes.postNote')}
                  </Button>
                </div>
              </div>
            </form>
          ) : (
            <Button
              variant="secondary"
              size="sm"
              className="w-full justify-center"
              onClick={() => setComposing(true)}
            >
              <Plus className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{t('activity.stickyNotes.addNote')}</span>
            </Button>
          ))}
      </div>
    </section>
  )
}

/** Multi-column collaborative sticky notes board. Loaded lazily via ActivityRegistryView. */
export function StickyNotesView({ courseId, activityId }: StickyNotesViewProps) {
  const { t, locale } = useI18n()
  const query = useStickyNotesQuery(activityId)
  const mutations = useStickyNotesMutations(activityId)
  const [columnDialog, setColumnDialog] = useState<'create' | StickyNoteColumn | null>(null)
  const [deletingColumn, setDeletingColumn] = useState<StickyNoteColumn | null>(null)
  const [deletingNote, setDeletingNote] = useState<StickyNote | null>(null)
  const [boardError, setBoardError] = useState<string | null>(null)
  const slotContext = useMemo(() => ({ courseId, activityId }), [courseId, activityId])

  if (query.data === undefined) {
    return query.isError ? (
      <ErrorNotice
        message={toFormError(query.error, undefined, undefined, locale).message}
        onRetry={() => void query.refetch()}
      />
    ) : (
      <p role="status" aria-live="polite" className="text-sm text-text-muted">
        {t('activity.stickyNotes.loading')}
      </p>
    )
  }

  const board = query.data
  const maxNotes = board.max_notes_per_user
  const quotaReached =
    !board.can_manage && maxNotes !== null && maxNotes !== undefined && board.my_note_count >= maxNotes

  const handleToggleLock = async () => {
    setBoardError(null)
    try {
      await mutations.updateBoard.mutateAsync({ locked: !board.locked })
    } catch (cause: unknown) {
      setBoardError(toFormError(cause, undefined, undefined, locale).message)
    }
  }

  const handleMoveColumn = async (index: number, offset: -1 | 1) => {
    const nextOrder = moveColumnInOrder(board.columns, index, offset)
    if (nextOrder === null) {
      return
    }
    setBoardError(null)
    try {
      await mutations.reorderColumns.mutateAsync(nextOrder.map((c) => c.id))
    } catch (cause: unknown) {
      setBoardError(toFormError(cause, undefined, undefined, locale).message)
    }
  }

  const handleVote = async (noteId: string) => {
    setBoardError(null)
    try {
      await mutations.toggleVote.mutateAsync(noteId)
    } catch (cause: unknown) {
      setBoardError(
        toFormError(
          cause,
          undefined,
          {
            sticky_notes_locked: t('activity.stickyNotes.errLocked'),
            sticky_notes_votes_disabled: t('activity.stickyNotes.errVotesDisabled'),
            rate_limited: t('activity.stickyNotes.errRateLimited'),
          },
          locale,
        ).message,
      )
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-3 text-xs text-text-muted">
          {board.locked && (
            <StatusIndicator
              label={t('activity.stickyNotes.boardLockedBadge')}
              tone="warning"
              variant="badge"
            />
          )}
          {board.anonymous_authors && <span>{t('activity.stickyNotes.anonymousNotice')}</span>}
          {!board.can_manage && maxNotes !== null && maxNotes !== undefined && (
            <span className="tabular-nums">
              {t('activity.stickyNotes.quotaSummary', {
                used: board.my_note_count,
                max: maxNotes,
              })}
            </span>
          )}
        </div>

        {board.can_manage && (
          <div className="flex flex-wrap items-center gap-2">
            <Button
              variant="secondary"
              size="sm"
              loading={mutations.updateBoard.isPending}
              onClick={() => void handleToggleLock()}
            >
              {board.locked ? (
                <Unlock className="h-3.5 w-3.5" aria-hidden="true" />
              ) : (
                <Lock className="h-3.5 w-3.5" aria-hidden="true" />
              )}
              <span>
                {mutations.updateBoard.isPending
                  ? t('activity.stickyNotes.locking')
                  : board.locked
                    ? t('activity.stickyNotes.unlockBoard')
                    : t('activity.stickyNotes.lockBoard')}
              </span>
            </Button>
            <Button
              variant="primary"
              size="sm"
              disabled={board.columns.length >= MAX_COLUMNS}
              onClick={() => setColumnDialog('create')}
            >
              <Plus className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{t('activity.stickyNotes.addColumn')}</span>
            </Button>
          </div>
        )}
      </div>

      {board.locked && !board.can_manage && (
        <div
          role="status"
          className="rounded-sm border border-warning bg-warning-soft px-3.5 py-2.5 text-sm text-warning-foreground"
        >
          {t('activity.stickyNotes.boardLockedNotice')}
        </div>
      )}

      {quotaReached && !board.locked && (
        <div
          role="status"
          className="rounded-sm border border-border bg-surface-muted px-3.5 py-2.5 text-sm text-text-muted"
        >
          {t('activity.stickyNotes.quotaReached', { max: maxNotes })}
        </div>
      )}

      {boardError !== null && <ErrorNotice message={boardError} />}

      {board.columns.length === 0 ? (
        <section className="space-y-4 rounded-md border border-border bg-surface p-6 shadow-card sm:p-8">
          <p className="max-w-prose text-sm text-text-muted">
            {board.can_manage
              ? t('activity.stickyNotes.emptyManager')
              : t('activity.stickyNotes.emptyStudent')}
          </p>
          {board.can_manage && (
            <div>
              <Button variant="primary" size="sm" onClick={() => setColumnDialog('create')}>
                <Plus className="h-3.5 w-3.5" aria-hidden="true" />
                <span>{t('activity.stickyNotes.addColumn')}</span>
              </Button>
            </div>
          )}
        </section>
      ) : (
        <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:overflow-x-auto sm:pb-3">
          {board.columns.map((column, index) => (
            <ColumnLane
              key={column.id}
              column={column}
              index={index}
              totalColumns={board.columns.length}
              board={board}
              votingNoteId={
                mutations.toggleVote.isPending ? (mutations.toggleVote.variables ?? null) : null
              }
              reordering={mutations.reorderColumns.isPending}
              onMoveColumn={(offset) => void handleMoveColumn(index, offset)}
              onEditColumn={() => setColumnDialog(column)}
              onDeleteColumn={() => setDeletingColumn(column)}
              onCreateNote={async (noteBody) => {
                await mutations.createNote.mutateAsync({ column_id: column.id, body: noteBody })
              }}
              onUpdateNote={async (noteId, changes) => {
                await mutations.updateNote.mutateAsync({ noteId, body: changes })
              }}
              onDeleteNote={(note) => setDeletingNote(note)}
              onVoteNote={(noteId) => void handleVote(noteId)}
            />
          ))}
        </div>
      )}

      <ExtensionSlot name="activity.sticky_notes.footer" context={slotContext} />

      {columnDialog !== null && (
        <ColumnDialog
          activityId={activityId}
          column={columnDialog === 'create' ? undefined : columnDialog}
          onClose={() => setColumnDialog(null)}
        />
      )}

      {deletingColumn !== null && (
        <ConfirmDialog
          title={t('activity.stickyNotes.deleteColumnTitle')}
          confirmLabel={t('activity.stickyNotes.deleteColumnTitle')}
          pendingLabel={t('common.deleting')}
          onConfirm={() => mutations.deleteColumn.mutateAsync(deletingColumn.id)}
          onClose={() => setDeletingColumn(null)}
        >
          <p>
            {t('activity.stickyNotes.deleteColumnBody', {
              title: deletingColumn.title,
              count: deletingColumn.notes.length,
            })}
          </p>
        </ConfirmDialog>
      )}

      {deletingNote !== null && (
        <ConfirmDialog
          title={t('activity.stickyNotes.deleteNoteTitle')}
          confirmLabel={t('activity.stickyNotes.deleteNoteTitle')}
          pendingLabel={t('common.deleting')}
          errorByCode={{ sticky_notes_locked: t('activity.stickyNotes.errLocked') }}
          onConfirm={() => mutations.deleteNote.mutateAsync(deletingNote.id)}
          onClose={() => setDeletingNote(null)}
        >
          <p>{t('activity.stickyNotes.deleteNoteBody')}</p>
          <p className="whitespace-pre-wrap wrap-anywhere text-sm font-medium">
            {deletingNote.body}
          </p>
        </ConfirmDialog>
      )}
    </div>
  )
}
