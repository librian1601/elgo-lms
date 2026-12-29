import { AlignCenter, AlignLeft, AlignRight, Eye, EyeOff, Plus, Trash2 } from 'lucide-react'
import type { LucideIcon } from 'lucide-react'
import { useId, useState } from 'react'
import {
  Button,
  Checkbox,
  DropdownMenu,
  Input,
  Select,
  Textarea,
  cn,
} from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { ELEMENT_KEY_LABELS, elementName } from '../labels.ts'
import type {
  CertificateElement,
  CertificateElementKey,
  CertificateFontFamily,
  CertificateOrientation,
  CertificateTextAlign,
} from '../types.ts'
import {
  CERTIFICATE_ELEMENT_KEYS,
  CERTIFICATE_FONTS,
  CERTIFICATE_TEXT_ALIGNS,
  MAX_ELEMENTS,
  MAX_FONT_SIZE,
  MAX_PCT,
  MIN_BOX_PCT,
  MIN_FONT_SIZE,
  centerElement,
  moveElement,
  parseHexColor,
  resizeElement,
  roundPct,
} from '../utils/certificateTemplate.ts'
import { NumberField } from './NumberField.tsx'

const ALIGN_ICONS: Readonly<Record<CertificateTextAlign, LucideIcon>> = {
  left: AlignLeft,
  center: AlignCenter,
  right: AlignRight,
}

const ALIGN_LABELS: Readonly<Record<CertificateTextAlign, TranslationKey>> = {
  left: 'certificates.inspector.align.left',
  center: 'certificates.inspector.align.center',
  right: 'certificates.inspector.align.right',
}

const FONT_LABELS: Readonly<Record<CertificateFontFamily, TranslationKey>> = {
  sans: 'certificates.inspector.font.sans',
  sans_bold: 'certificates.inspector.font.sans_bold',
  mono: 'certificates.inspector.font.mono',
}

function ColorField({
  value,
  onCommit,
}: {
  readonly value: string
  readonly onCommit: (color: string) => void
}) {
  const { t } = useI18n()
  const [draft, setDraft] = useState<string | null>(null)
  const invalid = draft !== null && parseHexColor(draft) === null

  return (
    <div className="flex items-start gap-2">
      <div className="min-w-0 flex-1">
        <Input
          label={t('certificates.inspector.color')}
          mono
          autoComplete="off"
          spellCheck={false}
          maxLength={7}
          value={draft ?? value}
          error={invalid ? t('certificates.validation.colorInvalid') : undefined}
          onChange={(event) => {
            setDraft(event.target.value)
            const color = parseHexColor(event.target.value)
            if (color !== null) {
              onCommit(color)
            }
          }}
          onBlur={() => setDraft(null)}
        />
      </div>
      <input
        type="color"
        aria-label={t('certificates.inspector.colorPicker')}
        value={value.toLowerCase()}
        onChange={(event) => {
          setDraft(null)
          onCommit(event.target.value.toUpperCase())
        }}
        className="mt-6.5 h-9 w-11 shrink-0 cursor-pointer rounded-sm border border-border bg-surface p-1 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
      />
    </div>
  )
}

function AlignField({
  value,
  onChange,
}: {
  readonly value: CertificateTextAlign
  readonly onChange: (align: CertificateTextAlign) => void
}) {
  const { t } = useI18n()
  const labelId = useId()
  return (
    <div className="space-y-1.5">
      <p id={labelId} className="text-sm font-medium text-foreground">
        {t('certificates.inspector.align')}
      </p>
      {/* Left and right are sides of the printed page, also in a right-to-left interface. */}
      <div
        role="group"
        aria-labelledby={labelId}
        dir="ltr"
        className="flex h-9 overflow-hidden rounded-sm border border-border"
      >
        {CERTIFICATE_TEXT_ALIGNS.map((align) => {
          const Icon = ALIGN_ICONS[align]
          return (
            <button
              key={align}
              type="button"
              aria-pressed={align === value}
              aria-label={t(ALIGN_LABELS[align])}
              title={t(ALIGN_LABELS[align])}
              onClick={() => onChange(align)}
              className={cn(
                'flex flex-1 cursor-pointer items-center justify-center transition-colors focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary',
                align === value
                  ? 'bg-primary text-primary-foreground'
                  : 'bg-surface text-text-muted hover:bg-surface-muted hover:text-foreground',
              )}
            >
              <Icon className="h-4 w-4" aria-hidden="true" />
            </button>
          )
        })}
      </div>
    </div>
  )
}

