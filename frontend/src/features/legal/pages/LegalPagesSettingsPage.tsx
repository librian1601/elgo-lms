import { ExternalLink } from 'lucide-react'
import { useState } from 'react'
import type { FormEvent } from 'react'
import { RichTextEditor } from '../../../components/editor/RichTextEditor.tsx'
import { UnsavedChangesDialog } from '../../../components/layout/UnsavedChangesDialog.tsx'
import { useUnsavedChangesGuard } from '../../../components/layout/useUnsavedChangesGuard.ts'
import { Button, buttonClassName, cn, Dialog, Input } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { SettingsFormFooter } from '../../admin/settings/SettingsFormFooter.tsx'
import {
  SettingsNotice,
  SettingsPage,
  SettingsPending,
} from '../../admin/settings/SettingsPage.tsx'
import type { SettingsNoticeState } from '../../admin/settings/SettingsPage.tsx'
import { NO_FIELD_ERRORS, revealFormError, toFormError } from '../../courses/utils/format.ts'
import { useAdminLegalPagesQuery, useUpdateLegalPageMutation } from '../hooks.ts'
import {
  isLegalDraftDirty,
  legalDraftOf,
  toUpdateLegalRequest,
  validateLegalDraft,
} from '../legalLogic.ts'
import type { LegalPageDraft } from '../legalLogic.ts'
import { PRIVACY_ROUTE, TERMS_ROUTE } from '../routes.ts'
import type { LegalPage, LegalPageSlug } from '../types.ts'

const FORM_ID = 'admin-legal-page-form'

type EditorLocale = 'id' | 'en'

interface LegalDocumentEditorProps {
  readonly page: LegalPage
  readonly onSaved: () => void
  readonly onDirtyChange: (dirty: boolean) => void
}

