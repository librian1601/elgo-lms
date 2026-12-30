import { ArrowDown, ArrowUp, ImageOff, Plus, Trash2 } from 'lucide-react'
import { useId, useState } from 'react'
import type { ReactNode } from 'react'
import { API_BASE_URL } from '../../../api/types.ts'
import { Button, FileInput, Input, Select } from '../../../components/ui/index.ts'
import type { InputProps } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { reorderList } from '../../../shared/dnd/reorderUtils.ts'
import { toFormError } from '../../courses/utils/format.ts'
import { HOMEPAGE_MEDIA_PATH, mediaSource, parseHref } from '../utils/links.ts'
import { uploadHomepageMedia } from './api.ts'

const MAX_ADDRESS = 500
const MAX_IMAGE_MB = 5
const MAX_IMAGE_PIXELS = 4096
const IMAGE_TYPES = ['image/png', 'image/jpeg', 'image/webp']

export interface TextFieldProps
  extends Pick<InputProps, 'label' | 'hint' | 'error' | 'maxLength' | 'inputMode'> {
  readonly value: string
  readonly onChange: (value: string) => void
}

export function TextField({ value, onChange, ...props }: TextFieldProps) {
  return (
    <Input
      {...props}
      autoComplete="off"
      value={value}
      onChange={(event) => onChange(event.target.value)}
    />
  )
}

export interface LinkFieldProps {
  readonly label: string
  readonly hint?: string
  readonly value: string
  readonly error?: string
  readonly onChange: (value: string) => void
}

/** The address of a link. A bad one is pointed out before the server refuses it. */
export function LinkField({ label, hint, value, error, onChange }: LinkFieldProps) {
  const { t } = useI18n()
  const isBad = value.trim() !== '' && parseHref(value) === null
  return (
    <TextField
      label={label}
      hint={hint}
      inputMode="url"
      maxLength={MAX_ADDRESS}
      value={value}
      error={isBad ? t('homepage.invalid.href') : error}
      onChange={onChange}
    />
  )
}

export interface CountFieldProps {
  readonly label: string
  readonly value: number
  readonly max: number
  readonly error?: string
  readonly onChange: (value: number) => void
}

export function CountField({ label, value, max, error, onChange }: CountFieldProps) {
  const { formatNumber } = useI18n()
  return (
    <Select
      label={label}
      value={String(value)}
      error={error}
      options={Array.from({ length: max }, (_, index) => ({
        value: String(index + 1),
        label: formatNumber(index + 1),
      }))}
      onChange={(event) => onChange(Number(event.target.value))}
    />
  )
}

export interface MediaFieldProps {
  readonly value: string
  readonly error?: string
  readonly onChange: (value: string) => void
}

/** An image: uploaded here, or the https address of one elsewhere. */
export function MediaField({ value, error, onChange }: MediaFieldProps) {
  const { t, locale } = useI18n()
  const [uploading, setUploading] = useState(false)
  const [problem, setProblem] = useState<string | undefined>()
  const source = mediaSource(value, API_BASE_URL)
  const isUploaded = value.startsWith(HOMEPAGE_MEDIA_PATH)

  const upload = async (file: File | null): Promise<void> => {
    if (file === null) {
      return
    }
    if (!IMAGE_TYPES.includes(file.type)) {
      setProblem(t('homepage.media.badType'))
      return
    }
    if (file.size > MAX_IMAGE_MB * 1024 * 1024) {
      setProblem(t('homepage.media.tooLarge', { size: MAX_IMAGE_MB }))
      return
    }
    setProblem(undefined)
    setUploading(true)
    try {
      onChange((await uploadHomepageMedia(file)).media_url)
    } catch (failure) {
      const { message, fields } = toFormError(failure, {}, {}, locale)
      setProblem(fields['file'] ?? message)
    } finally {
      setUploading(false)
    }
  }

  return (
    <fieldset className="space-y-3">
      <legend className="text-sm font-medium text-foreground">{t('homepage.media.label')}</legend>
      {source !== null && (
        <div className="space-y-2">
          <img
            src={source}
            alt=""
            referrerPolicy="no-referrer"
            className="max-h-40 w-full rounded-sm border border-border bg-surface-muted object-contain"
          />
          <Button variant="ghost-danger" size="sm" onClick={() => onChange('')}>
            <ImageOff className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{t('homepage.media.remove')}</span>
          </Button>
        </div>
      )}
      <FileInput
        label={t('homepage.media.upload')}
        hint={
          uploading
            ? t('homepage.media.uploading')
            : t('homepage.media.hint', { size: MAX_IMAGE_MB, pixels: MAX_IMAGE_PIXELS })
        }
        accept={IMAGE_TYPES.join(',')}
        disabled={uploading}
        error={problem ?? (isUploaded ? error : undefined)}
        onFileChange={(file) => void upload(file)}
      />
      {!isUploaded && (
        <TextField
          label={t('homepage.media.url')}
          hint={t('homepage.media.urlHint')}
          inputMode="url"
          maxLength={MAX_ADDRESS}
          value={value}
          error={value.trim() !== '' && source === null ? t('homepage.invalid.media') : error}
          onChange={onChange}
        />
      )}
    </fieldset>
  )
}