interface PropertiesProps {
  readonly element: CertificateElement
  readonly orientation: CertificateOrientation
  readonly textError: string | undefined
  readonly onChange: (element: CertificateElement) => void
  readonly onRemove: () => void
}

/** Keyed by the element's id, so that half-typed values never carry over. */
function Properties({ element, orientation, textError, onChange, onRemove }: PropertiesProps) {
  const { t } = useI18n()
  const isQr = element.key === '{{qr_code}}'

  return (
    <div className="space-y-4">
      {element.key === 'custom_text' ? (
        <Textarea
          label={t('certificates.inspector.text')}
          rows={2}
          value={element.static_text ?? ''}
          error={textError}
          onChange={(event) => onChange({ ...element, static_text: event.target.value })}
        />
      ) : (
        !isQr && (
          <Input
            label={t('certificates.inspector.prefixText')}
            hint={t('certificates.inspector.prefixTextHint')}
            value={element.static_text ?? ''}
            error={textError}
            onChange={(event) => onChange({ ...element, static_text: event.target.value })}
          />
        )
      )}
      <div className="grid grid-cols-2 items-start gap-3">
        <NumberField
          label={t('certificates.inspector.x')}
          value={element.x_pct}
          min={0}
          max={roundPct(MAX_PCT - element.width_pct)}
          step={0.5}
          onCommit={(x) => onChange(moveElement(element, x, element.y_pct))}
        />
        <NumberField
          label={t('certificates.inspector.y')}
          value={element.y_pct}
          min={0}
          max={roundPct(MAX_PCT - element.height_pct)}
          step={0.5}
          onCommit={(y) => onChange(moveElement(element, element.x_pct, y))}
        />
        <NumberField
          label={t(isQr ? 'certificates.inspector.size' : 'certificates.inspector.width')}
          value={element.width_pct}
          min={MIN_BOX_PCT}
          max={roundPct(MAX_PCT - element.x_pct)}
          step={1}
          onCommit={(width) => onChange(resizeElement(element, width, orientation))}
        />
        {!isQr && (
          <>
            <NumberField
              label={t('certificates.inspector.fontSize')}
              value={element.font_size}
              min={MIN_FONT_SIZE}
              max={MAX_FONT_SIZE}
              step={1}
              onCommit={(size) => onChange({ ...element, font_size: roundPct(size) })}
            />
            <Select
              label={t('certificates.inspector.font')}
              value={element.font_family}
              options={CERTIFICATE_FONTS.map((font) => ({
                value: font,
                label: t(FONT_LABELS[font]),
              }))}
              onChange={(event) => {
                const font = CERTIFICATE_FONTS.find((item) => item === event.target.value)
                if (font !== undefined) {
                  onChange({ ...element, font_family: font })
                }
              }}
            />
            <AlignField
              value={element.align}
              onChange={(align) => onChange({ ...element, align })}
            />
          </>
        )}
      </div>
      {!isQr && (
        <ColorField value={element.color} onCommit={(color) => onChange({ ...element, color })} />
      )}
      <Checkbox
        label={t('certificates.inspector.visible')}
        checked={element.visible}
        onChange={(event) => onChange({ ...element, visible: event.target.checked })}
      />
      <div className="flex flex-wrap gap-2">
        <Button size="sm" onClick={() => onChange(centerElement(element))}>
          {t('certificates.inspector.center')}
        </Button>
        <Button variant="ghost-danger" size="sm" onClick={onRemove}>
          <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
          <span>{t('certificates.inspector.remove')}</span>
        </Button>
      </div>
    </div>
  )
}