function LegalDocumentEditor({ page, onSaved, onDirtyChange }: LegalDocumentEditorProps) {
  const { t, locale } = useI18n()
  const update = useUpdateLegalPageMutation()
  const initial = legalDraftOf(page)

  const [draft, setDraft] = useState<LegalPageDraft>(initial)
  const [lang, setLang] = useState<EditorLocale>('id')
  const [notice, setNotice] = useState<SettingsNoticeState | null>(null)
  const [fieldErrors, setFieldErrors] = useState<Readonly<Record<string, string>>>(NO_FIELD_ERRORS)

  const dirty = isLegalDraftDirty(draft, initial)
  const guard = useUnsavedChangesGuard(dirty)

  const patchDraft = (changes: Partial<LegalPageDraft>): void => {
    setDraft((current) => {
      const next = { ...current, ...changes }
      onDirtyChange(isLegalDraftDirty(next, initial))
      return next
    })
    setNotice(null)
  }

  const handleCancel = (): void => {
    setDraft(initial)
    onDirtyChange(false)
    setFieldErrors(NO_FIELD_ERRORS)
    setNotice(null)
  }

  const handleSubmit = async (event: FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault()
    setNotice(null)
    const problems = validateLegalDraft(draft)
    const mapped = Object.fromEntries(
      Object.entries(problems).map(([field, key]) => [field, t(key)]),
    )
    setFieldErrors(mapped)
    if (Object.keys(mapped).length > 0) {
      if (
        (mapped['title_id'] !== undefined || mapped['content_html_id'] !== undefined) &&
        mapped['title_en'] === undefined &&
        mapped['content_html_en'] === undefined
      ) {
        setLang('id')
      } else if (
        (mapped['title_en'] !== undefined || mapped['content_html_en'] !== undefined) &&
        mapped['title_id'] === undefined &&
        mapped['content_html_id'] === undefined
      ) {
        setLang('en')
      }
      setNotice({ tone: 'danger', message: t('admin.legal.validationError') })
      revealFormError(FORM_ID)
      return
    }

    try {
      const saved = await update.mutateAsync({
        slug: page.slug,
        body: toUpdateLegalRequest(draft),
      })
      const savedDraft = legalDraftOf(saved)
      setDraft(savedDraft)
      onDirtyChange(false)
      setFieldErrors(NO_FIELD_ERRORS)
      setNotice({ tone: 'success' })
      onSaved()
    } catch (cause: unknown) {
      const parsed = toFormError(cause, {}, {}, locale)
      setFieldErrors(parsed.fields)
      setNotice({ tone: 'danger', message: parsed.message })
      revealFormError(FORM_ID)
    }
  }

  const publicHref = page.slug === 'privacy' ? PRIVACY_ROUTE : TERMS_ROUTE
  const idHasError =
    fieldErrors['title_id'] !== undefined || fieldErrors['content_html_id'] !== undefined
  const enHasError =
    fieldErrors['title_en'] !== undefined || fieldErrors['content_html_en'] !== undefined

  return (
    <>
      <SettingsNotice notice={notice} savedText={t('admin.legal.saved')} />

      <form
        id={FORM_ID}
        onSubmit={(event) => {
          void handleSubmit(event)
        }}
        noValidate
        className="space-y-6 rounded-md border border-border bg-surface p-6 shadow-card"
      >
        {/* Language switcher & public preview link */}
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border pb-4">
          <div
            role="tablist"
            aria-label={t('admin.legal.languageTabsAria')}
            className="inline-flex rounded-sm border border-border bg-bg p-0.5"
          >
            {(
              [
                { code: 'id' as const, label: t('admin.legal.langId'), hasError: idHasError },
                { code: 'en' as const, label: t('admin.legal.langEn'), hasError: enHasError },
              ] as const
            ).map((item) => {
              const selected = lang === item.code
              return (
                <button
                  key={item.code}
                  type="button"
                  role="tab"
                  aria-selected={selected}
                  onClick={() => setLang(item.code)}
                  className={cn(
                    'cursor-pointer rounded-sm px-3 py-1.5 text-xs font-medium transition-colors',
                    'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                    selected
                      ? 'bg-primary text-primary-foreground'
                      : 'text-text-muted hover:text-foreground',
                  )}
                >
                  <span>{item.label}</span>
                  {item.hasError && (
                    <span
                      aria-hidden="true"
                      className="ms-1.5 inline-block h-1.5 w-1.5 rounded-full bg-danger align-middle"
                    />
                  )}
                </button>
              )
            })}
          </div>

          <a
            href={publicHref}
            target="_blank"
            rel="noopener noreferrer"
            className={buttonClassName('secondary', 'sm')}
          >
            <span>{t('admin.legal.openPublicPage')}</span>
            <ExternalLink className="h-3.5 w-3.5" aria-hidden="true" />
          </a>
        </div>

        {lang === 'id' ? (
          <div key="editor-id" className="space-y-5">
            <Input
              label={t('admin.legal.titleIdLabel')}
              name="title_id"
              value={draft.titleId}
              onChange={(event) => patchDraft({ titleId: event.target.value })}
              error={fieldErrors['title_id']}
              maxLength={200}
              required
            />
            <RichTextEditor
              id="legal-content-id"
              label={t('admin.legal.contentIdLabel')}
              value={draft.contentHtmlId}
              onChange={(html) => patchDraft({ contentHtmlId: html })}
              placeholder={t('admin.legal.contentPlaceholder')}
              hint={t('admin.legal.sanitizeHint')}
              error={fieldErrors['content_html_id']}
            />
          </div>
        ) : (
          <div key="editor-en" className="space-y-5">
            <Input
              label={t('admin.legal.titleEnLabel')}
              name="title_en"
              value={draft.titleEn}
              onChange={(event) => patchDraft({ titleEn: event.target.value })}
              error={fieldErrors['title_en']}
              maxLength={200}
              required
            />
            <RichTextEditor
              id="legal-content-en"
              label={t('admin.legal.contentEnLabel')}
              value={draft.contentHtmlEn}
              onChange={(html) => patchDraft({ contentHtmlEn: html })}
              placeholder={t('admin.legal.contentPlaceholder')}
              hint={t('admin.legal.sanitizeHint')}
              error={fieldErrors['content_html_en']}
            />
          </div>
        )}

        <SettingsFormFooter
          isDirty={dirty}
          isSaving={update.isPending}
          updatedAt={page.updated_at}
          onCancel={handleCancel}
        />
      </form>

      <UnsavedChangesDialog
        open={guard.isConfirming}
        onStay={guard.stay}
        onDiscard={guard.discard}
      />
    </>
  )
}

