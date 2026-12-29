import { FileText, ImagePlus, RotateCcw, Trash2 } from 'lucide-react'
import { useId, useMemo, useRef, useState } from 'react'
import { ApiError } from '../../../api/types.ts'
import { UnsavedChangesDialog } from '../../../components/layout/UnsavedChangesDialog.tsx'
import { useUnsavedChangesGuard } from '../../../components/layout/useUnsavedChangesGuard.ts'
import { Button, Checkbox, Input, Select } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { triggerBlobDownload } from '../../courses/utils/courseTransfer.ts'
import { NO_FIELD_ERRORS, focusFirstInvalid, toFormError } from '../../courses/utils/format.ts'
import { previewCertificatePdf } from '../api.ts'
import {
  useCertificateBackgroundQuery,
  useCertificateTemplateMutations,
  useCertificateTemplateQuery,
} from '../hooks/useCertificateQueries.ts'
import { BACKGROUND_FILE_ERROR_LABELS, TEMPLATE_ERROR_LABELS } from '../labels.ts'
import type {
  CertificateElement,
  CertificateElementKey,
  CertificateTemplate,
  CertificateTemplateInput,
} from '../types.ts'
import {
  BACKGROUND_ACCEPT,
  MAX_CODE_PREFIX_LENGTH,
  changeOrientation,
  checkBackgroundFile,
  cleanTemplateInput,
  createElement,
  elementIndexOfField,
  isSameTemplate,
  resetLayout,
  toTemplateInput,
  validateTemplate,
} from '../utils/certificateTemplate.ts'
import { TIMESTAMP_FORMAT } from '../utils/dates.ts'
import { SAMPLE_FINAL_PERCENT, bandOf, usesScale } from '../utils/transcript.ts'
import { CertificateCanvas } from './CertificateCanvas.tsx'
import { ElementInspector } from './ElementInspector.tsx'
import { TranscriptSettings } from './TranscriptSettings.tsx'

/** A code as it could look, for the hint below the prefix. */
const EXAMPLE_CODE_TAIL = '-2026-7KQ2MX9D'

type Activity = 'save' | 'preview' | 'upload'
type Confirmation = 'reset' | 'removeBackground'

export interface CertificateTemplateEditorProps {
  readonly courseId: string
  readonly courseTitle: string
  readonly completionEnabled: boolean
}

