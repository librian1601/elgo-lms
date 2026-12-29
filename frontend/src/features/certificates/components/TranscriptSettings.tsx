import { Plus, RotateCcw, Trash2 } from 'lucide-react'
import { useId } from 'react'
import {
  Button,
  Checkbox,
  Input,
  RadioGroup,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { CertificateGradeBand, CertificateTranscriptConfig } from '../types.ts'
import {
  MAX_GRADE_BANDS,
  MAX_LETTER_LENGTH,
  MAX_PREDICATE_LENGTH,
  MAX_SCORE,
  MAX_TRANSCRIPT_TITLE_LENGTH,
  addBand,
  isSameScale,
  roundScore,
  uncoveredBelow,
} from '../utils/transcript.ts'
import { NumberField } from './NumberField.tsx'

type ErrorOf = (field: string) => string | undefined

interface GradeScaleEditorProps {
  readonly scale: readonly CertificateGradeBand[]
  readonly defaultScale: readonly CertificateGradeBand[]
  readonly errorOf: ErrorOf
  readonly onChange: (scale: CertificateGradeBand[]) => void
}

/** Rows keep their place while they are edited; saving puts them in order. */
function GradeScaleEditor({ scale, defaultScale, errorOf, onChange }: GradeScaleEditorProps) {
  const { t, formatNumber } = useI18n()
  const headingId = useId()
  const gap = uncoveredBelow(scale)
  const full = scale.length >= MAX_GRADE_BANDS

  const change = (index: number, changes: Partial<CertificateGradeBand>): void =>
    onChange(scale.map((band, at) => (at === index ? { ...band, ...changes } : band)))

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h3 id={headingId} className="text-sm font-semibold text-foreground">
          {t('certificates.transcript.scaleTitle')}
        </h3>
        <Button
          variant="ghost"
          size="sm"
          disabled={isSameScale(scale, defaultScale)}
          onClick={() => onChange([...defaultScale])}
        >
          <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
          <span>{t('certificates.transcript.resetScale')}</span>
        </Button>
      </div>
      <p className="text-xs text-text-muted">{t('certificates.transcript.scaleHint')}</p>
      <Table aria-labelledby={headingId}>
        <TableHead>
          <tr>
            <TableHeaderCell compact className="w-28 min-w-24">
              {t('certificates.transcript.colMinimum')}
            </TableHeaderCell>
            <TableHeaderCell compact className="w-28 min-w-22">
              {t('certificates.transcript.colLetter')}
            </TableHeaderCell>
            <TableHeaderCell compact>{t('certificates.transcript.colPredicate')}</TableHeaderCell>
            {/* Positioned, so the table's scroll area also clips the hidden label. */}
            <TableHeaderCell compact className="relative w-12">
              <span className="sr-only">{t('certificates.transcript.colActions')}</span>
            </TableHeaderCell>
          </tr>
        </TableHead>
        <TableBody>
          {scale.map((band, index) => {
            const row = index + 1
            const field = `transcript_config.grade_scale[${index}]`
            return (
              // Bands have no identity of their own besides their row.
              <TableRow key={index}>
                <TableCell compact className="align-top">
                  <NumberField
                    label={t('certificates.transcript.minimumAria', { row })}
                    labelHidden
                    value={band.min_score}
                    min={0}
                    max={MAX_SCORE}
                    step={1}
                    error={errorOf(`${field}.min_score`)}
                    onCommit={(value) => change(index, { min_score: roundScore(value) })}
                  />
                </TableCell>
                <TableCell compact className="align-top">
                  <Input
                    aria-label={t('certificates.transcript.letterAria', { row })}
                    autoComplete="off"
                    maxLength={MAX_LETTER_LENGTH}
                    value={band.letter}
                    error={errorOf(`${field}.letter`)}
                    onChange={(event) => change(index, { letter: event.target.value })}
                  />
                </TableCell>
                <TableCell compact className="min-w-40 align-top">
                  <Input
                    aria-label={t('certificates.transcript.predicateAria', { row })}
                    autoComplete="off"
                    maxLength={MAX_PREDICATE_LENGTH}
                    value={band.predicate}
                    error={errorOf(`${field}.predicate`)}
                    onChange={(event) => change(index, { predicate: event.target.value })}
                  />
                </TableCell>
                <TableCell compact className="align-top">
                  <Button
                    variant="ghost-danger"
                    size="sm"
                    aria-label={t('certificates.transcript.removeAria', { row })}
                    title={t('certificates.transcript.removeAria', { row })}
                    disabled={scale.length === 1}
                    onClick={() => onChange(scale.filter((_, at) => at !== index))}
                  >
                    <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                  </Button>
                </TableCell>
              </TableRow>
            )
          })}
        </TableBody>
      </Table>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <Button size="sm" disabled={full} onClick={() => onChange(addBand(scale))}>
          <Plus className="h-3.5 w-3.5" aria-hidden="true" />
          <span>{t('certificates.transcript.addBand')}</span>
        </Button>
        {full && (
          <p className="text-xs text-text-muted">
            {t('certificates.transcript.limit', { max: MAX_GRADE_BANDS })}
          </p>
        )}
      </div>
      {gap !== null && (
        <p className="rounded-sm border border-warning bg-warning-soft px-3.5 py-2.5 text-sm text-warning-foreground">
          {t('certificates.transcript.gap', { min: formatNumber(gap) })}
        </p>
      )}
    </div>
  )
}