/** Site Administration -> General -> Legal Pages (/admin/general/legal). */
export function LegalPagesSettingsPage() {
  const { t } = useI18n()
  const query = useAdminLegalPagesQuery()
  const [activeSlug, setActiveSlug] = useState<LegalPageSlug>('privacy')
  const [editorDirty, setEditorDirty] = useState(false)
  const [pendingSlug, setPendingSlug] = useState<LegalPageSlug | null>(null)

  const pages = query.data?.items ?? []
  const activePage = pages.find((item) => item.slug === activeSlug) ?? pages[0]

  const requestSwitchSlug = (next: LegalPageSlug): void => {
    if (next === activeSlug) {
      return
    }
    if (editorDirty) {
      setPendingSlug(next)
      return
    }
    setActiveSlug(next)
  }

  return (
    <SettingsPage title={t('admin.legal.title')} description={t('admin.legal.description')}>
      {activePage === undefined ? (
        <SettingsPending
          isError={query.isError}
          isFetching={query.isFetching}
          loadingText={t('admin.legal.loading')}
          errorText={t('admin.legal.loadError')}
          onRetry={() => void query.refetch()}
        />
      ) : (
        <div className="space-y-5">
          {/* Document tabs: Privacy Policy & Terms of Service */}
          <div
            role="tablist"
            aria-label={t('admin.legal.documentTabsAria')}
            className="inline-flex max-w-full flex-wrap rounded-sm border border-border bg-surface p-0.5"
          >
            {(
              [
                { slug: 'privacy' as const, label: t('legal.privacyLabel') },
                { slug: 'terms' as const, label: t('legal.termsLabel') },
              ] as const
            ).map((tab) => {
              const selected = activePage.slug === tab.slug
              return (
                <button
                  key={tab.slug}
                  type="button"
                  role="tab"
                  aria-selected={selected}
                  onClick={() => requestSwitchSlug(tab.slug)}
                  className={cn(
                    'cursor-pointer rounded-sm px-3.5 py-1.5 text-sm font-medium transition-colors',
                    'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                    selected
                      ? 'bg-primary text-primary-foreground'
                      : 'text-text-muted hover:text-foreground',
                  )}
                >
                  {tab.label}
                </button>
              )
            })}
          </div>

          <LegalDocumentEditor
            key={activePage.slug}
            page={activePage}
            onSaved={() => setEditorDirty(false)}
            onDirtyChange={setEditorDirty}
          />
        </div>
      )}

      <Dialog
        open={pendingSlug !== null}
        onClose={() => setPendingSlug(null)}
        title={t('formPage.unsaved.title')}
        size="sm"
        footer={
          <>
            <Button onClick={() => setPendingSlug(null)}>{t('formPage.unsaved.stay')}</Button>
            <Button
              variant="danger"
              onClick={() => {
                if (pendingSlug !== null) {
                  setActiveSlug(pendingSlug)
                  setEditorDirty(false)
                }
                setPendingSlug(null)
              }}
            >
              {t('formPage.unsaved.discard')}
            </Button>
          </>
        }
      >
        <p className="text-sm text-foreground">{t('formPage.unsaved.body')}</p>
      </Dialog>
    </SettingsPage>
  )
}