export interface ItemListProps<T> {
  readonly legend: string
  readonly items: readonly T[]
  readonly max: number
  readonly emptyItem: T
  readonly addLabel: string
  readonly itemName: (number: number) => string
  readonly onChange: (items: T[]) => void
  readonly children: (item: T, change: (patch: Partial<T>) => void, index: number) => ReactNode
}

/** The entries of a widget that has several, such as the cards of a card grid. */
export function ItemList<T>({
  legend,
  items,
  max,
  emptyItem,
  addLabel,
  itemName,
  onChange,
  children,
}: ItemListProps<T>) {
  const { t } = useI18n()
  const countId = useId()
  return (
    <fieldset aria-describedby={countId} className="space-y-4 border-t border-border pt-5">
      <legend className="sr-only">{legend}</legend>
      <div className="flex items-baseline justify-between gap-3">
        <p aria-hidden="true" className="text-sm font-semibold text-foreground">
          {legend}
        </p>
        <p id={countId} className="text-xs tabular-nums text-text-muted">
          {t('homepage.field.itemCount', { count: items.length, max })}
        </p>
      </div>
      <ol className="divide-y divide-border">
        {items.map((item, index) => {
          const name = itemName(index + 1)
          return (
            // Entries have no identity but their place.
            <li key={index} className="space-y-3 py-4 first:pt-0">
              <div className="flex items-center gap-1">
                <p className="min-w-0 flex-1 text-sm font-medium text-foreground">{name}</p>
                <Button
                  variant="ghost"
                  size="sm"
                  aria-label={t('homepage.builder.moveUpAria', { name })}
                  disabled={index === 0}
                  onClick={() => onChange([...reorderList(items, index, index - 1)])}
                >
                  <ArrowUp className="h-3.5 w-3.5" aria-hidden="true" />
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  aria-label={t('homepage.builder.moveDownAria', { name })}
                  disabled={index === items.length - 1}
                  onClick={() => onChange([...reorderList(items, index, index + 1)])}
                >
                  <ArrowDown className="h-3.5 w-3.5" aria-hidden="true" />
                </Button>
                <Button
                  variant="ghost-danger"
                  size="sm"
                  aria-label={t('homepage.field.removeItem', { name })}
                  disabled={items.length === 1}
                  onClick={() => onChange(items.filter((_, at) => at !== index))}
                >
                  <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                </Button>
              </div>
              {children(
                item,
                (patch) =>
                  onChange(items.map((entry, at) => (at === index ? { ...entry, ...patch } : entry))),
                index,
              )}
            </li>
          )
        })}
      </ol>
      <Button
        size="sm"
        disabled={items.length >= max}
        onClick={() => onChange([...items, emptyItem])}
      >
        <Plus className="h-3.5 w-3.5" aria-hidden="true" />
        <span>{addLabel}</span>
      </Button>
    </fieldset>
  )
}
