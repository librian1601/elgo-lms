import { X } from 'lucide-react'
import { useId, useState } from 'react'
import type { KeyboardEvent } from 'react'
import { cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useDebouncedValue } from '../../iam/hooks/useDebouncedValue.ts'
import { useCourseTagSuggestions } from '../hooks/useCourseQueries.ts'
import { MAX_COURSE_TAG_LENGTH, MAX_COURSE_TAGS } from '../utils/courseDraft.ts'

const SUGGEST_DELAY_MS = 250

function tidyTag(raw: string): string {
  return raw.replace(/\s+/g, ' ').trim().slice(0, MAX_COURSE_TAG_LENGTH)
}

function hasTag(list: readonly string[], tag: string): boolean {
  const key = tag.toLocaleLowerCase()
  return list.some((item) => item.toLocaleLowerCase() === key)
}

export interface CourseTagsInputProps {
  readonly label: string
  readonly value: readonly string[]
  readonly onChange: (next: readonly string[]) => void
  readonly error?: string
}

/** Course tags chip editor backed by GET /api/v1/course-tags autocomplete. */
export function CourseTagsInput({ label, value, onChange, error }: CourseTagsInputProps) {
  const { t } = useI18n()
  const inputId = useId()
  const listId = useId()
  const hintId = useId()
  const [text, setText] = useState('')
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(-1)

  const query = useDebouncedValue(tidyTag(text), SUGGEST_DELAY_MS)
  const suggestions = useCourseTagSuggestions(query)
  const options = (query === '' ? [] : (suggestions.data?.items ?? [])).filter(
    (item) => !hasTag(value, item),
  )
  const expanded = open && options.length > 0
  const full = value.length >= MAX_COURSE_TAGS

  const add = (raw: string) => {
    const tag = tidyTag(raw)
    setText('')
    setActive(-1)
    if (tag === '' || full || hasTag(value, tag)) {
      return
    }
    onChange([...value, tag])
  }

  const remove = (tag: string) => {
    onChange(value.filter((item) => item !== tag))
  }

  const handleKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'ArrowDown' && options.length > 0) {
      event.preventDefault()
      setOpen(true)
      setActive((current) => (current + 1) % options.length)
    } else if (event.key === 'ArrowUp' && options.length > 0) {
      event.preventDefault()
      setOpen(true)
      setActive((current) => (current <= 0 ? options.length - 1 : current - 1))
    } else if (event.key === 'Enter' || event.key === ',') {
      event.preventDefault()
      const picked = expanded && active >= 0 ? options[active] : undefined
      add(picked ?? text)
    } else if (event.key === 'Escape' && expanded) {
      event.preventDefault()
      setOpen(false)
    } else if (event.key === 'Backspace' && text === '' && value.length > 0) {
      onChange(value.slice(0, -1))
    }
  }

  return (
    <div className="space-y-1.5">
      <label htmlFor={inputId} className="block text-sm font-medium text-foreground">
        {label}
      </label>
      <div
        className={cn(
          'flex min-h-9 flex-wrap items-center gap-1.5 rounded-sm border bg-surface px-2 py-1.5',
          'focus-within:border-primary focus-within:outline-2 focus-within:outline-offset-0 focus-within:outline-primary',
          error !== undefined && error !== '' ? 'border-danger' : 'border-border',
        )}
      >
        {value.length > 0 && (
          <ul className="contents" aria-label={label}>
            {value.map((tag) => (
              <li
                key={tag}
                className="inline-flex max-w-full items-center gap-1 rounded-sm bg-surface-muted py-0.5 ps-2 pe-1 text-sm text-foreground"
              >
                <span className="truncate">{tag}</span>
                <button
                  type="button"
                  onClick={() => remove(tag)}
                  aria-label={t('course.form.tagRemoveAria', { name: tag })}
                  className="inline-flex h-5 w-5 cursor-pointer items-center justify-center rounded-sm text-text-muted hover:bg-surface hover:text-foreground focus-visible:outline-2 focus-visible:outline-primary"
                >
                  <X className="h-3 w-3" aria-hidden="true" />
                </button>
              </li>
            ))}
          </ul>
        )}

        <div className="relative min-w-40 flex-1">
          <input
            id={inputId}
            role="combobox"
            aria-autocomplete="list"
            aria-expanded={expanded}
            aria-controls={listId}
            aria-activedescendant={expanded && active >= 0 ? `${listId}-${active}` : undefined}
            aria-describedby={hintId}
            aria-invalid={error !== undefined && error !== '' ? true : undefined}
            value={text}
            disabled={full}
            maxLength={MAX_COURSE_TAG_LENGTH}
            placeholder={full ? t('course.form.tagsFull') : t('course.form.tagsPlaceholder')}
            onChange={(event) => {
              setText(event.target.value)
              setOpen(true)
              setActive(-1)
            }}
            onKeyDown={handleKeyDown}
            onFocus={() => setOpen(true)}
            onBlur={() => {
              setOpen(false)
              add(text)
            }}
            className="h-6 w-full bg-transparent text-sm text-foreground placeholder:text-text-muted focus:outline-none disabled:cursor-not-allowed"
          />

          <ul
            id={listId}
            role="listbox"
            aria-label={t('course.form.tagSuggestionsAria')}
            hidden={!expanded}
            className="absolute start-0 top-full z-30 mt-2 max-h-56 w-full min-w-48 overflow-y-auto rounded-md border border-border bg-surface p-1 shadow-popover"
          >
            {options.map((option, index) => (
              <li
                key={option}
                id={`${listId}-${index}`}
                role="option"
                aria-selected={index === active}
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => add(option)}
                className={cn(
                  'cursor-pointer rounded-sm px-2.5 py-1.5 text-sm text-foreground',
                  index === active ? 'bg-surface-muted' : 'hover:bg-surface-muted',
                )}
              >
                {option}
              </li>
            ))}
          </ul>
        </div>
      </div>

      {error !== undefined && error !== '' ? (
        <p id={hintId} role="alert" className="text-xs text-danger">
          {error}
        </p>
      ) : (
        <p id={hintId} className="text-xs text-text-muted">
          {t('course.form.tagsHint')}
        </p>
      )}
    </div>
  )
}