export interface ElementInspectorProps {
  readonly orientation: CertificateOrientation
  readonly elements: readonly CertificateElement[]
  readonly selectedId: string | null
  /** The message for the text of the selected element. */
  readonly textError: string | undefined
  readonly onSelect: (id: string) => void
  readonly onChange: (element: CertificateElement) => void
  readonly onAdd: (key: CertificateElementKey) => void
  readonly onRemove: (id: string) => void
}

/** The list of elements, hidden ones included, and the properties of the selected one. */
export function ElementInspector({
  orientation,
  elements,
  selectedId,
  textError,
  onSelect,
  onChange,
  onAdd,
  onRemove,
}: ElementInspectorProps) {
  const { t } = useI18n()
  const selected = elements.find((element) => element.id === selectedId)
  const full = elements.length >= MAX_ELEMENTS

  return (
    <div className="space-y-5">
      <section className="space-y-3">
        <div className="flex items-center justify-between gap-3">
          <h3 className="font-display text-base font-medium text-foreground">
            {t('certificates.inspector.elementsTitle')}
          </h3>
          <DropdownMenu
            size="sm"
            disabled={full}
            label={
              <>
                <Plus className="h-3.5 w-3.5" aria-hidden="true" />
                <span>{t('certificates.inspector.addLabel')}</span>
              </>
            }
            items={CERTIFICATE_ELEMENT_KEYS.map((key) => ({
              id: key,
              label: t(ELEMENT_KEY_LABELS[key]),
              onSelect: () => onAdd(key),
            }))}
          />
        </div>
        {full && (
          <p className="text-xs text-text-muted">{t('certificates.inspector.limit')}</p>
        )}
        <ul className="max-h-64 divide-y divide-border overflow-y-auto overscroll-contain border-y border-border">
          {elements.map((element) => {
            const name = elementName(element, t)
            const active = element.id === selectedId
            return (
              <li key={element.id} className={cn('flex items-center', active && 'bg-surface-muted')}>
                <button
                  type="button"
                  aria-pressed={active}
                  onClick={() => onSelect(element.id)}
                  className={cn(
                    'min-w-0 flex-1 cursor-pointer truncate px-2 py-2 text-start text-sm focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary',
                    element.visible ? 'text-foreground' : 'text-text-muted',
                    active && 'font-medium',
                  )}
                >
                  {name}
                  {!element.visible && (
                    <span className="sr-only"> ({t('certificates.inspector.hidden')})</span>
                  )}
                </button>
                <button
                  type="button"
                  aria-label={t(
                    element.visible ? 'certificates.inspector.hide' : 'certificates.inspector.show',
                    { name },
                  )}
                  onClick={() => onChange({ ...element, visible: !element.visible })}
                  className="flex h-9 w-9 shrink-0 cursor-pointer items-center justify-center text-text-muted hover:text-foreground focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary"
                >
                  {element.visible ? (
                    <Eye className="h-4 w-4" aria-hidden="true" />
                  ) : (
                    <EyeOff className="h-4 w-4" aria-hidden="true" />
                  )}
                </button>
              </li>
            )
          })}
        </ul>
      </section>

      <section className="space-y-3">
        <h3 className="font-display text-base font-medium text-foreground">
          {selected === undefined
            ? t('certificates.inspector.propertiesTitle')
            : elementName(selected, t)}
        </h3>
        {selected === undefined ? (
          <p className="text-sm text-text-muted">{t('certificates.inspector.none')}</p>
        ) : (
          <Properties
            key={selected.id}
            element={selected}
            orientation={orientation}
            textError={textError}
            onChange={onChange}
            onRemove={() => onRemove(selected.id)}
          />
        )}
      </section>
    </div>
  )
}