function EditorForm({
  template,
  courseId,
  courseTitle,
  completionEnabled,
}: CertificateTemplateEditorProps & { readonly template: CertificateTemplate }) {
  const { t, locale, formatDate } = useI18n()
  const [today] = useState(() => new Date())
  const formId = useId()
  const fileRef = useRef<HTMLInputElement>(null)
  const { save, uploadBackground, removeBackground } = useCertificateTemplateMutations(courseId)
  const background = useCertificateBackgroundQuery(courseId, template.background_version)

  const saved = useMemo(() => toTemplateInput(template), [template])
  // Null while nothing was edited, so the form follows what the server holds.
  const [draft, setDraft] = useState<CertificateTemplateInput | null>(null)
  const input = draft ?? saved
  const dirty = draft !== null && !isSameTemplate(draft, saved)
  const guard = useUnsavedChangesGuard(dirty)

  const [selectedId, setSelectedId] = useState<string | null>(null)
  const [activity, setActivity] = useState<Activity | null>(null)
  const [confirmation, setConfirmation] = useState<Confirmation | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [failure, setFailure] = useState<string | null>(null)
  const [serverFields, setServerFields] = useState(NO_FIELD_ERRORS)
  const [backgroundFailure, setBackgroundFailure] = useState<string | null>(null)

  const errors = useMemo(() => validateTemplate(input), [input])
  const errorOf = (field: string): string | undefined => {
    const key = errors[field]
    return key === undefined ? serverFields[field] : t(TEMPLATE_ERROR_LABELS[key])
  }
  const selectedIndex = input.elements.findIndex((element) => element.id === selectedId)

  const edit = (change: (current: CertificateTemplateInput) => CertificateTemplateInput): void => {
    setDraft((current) => change(current ?? saved))
    setNotice(null)
    setFailure(null)
    setServerFields(NO_FIELD_ERRORS)
  }
  const changeElement = (changed: CertificateElement): void =>
    edit((current) => ({
      ...current,
      elements: current.elements.map((element) => (element.id === changed.id ? changed : element)),
    }))
  const addElement = (key: CertificateElementKey): void => {
    const element = createElement(
      key,
      t('certificates.inspector.newText'),
      input.elements,
      input.orientation,
    )
    edit((current) => ({ ...current, elements: [...current.elements, element] }))
    setSelectedId(element.id)
  }
  const removeElement = (id: string): void => {
    edit((current) => ({
      ...current,
      elements: current.elements.filter((element) => element.id !== id),
    }))
    setSelectedId(null)
  }

  /** Brings the first problem into view: its element is selected, its field focused. */
  const reveal = (fields: readonly string[]): void => {
    const index = fields.map(elementIndexOfField).find((value) => value !== null)
    if (index !== undefined && index !== null) {
      setSelectedId(input.elements[index]?.id ?? null)
    }
    focusFirstInvalid(formId)
  }

  /** Runs an action that sends the draft, unless the draft has a known problem. */
  const send = async (
    kind: 'save' | 'preview',
    action: (request: CertificateTemplateInput) => Promise<void>,
  ): Promise<void> => {
    setNotice(null)
    setServerFields(NO_FIELD_ERRORS)
    const invalid = Object.keys(errors)
    if (invalid.length > 0) {
      setFailure(t('certificates.editor.invalid'))
      reveal(invalid)
      return
    }
    setFailure(null)
    setActivity(kind)
    try {
      await action(cleanTemplateInput(input))
    } catch (cause: unknown) {
      const error = toFormError(cause, {}, {}, locale)
      setFailure(error.message)
      setServerFields(error.fields)
      reveal(Object.keys(error.fields))
    } finally {
      setActivity(null)
    }
  }

  const saveTemplate = (): Promise<void> =>
    send('save', async (request) => {
      await save.mutateAsync(request)
      setDraft(null)
      setNotice(t('certificates.editor.saved'))
    })

  const previewPdf = (): Promise<void> =>
    send('preview', async (request) => {
      const file = await previewCertificatePdf(courseId, request)
      triggerBlobDownload(file.blob, file.filename ?? 'sample-preview.pdf')
    })

  const upload = async (file: File): Promise<void> => {
    setNotice(null)
    const problem = checkBackgroundFile(file)
    if (problem !== null) {
      setBackgroundFailure(t(BACKGROUND_FILE_ERROR_LABELS[problem]))
      return
    }
    setBackgroundFailure(null)
    setActivity('upload')
    try {
      await uploadBackground.mutateAsync(file)
      setNotice(t('certificates.editor.backgroundSaved'))
    } catch (cause: unknown) {
      setBackgroundFailure(
        cause instanceof ApiError && cause.status === 400
          ? t('certificates.editor.backgroundFile.invalid')
          : toFormError(
              cause,
              { 413: t('certificates.editor.backgroundFile.size') },
              {},
              locale,
            ).message,
      )
    } finally {
      setActivity(null)
    }
  }

  return (
    <form
      id={formId}
      noValidate
      onSubmit={(event) => {
        event.preventDefault()
        void saveTemplate()
      }}
      className="space-y-6"
    >
      {/* Within reach while the canvas is scrolled. */}
      <div className="z-20 flex flex-wrap items-center justify-between gap-3 border-b border-border bg-bg py-3 sm:sticky sm:top-16">
        <p role="status" className="text-sm text-text-muted">
          {dirty ? t('formPage.unsavedIndicator') : (notice ?? '')}
        </p>
        <div className="flex flex-wrap items-center gap-2">
          <Button
            loading={activity === 'preview'}
            disabled={activity !== null}
            onClick={() => void previewPdf()}
          >
            <FileText className="h-4 w-4" aria-hidden="true" />
            <span>
              {activity === 'preview'
                ? t('certificates.editor.previewing')
                : t('certificates.editor.preview')}
            </span>
          </Button>
          <Button
            type="submit"
            variant="primary"
            loading={activity === 'save'}
            disabled={activity !== null || (!dirty && template.is_configured)}
          >
            {activity === 'save'
              ? t('certificates.editor.saving')
              : t('certificates.editor.save')}
          </Button>
        </div>
      </div>

      {failure !== null && <ErrorNotice message={failure} />}

      <section className="space-y-5 rounded-md border border-border bg-surface p-5 shadow-card sm:p-6">
        <h2 className="font-display text-lg font-medium text-foreground">
          {t('certificates.editor.settingsTitle')}
        </h2>
        <div className="grid gap-x-8 gap-y-5 md:grid-cols-2">
          <div className="space-y-4">
            <Checkbox
              label={t('certificates.editor.enabledLabel')}
              hint={t('certificates.editor.enabledHint')}
              checked={input.is_enabled}
              onChange={(event) =>
                edit((current) => ({ ...current, is_enabled: event.target.checked }))
              }
            />
            <Checkbox
              label={t('certificates.editor.autoLabel')}
              hint={t('certificates.editor.autoHint')}
              checked={input.auto_issue_on_completion}
              disabled={!input.is_enabled}
              onChange={(event) =>
                edit((current) => ({ ...current, auto_issue_on_completion: event.target.checked }))
              }
            />
            {!completionEnabled && input.is_enabled && input.auto_issue_on_completion && (
              <p className="rounded-sm border border-warning bg-warning-soft px-3.5 py-2.5 text-sm text-warning-foreground">
                {t('certificates.editor.completionOff')}
              </p>
            )}
          </div>
          <div className="space-y-4">
            <Input
              label={t('certificates.editor.titleLabel')}
              hint={t('certificates.editor.titleHint')}
              error={errorOf('title')}
              value={input.title}
              onChange={(event) => edit((current) => ({ ...current, title: event.target.value }))}
            />
            <div className="grid items-start gap-4 sm:grid-cols-2">
              <Input
                label={t('certificates.editor.prefixLabel')}
                hint={t('certificates.editor.prefixHint', {
                  example: `${input.code_prefix.trim().toUpperCase()}${EXAMPLE_CODE_TAIL}`,
                })}
                error={errorOf('code_prefix')}
                mono
                autoComplete="off"
                spellCheck={false}
                maxLength={MAX_CODE_PREFIX_LENGTH}
                value={input.code_prefix}
                onChange={(event) =>
                  edit((current) => ({ ...current, code_prefix: event.target.value }))
                }
              />
              <Select
                label={t('certificates.editor.orientationLabel')}
                value={input.orientation}
                options={[
                  {
                    value: 'landscape',
                    label: t('certificates.editor.orientation.landscape'),
                  },
                  { value: 'portrait', label: t('certificates.editor.orientation.portrait') },
                ]}
                onChange={(event) => {
                  const orientation = event.target.value === 'portrait' ? 'portrait' : 'landscape'
                  edit((current) =>
                    changeOrientation(current, orientation, template.default_layouts),
                  )
                }}
              />
            </div>
          </div>
        </div>
      </section>

      <section className="space-y-4 rounded-md border border-border bg-surface p-5 shadow-card sm:p-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h2 className="font-display text-lg font-medium text-foreground">
            {t('certificates.editor.canvasTitle')}
          </h2>
          <div className="flex flex-wrap items-center gap-2">
            <input
              ref={fileRef}
              type="file"
              accept={BACKGROUND_ACCEPT}
              aria-hidden="true"
              tabIndex={-1}
              className="sr-only"
              onChange={(event) => {
                const file = event.target.files?.[0]
                // Cleared, so that choosing the same file again also counts as a change.
                event.target.value = ''
                if (file !== undefined) {
                  void upload(file)
                }
              }}
            />
            <Button
              size="sm"
              loading={activity === 'upload'}
              disabled={activity !== null}
              onClick={() => fileRef.current?.click()}
            >
              <ImagePlus className="h-3.5 w-3.5" aria-hidden="true" />
              <span>
                {activity === 'upload'
                  ? t('certificates.editor.uploadingBackground')
                  : template.has_background
                    ? t('certificates.editor.replaceBackground')
                    : t('certificates.editor.uploadBackground')}
              </span>
            </Button>
            {template.has_background && (
              <Button
                variant="ghost-danger"
                size="sm"
                disabled={activity !== null}
                onClick={() => setConfirmation('removeBackground')}
              >
                <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                <span>{t('certificates.editor.removeBackground')}</span>
              </Button>
            )}
            <Button variant="ghost" size="sm" onClick={() => setConfirmation('reset')}>
              <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{t('certificates.editor.reset')}</span>
            </Button>
          </div>
        </div>
        {backgroundFailure !== null && <ErrorNotice message={backgroundFailure} />}
        {background.isError && (
          <ErrorNotice
            message={t('certificates.editor.backgroundError')}
            onRetry={() => void background.refetch()}
          />
        )}
        <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_19rem]">
          <div className="space-y-3">
            <p className="text-sm text-text-muted">{t('certificates.editor.canvasHint')}</p>
            <CertificateCanvas
              orientation={input.orientation}
              elements={input.elements}
              selectedId={selectedId}
              sample={{
                courseTitle,
                date: formatDate(today, TIMESTAMP_FORMAT),
                band: bandOf(SAMPLE_FINAL_PERCENT, input.transcript_config.grade_scale),
              }}
              background={template.has_background ? background.data : undefined}
              showFrame={!template.has_background}
              onSelect={setSelectedId}
              onChange={changeElement}
            />
            <div className="space-y-1 text-xs text-text-muted">
              <p>{t('certificates.editor.canvasNote')}</p>
              <p>{t('certificates.editor.backgroundHint')}</p>
              <p>{t('certificates.editor.designNotice')}</p>
            </div>
          </div>
          <ElementInspector
            orientation={input.orientation}
            elements={input.elements}
            selectedId={selectedId}
            textError={
              selectedIndex < 0 ? undefined : errorOf(`elements[${selectedIndex}].static_text`)
            }
            onSelect={setSelectedId}
            onChange={changeElement}
            onAdd={addElement}
            onRemove={removeElement}
          />
        </div>
      </section>

      <TranscriptSettings
        config={input.transcript_config}
        defaultScale={template.default_grade_scale}
        scaleOnFirstPage={usesScale(input.elements)}
        errorOf={errorOf}
        onChange={(transcript_config) => edit((current) => ({ ...current, transcript_config }))}
      />

      {confirmation === 'reset' && (
        <ConfirmDialog
          title={t('certificates.editor.resetTitle')}
          confirmLabel={t('certificates.editor.reset')}
          pendingLabel={t('certificates.editor.reset')}
          tone="primary"
          onConfirm={() => {
            edit((current) => resetLayout(current, template.default_layouts))
            setSelectedId(null)
            return Promise.resolve()
          }}
          onClose={() => setConfirmation(null)}
        >
          <p>{t('certificates.editor.resetBody')}</p>
        </ConfirmDialog>
      )}
      {confirmation === 'removeBackground' && (
        <ConfirmDialog
          title={t('certificates.editor.backgroundRemoveTitle')}
          confirmLabel={t('certificates.editor.removeBackground')}
          pendingLabel={t('certificates.editor.backgroundRemoving')}
          onConfirm={async () => {
            await removeBackground.mutateAsync()
            setBackgroundFailure(null)
            setNotice(t('certificates.editor.backgroundRemoved'))
          }}
          onClose={() => setConfirmation(null)}
        >
          <p>{t('certificates.editor.backgroundRemoveBody')}</p>
        </ConfirmDialog>
      )}
      <UnsavedChangesDialog
        open={guard.isConfirming}
        onStay={guard.stay}
        onDiscard={guard.discard}
      />
    </form>
  )
}

/** Designs the certificate of a course: settings, page layout and background. */
export function CertificateTemplateEditor(props: CertificateTemplateEditorProps) {
  const { t, locale } = useI18n()
  const query = useCertificateTemplateQuery(props.courseId)

  if (query.data !== undefined) {
    return <EditorForm template={query.data} {...props} />
  }
  if (query.isError) {
    return (
      <ErrorNotice
        message={toFormError(query.error, {}, {}, locale).message}
        onRetry={() => void query.refetch()}
      />
    )
  }
  return (
    <p aria-live="polite" className="text-sm text-text-muted">
      {t('certificates.editor.loading')}
    </p>
  )
}
