import {
  DndContext,
  DragOverlay,
  MeasuringStrategy,
  defaultDropAnimationSideEffects,
  useDroppable,
} from '@dnd-kit/core'
import type {
  DragEndEvent,
  DragOverEvent,
  DragStartEvent,
  DropAnimation,
  UniqueIdentifier,
} from '@dnd-kit/core'
import { SortableContext, useSortable, verticalListSortingStrategy } from '@dnd-kit/sortable'
import { CSS } from '@dnd-kit/utilities'
import {
  ArrowDown,
  ArrowUp,
  CornerDownRight,
  EllipsisVertical,
  GripVertical,
  Pencil,
  Trash2,
} from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { Link } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { Button, DropdownMenu, buttonClassName } from '../../../components/ui/index.ts'
import type { DropdownMenuItem } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useMediaQuery } from '../../../core/ui/useMediaQuery.ts'
import {
  DragHandle,
  DropIndicator,
  DropZone,
  describeDrop,
  pointerOrNearestEdge,
  useDndAccessibility,
  useDndSensors,
} from '../../../shared/dnd/index.ts'
import type { SpokenItem } from '../../../shared/dnd/index.ts'
import {
  changedOrder,
  changedPlacement,
  dropItemOver,
  dropZoneId,
  findPlacement,
  indexOfItem,
  moveItemBetweenContainers,
  reorderList,
} from '../../../shared/dnd/reorderUtils.ts'
import { ActivityKindIcon } from '../../activities/components/ActivityKindIcon.tsx'
import { ActivityRow } from '../../activities/components/ActivityRow.tsx'
import type { CompletionView } from '../../activities/components/ActivityRow.tsx'
import { DeleteActivityDialog } from '../../activities/components/DeleteActivityDialog.tsx'
import { SectionActivities } from '../../activities/components/SectionActivities.tsx'
import { useManualCompletion } from '../../activities/hooks/useManualCompletion.ts'
import type { ManualCompletion } from '../../activities/hooks/useManualCompletion.ts'
import type { Activity } from '../../activities/types.ts'
import { editActivityRoute } from '../../activities/utils/format.ts'
import { editQuizRoute } from '../../quizzes/utils/routes.ts'
import { useSyllabusOrder } from '../hooks/useSyllabusOrder.ts'
import type { SyllabusOrderFailure } from '../hooks/useSyllabusOrder.ts'
import type { Section } from '../types.ts'
import { toFormError } from '../utils/format.ts'
import { editSectionRoute } from '../utils/routes.ts'
import type { SyllabusSection } from '../utils/syllabus.ts'
import { AddActivityButton } from './AddActivityButton.tsx'
import { ErrorNotice } from './Feedback.tsx'
import { MoveActivityDialog } from './MoveActivityDialog.tsx'
import { SectionCard } from './SectionCard.tsx'
import type { SyllabusViewProps } from './SyllabusReader.tsx'

type Syllabus = readonly SyllabusSection[]

/** What is being dragged. Sections move among sections, activities anywhere. */
type Dragged = { readonly kind: 'section' | 'activity'; readonly id: string }

// Measured all the time: activities change sections, and so both change height.
const MEASURING = { droppable: { strategy: MeasuringStrategy.Always } }

const DROP_ANIMATION: DropAnimation = {
  duration: 180,
  sideEffects: defaultDropAnimationSideEffects({ styles: { active: { opacity: '0' } } }),
}

// ---- moving without dragging

interface MoveMenuProps {
  readonly title: string
  readonly isFirst: boolean
  readonly isLast: boolean
  readonly onMove: (offset: -1 | 1) => void
  readonly more?: readonly DropdownMenuItem[]
}

function MoveMenu({ title, isFirst, isLast, onMove, more = [] }: MoveMenuProps) {
  const { t } = useI18n()
  return (
    <DropdownMenu
      iconLabel={t('course.syllabus.moveMenu', { title })}
      label={<EllipsisVertical className="h-4 w-4" aria-hidden="true" />}
      variant="ghost"
      size="sm"
      items={[
        {
          id: 'up',
          label: t('course.syllabus.moveUp'),
          icon: <ArrowUp className="h-4 w-4" />,
          disabled: isFirst,
          onSelect: () => onMove(-1),
        },
        {
          id: 'down',
          label: t('course.syllabus.moveDown'),
          icon: <ArrowDown className="h-4 w-4" />,
          disabled: isLast,
          onSelect: () => onMove(1),
        },
        ...more,
      ]}
    />
  )
}

// ---- activities