export interface TranscriptSettingsProps {
  readonly config: CertificateTranscriptConfig
  readonly defaultScale: readonly CertificateGradeBand[]
  /** Whether the first page prints a letter or predicate, so the scale matters without page two. */
  readonly scaleOnFirstPage: boolean
  readonly errorOf: ErrorOf
  readonly onChange: (config: CertificateTranscriptConfig) => void
}

/** The optional second page of the certificate, and the scale behind letters and predicates. */
export function TranscriptSettings({
  config,
  defaultScale,
  scaleOnFirstPage,
  errorOf,
  onChange,
}: TranscriptSettingsProps) {
  const { t } = useI18n()
  const modeName = useId()
  // A problem in the scale must stay in sight, or it could not be corrected.
  const scaleInvalid = config.grade_scale.some((_, index) =>
    ['min_score', 'letter', 'predicate'].some(
      (name) => errorOf(`transcript_config.grade_scale[${index}].${name}`) !== undefined,
    ),
  )

  return (
    <section className="space-y-5 rounded-md border border-border bg-surface p-5 shadow-card sm:p-6">
      <h2 className="font-display text-lg font-medium text-foreground">
        {t('certificates.transcript.title')}
      </h2>
      <Checkbox
        label={t('certificates.transcript.enabledLabel')}
        hint={t('certificates.transcript.enabledHint')}
        checked={config.enabled}
        onChange={(event) => onChange({ ...config, enabled: event.target.checked })}
      />
      {config.enabled && (
        <div className="grid gap-x-8 gap-y-5 border-t border-border pt-5 md:grid-cols-2">
          <RadioGroup
            legend={t('certificates.transcript.modeLegend')}
            name={modeName}
            columns={1}
            value={config.mode}
            options={[
              {
                value: 'detailed',
                label: t('certificates.transcript.mode.detailed'),
                hint: t('certificates.transcript.mode.detailedHint'),
              },
              {
                value: 'summary',
                label: t('certificates.transcript.mode.summary'),
                hint: t('certificates.transcript.mode.summaryHint'),
              },
            ]}
            onChange={(mode) => onChange({ ...config, mode })}
          />
          <div className="space-y-4">
            <Input
              label={t('certificates.transcript.titleLabel')}
              hint={t('certificates.transcript.titleHint')}
              maxLength={MAX_TRANSCRIPT_TITLE_LENGTH}
              value={config.title}
              error={errorOf('transcript_config.title')}
              onChange={(event) => onChange({ ...config, title: event.target.value })}
            />
            <Checkbox
              label={t('certificates.transcript.showLetter')}
              checked={config.show_letter_grade}
              onChange={(event) => onChange({ ...config, show_letter_grade: event.target.checked })}
            />
            <Checkbox
              label={t('certificates.transcript.showPredicate')}
              checked={config.show_predicate}
              onChange={(event) => onChange({ ...config, show_predicate: event.target.checked })}
            />
            {config.mode === 'detailed' && (
              <Checkbox
                label={t('certificates.transcript.showWeights')}
                checked={config.show_item_weights}
                onChange={(event) =>
                  onChange({ ...config, show_item_weights: event.target.checked })
                }
              />
            )}
          </div>
        </div>
      )}
      {(config.enabled || scaleOnFirstPage || scaleInvalid) && (
        <div className="space-y-3 border-t border-border pt-5">
          {!config.enabled && scaleOnFirstPage && (
            <p className="text-sm text-text-muted">{t('certificates.transcript.scaleFirstPage')}</p>
          )}
          <GradeScaleEditor
            scale={config.grade_scale}
            defaultScale={defaultScale}
            errorOf={errorOf}
            onChange={(grade_scale) => onChange({ ...config, grade_scale })}
          />
        </div>
      )}
    </section>
  )
}
