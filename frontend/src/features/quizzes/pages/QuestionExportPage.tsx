import { CheckCircle2, Download, Info } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Navigate, useParams, useSearchParams } from 'react-router'
import { useFormPageNavigation } from '../../../components/layout/formPageNavigation.ts'
import { FormPageLayout } from '../../../components/layout/FormPageLayout.tsx'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Button, Checkbox, RadioGroup, Select } from '../../../components/ui/index.ts'
import type { RadioOption } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useTeachingCourse } from '../../activities/hooks/useActivityFormAccess.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { FormSection } from '../../courses/components/FormSection.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { courseCrumb, courseRoute } from '../../courses/utils/routes.ts'
import { saveFile } from '../../gradebook/utils/format.ts'
import { exportQuestions } from '../api.ts'
import { useQuestionCategoriesQuery } from '../hooks/useQuizQueries.ts'
import type { QuestionCategory, QuestionExportFormat } from '../types.ts'
import {
  flattenQuestionCategories,
  questionCategorySelectOptions,
} from '../utils/questionCategories.ts'
import { fallbackExportFilename, QUESTION_EXPORT_FORMATS } from '../utils/questionImport.ts'
import { QUESTIONS_TAB } from '../utils/routes.ts'

interface ExportBodyProps {
  readonly courseId: string
  readonly categories: readonly QuestionCategory[]
  readonly initialCategoryId: string
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function QuestionExportBody({
  courseId,
  categories,
  initialCategoryId,
  breadcrumbs,
}: ExportBodyProps) {
  const { t, locale } = useI18n()
  const bankUrl = courseRoute(courseId, QUESTIONS_TAB)
  const navigation = useFormPageNavigation(bankUrl)

  const [format, setFormat] = useState<QuestionExportFormat>('elgo_xml')
  const [categoryId, setCategoryId] = useState(initialCategoryId)
  const [includeSubcategories, setIncludeSubcategories] = useState(true)
  const [includeAnswers, setIncludeAnswers] = useState(false)
  const [downloading, setDownloading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [downloadedName, setDownloadedName] = useState<string | null>(null)

  const categoryOptions = useMemo(() => {
    const nodes = flattenQuestionCategories(categories)
    return [
      { value: '', label: t('quiz.export.allCategories') },
      ...questionCategorySelectOptions(nodes, { showCounts: true }),
    ]
  }, [categories, t])

  const formatOptions: readonly RadioOption<QuestionExportFormat>[] = QUESTION_EXPORT_FORMATS.map(
    (value) => ({
      value,
      label: t(`quiz.export.format.${value}.label`),
      hint: t(`quiz.export.format.${value}.hint`),
    }),
  )

  const handleDownload = async () => {
    setError(null)
    setDownloadedName(null)
    setDownloading(true)
    try {
      const file = await exportQuestions(courseId, {
        format,
        ...(categoryId !== '' ? { category_id: categoryId } : {}),
        ...(categoryId !== '' && includeSubcategories ? { include_subcategories: true } : {}),
        ...(format === 'xhtml' && includeAnswers ? { include_answers: true } : {}),
      })
      const filename = file.filename ?? fallbackExportFilename(format, includeAnswers)
      saveFile(file.blob, filename)
      setDownloadedName(filename)
    } catch (cause) {
      setError(
        toFormError(cause, { 403: t('quiz.export.forbidden') }, undefined, locale).message,
      )
    } finally {
      setDownloading(false)
    }
  }

  return (
    <FormPageLayout
      title={t('quiz.export.title')}
      description={t('quiz.export.desc')}
      breadcrumbs={breadcrumbs}
      backTo={navigation.backTo}
      backLabel={t('quiz.import.backToBank')}
      onLeave={navigation.leave}
      width="default"
      doneLabel={t('quiz.import.backToBank')}
    >
      <div className="space-y-6">
        {error !== null && <ErrorNotice message={error} />}
        {downloadedName !== null && (
          <div
            role="status"
            className="flex items-center gap-2.5 rounded-sm border border-success/40 bg-success/10 px-4 py-3 text-sm text-success-foreground"
          >
            <CheckCircle2 className="h-4 w-4 shrink-0" aria-hidden="true" />
            <span>{t('quiz.export.downloadedNotice', { filename: downloadedName })}</span>
          </div>
        )}

        <FormSection title={t('quiz.export.sectionFormat')}>
          <RadioGroup
            legend={t('quiz.export.formatLegend')}
            name="export-format"
            value={format}
            options={formatOptions}
            onChange={(value) => {
              setFormat(value)
              setDownloadedName(null)
            }}
          />

          {format === 'aiken' && (
            <div className="flex items-start gap-2.5 border-s-2 border-primary bg-surface-muted px-3.5 py-2.5 text-xs text-foreground">
              <Info className="mt-0.5 h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
              <p>{t('quiz.export.aikenNote')}</p>
            </div>
          )}

          {format === 'xhtml' && (
            <Checkbox
              label={t('quiz.export.includeAnswersLabel')}
              hint={t('quiz.export.includeAnswersHint')}
              checked={includeAnswers}
              onChange={(event) => {
                setIncludeAnswers(event.target.checked)
                setDownloadedName(null)
              }}
            />
          )}

          <Select
            label={t('quiz.export.categoryLabel')}
            name="export-category"
            value={categoryId}
            options={categoryOptions}
            onChange={(event) => {
              setCategoryId(event.target.value)
              setDownloadedName(null)
            }}
            className="sm:max-w-md"
          />

          {categoryId !== '' && (
            <Checkbox
              label={t('quiz.export.includeSubcategories')}
              checked={includeSubcategories}
              onChange={(event) => {
                setIncludeSubcategories(event.target.checked)
                setDownloadedName(null)
              }}
            />
          )}
        </FormSection>

        <div className="flex items-center justify-end border-t border-border pt-4">
          <Button
            variant="primary"
            loading={downloading}
            onClick={() => void handleDownload()}
          >
            <Download className="h-4 w-4" aria-hidden="true" />
            <span>
              {downloading ? t('quiz.export.downloading') : t('quiz.export.downloadAction')}
            </span>
          </Button>
        </div>
      </div>
    </FormPageLayout>
  )
}

/** Dedicated full-page multi-format question bank export: /courses/:courseId/questions/export. */
export function QuestionExportPage() {
  const { t } = useI18n()
  const { courseId = '' } = useParams<{ courseId: string }>()
  const [searchParams] = useSearchParams()
  const preselectedCategoryId = searchParams.get('category_id') ?? ''

  const access = useTeachingCourse(courseId, 'quiz:manage', t('quiz.export.forbidden'))
  const categoriesQuery = useQuestionCategoriesQuery(
    courseId,
    courseId !== '' && access.unavailable === undefined,
  )

  if (courseId === '') {
    return <Navigate to="/courses" replace />
  }

  const bank = courseRoute(courseId, QUESTIONS_TAB)
  const title = t('quiz.export.title')

  if (access.unavailable !== undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[{ label: title }]}
        fallbackPath={bank}
        width="default"
        {...access.unavailable}
      />
    )
  }

  const breadcrumbs: readonly FormPageCrumb[] = [
    courseCrumb(access.course),
    { label: t('quiz.bank.title'), to: bank },
    { label: title },
  ]

  if (categoriesQuery.isPending || categoriesQuery.isError) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={breadcrumbs}
        fallbackPath={bank}
        width="default"
        error={categoriesQuery.isError ? categoriesQuery.error : undefined}
        onRetry={() => void categoriesQuery.refetch()}
        loadingLabel={t('quiz.categories.loading')}
        forbidden={{ title: t('formPage.forbiddenTitle'), body: t('quiz.export.forbidden') }}
      />
    )
  }

  const categories = categoriesQuery.data.items
  const validInitial = categories.some((cat) => cat.id === preselectedCategoryId)
    ? preselectedCategoryId
    : ''

  return (
    <QuestionExportBody
      key={`export-${courseId}-${validInitial}`}
      courseId={courseId}
      categories={categories}
      initialCategoryId={validInitial}
      breadcrumbs={breadcrumbs}
    />
  )
}