interface SortableActivityProps {
  readonly activity: Activity
  readonly dragged: Dragged | null
  readonly completion: CompletionView
  readonly manual: ManualCompletion
  readonly actions: ReactNode
}

function SortableActivity({
  activity,
  dragged,
  completion,
  manual,
  actions,
}: SortableActivityProps) {
  const { t } = useI18n()
  const {
    attributes,
    listeners,
    setNodeRef,
    setActivatorNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({
    id: activity.id,
    disabled: { draggable: false, droppable: dragged?.kind === 'section' },
    attributes: { roleDescription: t('dnd.handleRole') },
  })

  return (
    <ActivityRow
      ref={setNodeRef}
      style={{ transform: CSS.Translate.toString(transform), transition }}
      activity={activity}
      completion={completion}
      manual={manual}
      handle={
        <DragHandle
          ref={setActivatorNodeRef}
          label={t('dnd.handle', { title: activity.title })}
          attributes={attributes}
          listeners={listeners}
          className="-ms-1.5 -me-1.5"
        />
      }
      actions={actions}
      indicator={isDragging ? <DropIndicator /> : undefined}
    />
  )
}

interface EditableActivitiesProps {
  readonly courseId: string
  readonly section: Section
  readonly activities: readonly Activity[]
  readonly dragged: Dragged | null
  readonly completion: CompletionView
  readonly renderActions: (activity: Activity, index: number) => ReactNode
  /** Takes the place of the list when there are no activities. */
  readonly emptyZone: ReactNode
  readonly onAdd: () => void
}

function EditableActivities({
  courseId,
  section,
  activities,
  dragged,
  completion,
  renderActions,
  emptyZone,
  onAdd,
}: EditableActivitiesProps) {
  const { t } = useI18n()
  const manual = useManualCompletion(courseId)
  const ids = activities.map(({ id }) => id)

  return (
    <div className="space-y-2">
      {manual.error !== null && <ErrorNotice message={manual.error} />}
      <SortableContext id={section.id} items={ids} strategy={verticalListSortingStrategy}>
        {activities.length === 0 ? (
          emptyZone
        ) : (
          <ul
            aria-label={t('activity.listAria', { section: section.title })}
            className="divide-y divide-border"
          >
            {activities.map((activity, index) => (
              <SortableActivity
                key={activity.id}
                activity={activity}
                dragged={dragged}
                completion={completion}
                manual={manual}
                actions={renderActions(activity, index)}
              />
            ))}
          </ul>
        )}
      </SortableContext>
      <AddActivityButton section={section} divided={activities.length > 0} onAdd={onAdd} />
    </div>
  )
}

// ---- sections

interface SortableSectionProps {
  readonly section: Section
  readonly index: number
  readonly activityCount: number | undefined
  readonly expanded: boolean
  readonly onToggle: () => void
  readonly dragged: Dragged | null
  readonly canArrange: boolean
  readonly actions: ReactNode
  /** The section can be dropped on as a whole, having no activities to show. */
  readonly takesDrops: boolean
  readonly renderBody: (emptyZone: ReactNode) => ReactNode
}

function SortableSection({
  section,
  index,
  activityCount,
  expanded,
  onToggle,
  dragged,
  canArrange,
  actions,
  takesDrops,
  renderBody,
}: SortableSectionProps) {
  const { t } = useI18n()
  const isTarget = takesDrops && dragged?.kind === 'activity'
  const {
    attributes,
    listeners,
    setNodeRef,
    setActivatorNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({
    id: section.id,
    disabled: { draggable: !canArrange, droppable: !canArrange || dragged?.kind === 'activity' },
    attributes: { roleDescription: t('dnd.handleRole') },
  })
  const zone = useDroppable({ id: dropZoneId(section.id), disabled: !isTarget })

  return (
    <SectionCard
      ref={setNodeRef}
      style={{ transform: CSS.Translate.toString(transform), transition }}
      section={section}
      index={index}
      activityCount={activityCount}
      expanded={expanded}
      onToggle={onToggle}
      headerRef={expanded ? undefined : zone.setNodeRef}
      headerClassName={!expanded && zone.isOver ? 'bg-accent-soft' : undefined}
      handle={
        canArrange ? (
          <DragHandle
            ref={setActivatorNodeRef}
            label={t('dnd.handle', { title: section.title })}
            attributes={attributes}
            listeners={listeners}
            className="-ms-2 mt-0.5"
          />
        ) : undefined
      }
      actions={actions}
      indicator={isDragging ? <DropIndicator className="rounded-md" /> : undefined}
    >
      {expanded &&
        renderBody(
          <DropZone ref={zone.setNodeRef} ready={isTarget} isOver={zone.isOver}>
            {t('course.syllabus.emptySection')}
          </DropZone>,
        )}
    </SectionCard>
  )
}

/** What follows the pointer: the title only, however tall the item is. */
function DragPreview({ icon, title }: { readonly icon?: ReactNode; readonly title: string }) {
  return (
    <div className="flex w-fit max-w-full cursor-grabbing items-center gap-3 rounded-md border border-border bg-surface px-3 py-2.5 shadow-popover">
      <GripVertical className="h-4 w-4 shrink-0 text-text-muted" aria-hidden="true" />
      {icon}
      <span className="min-w-0 truncate text-sm font-medium text-foreground">{title}</span>
    </div>
  )
}

function FailureNotice({
  failure,
  onDismiss,
}: {
  readonly failure: SyllabusOrderFailure
  readonly onDismiss: () => void
}) {
  const { t, locale } = useI18n()
  const changed =
    failure.kind === 'section' ? t('course.sections.reorderError') : t('activity.reorderError')
  const reason = toFormError(
    failure.error,
    { 400: changed, 403: t('activity.reorderForbidden'), 404: changed, 409: changed },
    {},
    locale,
  ).message
  return (
    // Kept in view: the change may have been made far down the page.
    <div className="sticky top-20 z-30">
      <ErrorNotice
        message={`${t('course.syllabus.notSaved')} ${reason}`}
        onDismiss={onDismiss}
      />
    </div>
  )
}

export interface SyllabusEditorProps extends SyllabusViewProps {
  readonly canEditSections: boolean
  readonly canManageActivities: boolean
  readonly onAddActivity: (section: Section) => void
  readonly onDeleteSection: (section: Section) => void
}

/**
 * The syllabus in Edit Mode, arranged by dragging, with the keyboard, or from
 * the menu of each item. Loaded on demand: it brings @dnd-kit along.
 */
export function SyllabusEditor({
  courseId,
  sections,
  contents,
  collapsedIds,
  onToggleSection,
  completion,
  canEditSections,
  canManageActivities,
  onAddActivity,
  onDeleteSection,
}: SyllabusEditorProps) {
  const { t } = useI18n()
  const returnTo = useReturnToState()
  const order = useSyllabusOrder(courseId)
  const reducedMotion = useMediaQuery('(prefers-reduced-motion: reduce)')
  const sensors = useDndSensors(reducedMotion)
  const [deleting, setDeleting] = useState<Activity | null>(null)
  const [moving, setMoving] = useState<Activity | null>(null)
  const [spoken, setSpoken] = useState('')
  const focusAfterMove = useRef<string | null>(null)

  const saved = useMemo<Syllabus>(
    () => contents ?? sections.map(({ id }) => ({ id, items: [] })),
    [contents, sections],
  )
  const sectionById = useMemo(
    () => new Map(sections.map((section) => [section.id, section])),
    [sections],
  )

  const [dragged, setDragged] = useState<Dragged | null>(null)
  // The order while dragging, and after a drop until the query cache has it:
  // it does a moment later, and showing the old order meanwhile would flicker.
  const [draft, setDraft] = useState<{ readonly over: Syllabus; readonly shown: Syllabus } | null>(
    null,
  )
  const shown = draft !== null && (dragged !== null || draft.over === saved) ? draft.shown : saved
  // The same for the handlers, which may run again before the next render.
  const origin = useRef(shown)
  const current = useRef(shown)

  const isSection = (id: string): boolean => sectionById.has(id)

  const dropped = (syllabus: Syllabus, id: string, overId: string): Syllabus => {
    if (!isSection(id)) {
      return dropItemOver(syllabus, id, overId)
    }
    const target = indexOfItem(syllabus, overId)
    return target < 0 ? syllabus : reorderList(syllabus, indexOfItem(syllabus, id), target)
  }

  const describe = (syllabus: Syllabus, id: string): SpokenItem | null => {
    const section = sectionById.get(id)
    if (section !== undefined) {
      return {
        title: section.title,
        position: indexOfItem(syllabus, id) + 1,
        total: syllabus.length,
      }
    }
    const placement = findPlacement(syllabus, id)
    const items = syllabus.find((candidate) => candidate.id === placement?.containerId)?.items
    const activity = placement === null ? undefined : items?.[placement.index]
    if (placement === null || items === undefined || activity === undefined) {
      return null
    }
    return {
      title: activity.title,
      position: placement.index + 1,
      total: items.length,
      container: sectionById.get(placement.containerId)?.title,
    }
  }

  /** Shows and saves a new order. An order that did not change is not sent. */
  const save = (id: string, before: Syllabus, after: Syllabus): boolean => {
    const sectionIds = isSection(id) ? changedOrder(before, after) : null
    const placement = isSection(id) ? null : changedPlacement(before, after, id)
    if (sectionIds === null && placement === null) {
      setDraft(null)
      return false
    }
    setDraft({ over: saved, shown: after })
    if (sectionIds !== null) {
      order.reorderSections(sectionIds)
    }
    if (placement !== null) {
      order.moveActivity({
        activityId: id,
        sectionId: placement.containerId,
        position: placement.index,
      })
    }
    return true
  }

  // ---- dragging

  const onDragStart = ({ active }: DragStartEvent) => {
    const id = String(active.id)
    origin.current = shown
    current.current = shown
    setDraft({ over: saved, shown })
    setDragged({ kind: isSection(id) ? 'section' : 'activity', id })
    setSpoken('')
  }

  // Inside its own list the item is only previewed; into another it moves now,
  // so that both lists make and close the gap.
  const onDragOver = ({ active, over }: DragOverEvent) => {
    const id = String(active.id)
    if (over === null || isSection(id)) {
      return
    }
    const top = active.rect.current.translated?.top ?? 0
    const next = dropItemOver(current.current, id, String(over.id), top > over.rect.bottom)
    const target = findPlacement(next, id)?.containerId
    if (
      target === undefined ||
      target === findPlacement(current.current, id)?.containerId ||
      collapsedIds.has(target)
    ) {
      return
    }
    current.current = next
    setDraft({ over: saved, shown: next })
  }

  const onDragEnd = ({ active, over }: DragEndEvent) => {
    const id = String(active.id)
    current.current =
      over === null ? origin.current : dropped(current.current, id, String(over.id))
    setDragged(null)
    save(id, origin.current, current.current)
  }

  const onDragCancel = () => {
    current.current = origin.current
    setDragged(null)
    setDraft(null)
  }

  const accessibility = useDndAccessibility(
    (activeId: UniqueIdentifier, overId: UniqueIdentifier | null) => {
      const id = String(activeId)
      return describe(
        overId === null ? current.current : dropped(current.current, id, String(overId)),
        id,
      )
    },
  )

  // ---- moving from the menus

  const moveTo = (id: string, after: Syllabus) => {
    if (!save(id, shown, after)) {
      return
    }
    const item = describe(after, id)
    setSpoken(item === null ? '' : describeDrop(t, item))
  }

  const moveToSection = (activity: Activity, sectionId: string, place: 'start' | 'end') => {
    focusAfterMove.current = activity.id
    moveTo(
      activity.id,
      moveItemBetweenContainers(shown, activity.id, {
        containerId: sectionId,
        index: place === 'start' ? 0 : Infinity,
      }),
    )
  }

  // An activity moved to another section is drawn anew there, and the button
  // that had the focus is gone with the old one.
  useEffect(() => {
    const id = focusAfterMove.current
    if (id === null || moving !== null) {
      return
    }
    focusAfterMove.current = null
    const row = document.getElementById(`activity-${id}`)
    const sectionId = findPlacement(shown, id)?.containerId
    const fallback = document.getElementById(`section-${sectionId}`)
    const target =
      row?.querySelector<HTMLElement>('[data-drag-handle]') ??
      fallback?.querySelector<HTMLElement>('button[aria-expanded]')
    target?.focus()
  }, [moving, shown])

  const activityActions = (section: SyllabusSection, activity: Activity, index: number) => (
    <div className="ms-auto flex items-center">
      <Link
        to={
          activity.kind === 'quiz'
            ? editQuizRoute(activity.course_id, activity.id)
            : editActivityRoute(activity)
        }
        state={returnTo}
        aria-label={
          activity.kind === 'text_media'
            ? t('activity.textMedia.editBlockAria', { title: activity.title })
            : t('activity.editAria', { title: activity.title })
        }
        className={buttonClassName('ghost', 'sm')}
      >
        <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
      </Link>
      <Button
        variant="ghost-danger"
        size="sm"
        aria-label={t('activity.deleteAria', { title: activity.title })}
        onClick={() => setDeleting(activity)}
      >
        <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
      </Button>
      <MoveMenu
        title={activity.title}
        isFirst={index === 0}
        isLast={index === section.items.length - 1}
        onMove={(offset) =>
          moveTo(
            activity.id,
            moveItemBetweenContainers(shown, activity.id, {
              containerId: section.id,
              index: index + offset,
            }),
          )
        }
        more={[
          {
            id: 'move',
            label: t('course.syllabus.moveTo'),
            icon: <CornerDownRight className="h-4 w-4" />,
            disabled: shown.length < 2,
            onSelect: () => setMoving(activity),
          },
        ]}
      />
    </div>
  )

  const sectionActions = (section: Section, index: number) => (
    <>
      <Link
        to={editSectionRoute(courseId, section.id)}
        state={returnTo}
        aria-label={t('categories.editAria', { name: section.title })}
        className={buttonClassName('ghost', 'sm')}
      >
        {t('common.edit')}
      </Link>
      <Button
        variant="ghost-danger"
        size="sm"
        aria-label={t('categories.deleteAria', { name: section.title })}
        onClick={() => onDeleteSection(section)}
      >
        {t('common.delete')}
      </Button>
      <MoveMenu
        title={section.title}
        isFirst={index === 0}
        isLast={index === shown.length - 1}
        onMove={(offset) => moveTo(section.id, reorderList(shown, index, index + offset))}
      />
    </>
  )

  const draggedSection = dragged === null ? undefined : sectionById.get(dragged.id)
  const draggedActivity =
    dragged?.kind === 'activity'
      ? shown.flatMap(({ items }) => items).find(({ id }) => id === dragged.id)
      : undefined

  return (
    <div className="space-y-4">
      {order.failure !== null && (
        <FailureNotice failure={order.failure} onDismiss={order.dismissFailure} />
      )}
      <p role="status" className="sr-only">
        {spoken}
      </p>

      <DndContext
        sensors={sensors}
        collisionDetection={pointerOrNearestEdge}
        measuring={MEASURING}
        accessibility={accessibility}
        onDragStart={onDragStart}
        onDragOver={onDragOver}
        onDragEnd={onDragEnd}
        onDragCancel={onDragCancel}
      >
        <SortableContext
          id="syllabus"
          items={shown.map(({ id }) => id)}
          strategy={verticalListSortingStrategy}
        >
          <ol className="space-y-4">
            {shown.map((entry, index) => {
              const section = sectionById.get(entry.id)
              if (section === undefined) {
                return null
              }
              const expanded = !collapsedIds.has(section.id)
              return (
                <SortableSection
                  key={section.id}
                  section={section}
                  index={index}
                  activityCount={contents === undefined ? undefined : entry.items.length}
                  expanded={expanded}
                  onToggle={() => onToggleSection(section.id)}
                  dragged={dragged}
                  canArrange={canEditSections}
                  actions={canEditSections ? sectionActions(section, index) : undefined}
                  takesDrops={canManageActivities && (!expanded || entry.items.length === 0)}
                  renderBody={(emptyZone) =>
                    contents === undefined ? null : (
                      <div className="border-t border-border px-5 py-3 sm:ps-14">
                        {canManageActivities ? (
                          <EditableActivities
                            courseId={courseId}
                            section={section}
                            activities={entry.items}
                            dragged={dragged}
                            completion={completion}
                            renderActions={(activity, at) => activityActions(entry, activity, at)}
                            emptyZone={emptyZone}
                            onAdd={() => onAddActivity(section)}
                          />
                        ) : (
                          <SectionActivities
                            courseId={courseId}
                            sectionTitle={section.title}
                            activities={entry.items}
                            completion={completion}
                          />
                        )}
                      </div>
                    )
                  }
                />
              )
            })}
          </ol>
        </SortableContext>

        {createPortal(
          <DragOverlay dropAnimation={reducedMotion ? null : DROP_ANIMATION}>
            {draggedSection !== undefined ? (
              <DragPreview title={draggedSection.title} />
            ) : draggedActivity !== undefined ? (
              <DragPreview
                title={draggedActivity.title}
                icon={<ActivityKindIcon activity={draggedActivity} size="sm" />}
              />
            ) : null}
          </DragOverlay>,
          document.body,
        )}
      </DndContext>

      {deleting !== null && (
        <DeleteActivityDialog activity={deleting} onClose={() => setDeleting(null)} />
      )}
      {moving !== null && (
        <MoveActivityDialog
          activity={moving}
          sections={sections}
          onMove={(sectionId, place) => moveToSection(moving, sectionId, place)}
          onClose={() => setMoving(null)}
        />
      )}
    </div>
  )
}
