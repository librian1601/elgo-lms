import { ChevronsDownUp, ChevronsUpDown } from 'lucide-react'
import { useMemo, useState } from 'react'
import { isSiteLocale } from '../../../api/types.ts'
import { RichTextEditor } from '../../../components/editor/RichTextEditor.tsx'
import { Button, Checkbox, Disclosure, Input, Select } from '../../../components/ui/index.ts'
import type { SelectOption } from '../../../components/ui/index.ts'
import { getLocaleDescriptor, useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import type {
  CourseForceLanguage,
  CourseFormat,
  CourseGroupMode,
  CourseHiddenSections,
  CourseLayout,
  CourseVisibility,
} from '../types.ts'
import type { CategoryNode } from '../utils/categoryTree.ts'
import {
  formatUploadLimit,
  SITE_MAX_UPLOAD_BYTES,
  UPLOAD_SIZE_PRESETS,
} from '../utils/courseDraft.ts'
import type { CourseFormDraft } from '../utils/courseDraft.ts'
import { getVisibilityLabel } from '../utils/format.ts'
import { CategoryCombobox } from './CategoryCombobox.tsx'
import { CourseDateTimeField } from './CourseDateTimeField.tsx'
import { CourseImageField } from './CourseImageField.tsx'
import { CourseTagsInput } from './CourseTagsInput.tsx'
import { FormSection } from './FormSection.tsx'

type CollapsibleKey =
  | 'format'
  | 'appearance'
  | 'files'
  | 'completion'
  | 'groups'
  | 'tags'
  | 'enrolment'

const COLLAPSIBLE_KEYS: readonly CollapsibleKey[] = [
  'format',
  'appearance',
  'files',
  'completion',
  'groups',
  'tags',
  'enrolment',
]

type OpenMap = Readonly<Record<CollapsibleKey, boolean>>

const ALL_CLOSED: OpenMap = {
  format: false,
  appearance: false,
  files: false,
  completion: false,
  groups: false,
  tags: false,
  enrolment: false,
}

const ALL_OPEN: OpenMap = {
  format: true,
  appearance: true,
  files: true,
  completion: true,
  groups: true,
  tags: true,
  enrolment: true,
}

function hasAnyError(errors: Readonly<Record<string, string>>, fields: readonly string[]): boolean {
  return fields.some((field) => errors[field] !== undefined)
}

function isCourseFormat(v: string): v is CourseFormat {
  return v === 'topics' || v === 'weekly' || v === 'single_activity'
}

function isHiddenSections(v: string): v is CourseHiddenSections {
  return v === 'collapsed' || v === 'invisible'
}

function isCourseLayout(v: string): v is CourseLayout {
  return v === 'all_sections' || v === 'one_section_per_page'
}

function isForceLanguage(v: string): v is CourseForceLanguage {
  return v === '' || isSiteLocale(v)
}

function isGroupMode(v: string): v is CourseGroupMode {
  return v === 'none' || v === 'separate' || v === 'visible'
}

function isCourseVisibility(v: string): v is CourseVisibility {
  return v === 'public' || v === 'private'
}

const ANNOUNCEMENTS_OPTIONS: readonly SelectOption[] = Array.from({ length: 11 }, (_, idx) => ({
  value: String(idx),
  label: String(idx),
}))

const VISIBILITIES: readonly CourseVisibility[] = ['public', 'private']

export interface CourseFormBodyProps {
  readonly mode: 'create' | 'edit'
  readonly courseId?: string
  readonly currentImageUrl?: string
  readonly isOpenCourse?: boolean
  readonly hasEnrollmentKey?: boolean
  readonly draft: CourseFormDraft
  readonly categories: readonly CategoryNode[]
  readonly errors: Readonly<Record<string, string>>
  readonly onChange: (patch: Partial<CourseFormDraft>) => void
}

/**
 * Full course authoring form body shared by /courses/new and /courses/:courseId/settings:
 * General + Description (open by default) followed by 6 collapsible sections (collapsed
 * by default) plus an Enrolment & catalog access collapsible section.
 */
export function CourseFormBody({
  mode,
  courseId,
  currentImageUrl,
  isOpenCourse = false,
  hasEnrollmentKey = false,
  draft,
  categories,
  errors,
  onChange,
}: CourseFormBodyProps) {
  const { t, locale, siteSettings } = useI18n()
  const [openMap, setOpenMap] = useState<OpenMap>(ALL_CLOSED)

  const localTimezone = useMemo(() => {
    try {
      return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'
    } catch {
      return 'UTC'
    }
  }, [])

  const allExpanded = COLLAPSIBLE_KEYS.every((key) => openMap[key])
  const toggleAll = () => setOpenMap(allExpanded ? ALL_CLOSED : ALL_OPEN)
  const setSectionOpen = (key: CollapsibleKey, next: boolean) =>
    setOpenMap((current) => ({ ...current, [key]: next }))

  const uploadOptions = useMemo<readonly SelectOption[]>(() => {
    const values = UPLOAD_SIZE_PRESETS.includes(draft.maxUploadBytes)
      ? UPLOAD_SIZE_PRESETS
      : [draft.maxUploadBytes, ...UPLOAD_SIZE_PRESETS].sort((a, b) => b - a)
    return values.map((bytes) => ({
      value: String(bytes),
      label:
        bytes === SITE_MAX_UPLOAD_BYTES
          ? t('course.form.uploadSiteLimit', { size: formatUploadLimit(bytes) })
          : formatUploadLimit(bytes),
    }))
  }, [draft.maxUploadBytes, t])

  const slotContext = useMemo(
    () => ({ mode, courseId: courseId ?? null }),
    [courseId, mode],
  )

  return (
    <>
      {/* 1. General (open by default) */}
      <FormSection title={t('course.form.sectionGeneral')}>
        <Input
          label={t('course.form.fullName')}
          name="title"
          value={draft.title}
          onChange={(event) => onChange({ title: event.target.value })}
          placeholder={t('course.field.titlePlaceholder')}
          error={errors['title']}
          maxLength={200}
          autoComplete="off"
          required
        />

        <div className="grid gap-4 sm:grid-cols-2">
          <Input
            label={t('course.form.shortName')}
            name="short_name"
            value={draft.shortName}
            onChange={(event) => onChange({ shortName: event.target.value })}
            placeholder={t('course.field.shortNamePlaceholder')}
            error={errors['short_name']}
            maxLength={100}
            autoComplete="off"
            required
          />
          <Input
            label={t('course.field.code')}
            name="code"
            value={draft.code}
            onChange={(event) => onChange({ code: event.target.value })}
            placeholder={t('course.field.codePlaceholder')}
            hint={t('course.form.codeHint')}
            error={errors['code']}
            maxLength={50}
            autoComplete="off"
            spellCheck={false}
            mono
            required
          />
        </div>

        <CategoryCombobox
          label={t('course.field.category')}
          value={draft.categoryId}
          categories={categories}
          onChange={(categoryId) => onChange({ categoryId })}
          error={errors['category_id']}
          required
        />

        <div className="grid gap-4 sm:grid-cols-2">
          <Select
            label={t('course.form.courseVisibility')}
            name="visible"
            value={draft.visible ? 'show' : 'hide'}
            onChange={(event) => onChange({ visible: event.target.value === 'show' })}
            options={[
              { value: 'show', label: t('course.form.visibilityShow') },
              { value: 'hide', label: t('course.form.visibilityHide') },
            ]}
            hint={t('course.form.courseVisibilityHint')}
            error={errors['visible']}
          />
          <Input
            label={t('course.form.idNumber')}
            name="id_number"
            value={draft.idNumber}
            onChange={(event) => onChange({ idNumber: event.target.value })}
            placeholder={t('course.form.idNumberPlaceholder')}
            hint={t('course.form.idNumberHint')}
            error={errors['id_number']}
            maxLength={100}
            autoComplete="off"
            spellCheck={false}
            mono
          />
        </div>

        <div className="grid gap-5 pt-1 sm:grid-cols-2">
          <CourseDateTimeField
            label={t('course.form.startDate')}
            name="start_date"
            value={draft.startDate}
            onChange={(startDate) => onChange({ startDate })}
            hint={t('course.form.dateTimezoneHint', { tz: localTimezone })}
            error={errors['start_date']}
          />
          <CourseDateTimeField
            label={t('course.form.endDate')}
            name="end_date"
            value={draft.endDate}
            onChange={(endDate) => onChange({ endDate })}
            enableable={{
              checked: draft.endDateEnabled,
              onChange: (endDateEnabled) => onChange({ endDateEnabled }),
              label: t('course.form.endDateEnable'),
            }}
            hint={t('course.form.endDateHint')}
            error={errors['end_date']}
          />
        </div>
      </FormSection>

      {/* 2. Description (open by default) */}
      <FormSection title={t('course.form.sectionDescription')} divided>
        <RichTextEditor
          label={t('course.field.summary')}
          value={draft.summary}
          onChange={(summary) => onChange({ summary })}
          placeholder={t('course.form.summaryPlaceholder')}
          error={errors['summary']}
        />

        <CourseImageField
          seed={`${courseId ?? 'new'}:${draft.categoryId}:${draft.code}`}
          code={draft.code}
          courseName={draft.title}
          currentImageUrl={currentImageUrl}
          isOpenCourse={isOpenCourse}
          imageFile={draft.imageFile}
          deleteImage={draft.deleteImage}
          onChange={(patch) => onChange(patch)}
          error={errors['file']}
        />
      </FormSection>

      {/* Expand all / Collapse all bar */}
      <div className="flex items-center justify-end border-t border-border pt-4">
        <Button variant="ghost" size="sm" onClick={toggleAll}>
          {allExpanded ? (
            <ChevronsDownUp className="h-3.5 w-3.5" aria-hidden="true" />
          ) : (
            <ChevronsUpDown className="h-3.5 w-3.5" aria-hidden="true" />
          )}
          <span>{allExpanded ? t('course.form.collapseAll') : t('course.form.expandAll')}</span>
        </Button>
      </div>

      {/* Collapsible 1: Course format */}
      <Disclosure
        title={t('course.form.sectionFormat')}
        open={openMap.format}
        onOpenChange={(next) => setSectionOpen('format', next)}
        forceOpen={hasAnyError(errors, ['course_format', 'hidden_sections', 'course_layout'])}
        divided
      >
        <div className="grid gap-4 sm:grid-cols-3">
          <Select
            label={t('course.form.formatLabel')}
            name="course_format"
            value={draft.courseFormat}
            onChange={(event) => {
              if (isCourseFormat(event.target.value)) {
                onChange({ courseFormat: event.target.value })
              }
            }}
            options={[
              { value: 'topics', label: t('course.form.formatTopics') },
              { value: 'weekly', label: t('course.form.formatWeekly') },
              { value: 'single_activity', label: t('course.form.formatSingleActivity') },
            ]}
            error={errors['course_format']}
          />
          <Select
            label={t('course.form.hiddenSectionsLabel')}
            name="hidden_sections"
            value={draft.hiddenSections}
            onChange={(event) => {
              if (isHiddenSections(event.target.value)) {
                onChange({ hiddenSections: event.target.value })
              }
            }}
            options={[
              { value: 'collapsed', label: t('course.form.hiddenSectionsCollapsed') },
              { value: 'invisible', label: t('course.form.hiddenSectionsInvisible') },
            ]}
            error={errors['hidden_sections']}
          />
          <Select
            label={t('course.form.courseLayoutLabel')}
            name="course_layout"
            value={draft.courseLayout}
            onChange={(event) => {
              if (isCourseLayout(event.target.value)) {
                onChange({ courseLayout: event.target.value })
              }
            }}
            options={[
              { value: 'all_sections', label: t('course.form.layoutAllSections') },
              { value: 'one_section_per_page', label: t('course.form.layoutOnePerPage') },
            ]}
            error={errors['course_layout']}
          />
        </div>
      </Disclosure>

      {/* Collapsible 2: Appearance */}
      <Disclosure
        title={t('course.form.sectionAppearance')}
        open={openMap.appearance}
        onOpenChange={(next) => setSectionOpen('appearance', next)}
        forceOpen={hasAnyError(errors, [
          'force_language',
          'announcements_count',
          'show_grades',
          'show_activity_dates',
        ])}
        divided
      >
        <div className="grid gap-4 sm:grid-cols-2">
          <Select
            label={t('course.form.forceLanguageLabel')}
            name="force_language"
            value={draft.forceLanguage}
            onChange={(event) => {
              if (isForceLanguage(event.target.value)) {
                onChange({ forceLanguage: event.target.value })
              }
            }}
            options={[
              { value: '', label: t('course.form.forceLanguageNone') },
              ...siteSettings.supported_locales.map((item) => ({
                value: item.code,
                label: `${item.native_name} (${item.code})`,
              })),
              ...(draft.forceLanguage !== '' &&
              !siteSettings.supported_locales.some((item) => item.code === draft.forceLanguage)
                ? [
                    {
                      value: draft.forceLanguage,
                      label: `${getLocaleDescriptor(draft.forceLanguage, siteSettings).nativeName} (${draft.forceLanguage})`,
                    },
                  ]
                : []),
            ]}
            hint={t('course.form.forceLanguageHint')}
            error={errors['force_language']}
          />
          <Select
            label={t('course.form.announcementsCountLabel')}
            name="announcements_count"
            value={String(draft.announcementsCount)}
            onChange={(event) => onChange({ announcementsCount: Number(event.target.value) })}
            options={ANNOUNCEMENTS_OPTIONS}
            hint={t('course.form.announcementsCountHint')}
            error={errors['announcements_count']}
          />
        </div>

        <div className="space-y-3">
          <Checkbox
            label={t('course.form.showGradesLabel')}
            hint={t('course.form.showGradesHint')}
            checked={draft.showGrades}
            onChange={(event) => onChange({ showGrades: event.target.checked })}
          />
          <Checkbox
            label={t('course.form.showActivityDatesLabel')}
            hint={t('course.form.showActivityDatesHint')}
            checked={draft.showActivityDates}
            onChange={(event) => onChange({ showActivityDates: event.target.checked })}
          />
        </div>
      </Disclosure>

      {/* Collapsible 3: Files and uploads */}
      <Disclosure
        title={t('course.form.sectionFiles')}
        open={openMap.files}
        onOpenChange={(next) => setSectionOpen('files', next)}
        forceOpen={errors['max_upload_bytes'] !== undefined}
        divided
      >
        <div className="sm:max-w-xs">
          <Select
            label={t('course.form.maxUploadLabel')}
            name="max_upload_bytes"
            value={String(draft.maxUploadBytes)}
            onChange={(event) => onChange({ maxUploadBytes: Number(event.target.value) })}
            options={uploadOptions}
            hint={t('course.form.maxUploadHint')}
            error={errors['max_upload_bytes']}
          />
        </div>
      </Disclosure>

      {/* Collapsible 4: Completion tracking */}
      <Disclosure
        title={t('course.form.sectionCompletion')}
        open={openMap.completion}
        onOpenChange={(next) => setSectionOpen('completion', next)}
        forceOpen={hasAnyError(errors, ['completion_enabled', 'show_completion_conditions'])}
        divided
      >
        <div className="space-y-3">
          <Checkbox
            label={t('course.form.completionEnabledLabel')}
            hint={t('course.form.completionEnabledHint')}
            checked={draft.completionEnabled}
            onChange={(event) => onChange({ completionEnabled: event.target.checked })}
          />
          <Checkbox
            label={t('course.form.showCompletionConditionsLabel')}
            hint={t('course.form.showCompletionConditionsHint')}
            checked={draft.showCompletionConditions}
            disabled={!draft.completionEnabled}
            onChange={(event) => onChange({ showCompletionConditions: event.target.checked })}
          />
        </div>
      </Disclosure>

      {/* Collapsible 5: Groups */}
      <Disclosure
        title={t('course.form.sectionGroups')}
        description={t('course.form.sectionGroupsNote')}
        open={openMap.groups}
        onOpenChange={(next) => setSectionOpen('groups', next)}
        forceOpen={hasAnyError(errors, ['group_mode', 'force_group_mode'])}
        divided
      >
        <div className="sm:max-w-xs">
          <Select
            label={t('course.form.groupModeLabel')}
            name="group_mode"
            value={draft.groupMode}
            onChange={(event) => {
              if (isGroupMode(event.target.value)) {
                onChange({ groupMode: event.target.value })
              }
            }}
            options={[
              { value: 'none', label: t('course.form.groupModeNone') },
              { value: 'separate', label: t('course.form.groupModeSeparate') },
              { value: 'visible', label: t('course.form.groupModeVisible') },
            ]}
            error={errors['group_mode']}
          />
        </div>
        <Checkbox
          label={t('course.form.forceGroupModeLabel')}
          hint={t('course.form.forceGroupModeHint')}
          checked={draft.forceGroupMode}
          onChange={(event) => onChange({ forceGroupMode: event.target.checked })}
        />
      </Disclosure>

      {/* Collapsible 6: Tags */}
      <Disclosure
        title={t('course.form.sectionTags')}
        open={openMap.tags}
        onOpenChange={(next) => setSectionOpen('tags', next)}
        forceOpen={errors['tags'] !== undefined}
        divided
      >
        <CourseTagsInput
          label={t('course.form.tagsLabel')}
          value={draft.tags}
          onChange={(tags) => onChange({ tags })}
          error={errors['tags']}
        />
      </Disclosure>

      {/* Existing Enrolment & catalog access controls (collapsed by default) */}
      <Disclosure
        title={t('course.form.enrolHeading')}
        open={openMap.enrolment}
        onOpenChange={(next) => setSectionOpen('enrolment', next)}
        forceOpen={hasAnyError(errors, ['visibility', 'max_students', 'enrollment_key'])}
        divided
      >
        <div className="grid gap-4 sm:grid-cols-2">
          <Select
            label={t('course.field.visibility')}
            name="visibility"
            value={draft.visibility}
            onChange={(event) => {
              if (isCourseVisibility(event.target.value)) {
                onChange({ visibility: event.target.value })
              }
            }}
            options={VISIBILITIES.map((value) => ({
              value,
              label: getVisibilityLabel(value, locale),
            }))}
            error={errors['visibility']}
          />
          <Input
            label={t('course.field.maxStudents')}
            name="max_students"
            inputMode="numeric"
            value={draft.maxStudents}
            onChange={(event) => onChange({ maxStudents: event.target.value })}
            hint={t('course.field.maxStudentsHint')}
            error={errors['max_students']}
            autoComplete="off"
          />
        </div>

        <Checkbox
          label={t('course.field.selfEnrol')}
          hint={t('course.field.selfEnrolHint')}
          checked={draft.selfEnrolEnabled}
          onChange={(event) => onChange({ selfEnrolEnabled: event.target.checked })}
        />

        {(draft.selfEnrolEnabled || mode === 'edit') && (
          <Input
            label={
              mode === 'edit' && hasEnrollmentKey
                ? t('course.field.enrolKeyEdit')
                : t('course.field.enrolKey')
            }
            name="enrollment_key"
            value={draft.enrollmentKey}
            onChange={(event) => onChange({ enrollmentKey: event.target.value })}
            placeholder={t('course.field.enrolKeyPlaceholder')}
            hint={
              mode === 'edit'
                ? hasEnrollmentKey
                  ? t('course.field.enrolKeyHintHasKey')
                  : t('course.field.enrolKeyHintNew')
                : undefined
            }
            error={errors['enrollment_key']}
            disabled={draft.removeEnrollmentKey}
            maxLength={128}
            autoComplete="off"
            spellCheck={false}
          />
        )}

        {mode === 'edit' && hasEnrollmentKey && (
          <Checkbox
            label={t('course.field.clearEnrolKey')}
            checked={draft.removeEnrollmentKey}
            onChange={(event) => onChange({ removeEnrollmentKey: event.target.checked })}
          />
        )}
      </Disclosure>

      <ExtensionSlot name="course.form.sections" context={slotContext} />
    </>
  )
}
