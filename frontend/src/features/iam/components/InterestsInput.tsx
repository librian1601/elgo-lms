import { X } from 'lucide-react'
import { useId, useState } from 'react'
import type { KeyboardEvent } from 'react'
import { cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useDebouncedValue } from '../hooks/useDebouncedValue.ts'
import { useInterestSuggestions } from '../hooks/useIamQueries.ts'

/** The server's limits: how many interests, and how long each may be. */
const MAX_INTERESTS = 50
const MAX_INTEREST_LENGTH = 50
const SUGGEST_DELAY_MS = 250

/** An interest as the server keeps it: single spaces, no edges. */
function tidy(text: string): string {
  return text.replace(/\s+/g, ' ').trim().slice(0, MAX_INTEREST_LENGTH)
}

function includes(list: readonly string[], interest: string): boolean {
  const key = interest.toLocaleLowerCase()
  return list.some((item) => item.toLocaleLowerCase() === key)
}

export interface InterestsInputProps {
  readonly label: string
  readonly value: readonly string[]
  readonly onChange: (next: readonly string[]) => void
  readonly error?: string
}

/** Interests as tags, with suggestions from those other people already use. */
export function InterestsInput({ label, value, onChange, error }: InterestsInputProps) {
  const { t } = useI18n()
  const inputId = useId()
  const listId = useId()
  const hintId = useId()
  const [text, setText] = useState('')
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(-1)
  const query = useDebouncedValue(tidy(text), SUGGEST_DELAY_MS)
  const suggestions = useInterestSuggestions(query)
  const options = (query === '' ? [] : (suggestions.data?.items ?? [])).filter(
    (item) => !includes(value, item),
  )
  const expanded = open && options.length > 0
  const full = value.length >= MAX_INTERESTS

  const add = (raw: string) => {
    const interest = tidy(raw)
    setText('')
    setActive(-1)
    if (interest === '' || full || includes(value, interest)) {
      return
    }
    onChange([...value, interest])
  }

  const remove = (interest: string) => {
    onChange(value.filter((item) => item !== interest))
  }

  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'ArrowDown' && options.length > 0) {
      event.preventDefault()
      setOpen(true)
      setActive((current) => (current + 1) % options.length)
    } else if (event.key === 'ArrowUp' && options.length > 0) {
      event.preventDefault()
      setOpen(true)
      setActive((current) => (current <= 0 ? options.length - 1 : current - 1))
    } else if (event.key === 'Enter' || event.key === ',') {
      // Enter adds a tag instead of submitting the form.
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
            {value.map((interest) => (
              <li
                key={interest}
                className="inline-flex max-w-full items-center gap-1 rounded-sm bg-surface-muted py-0.5 ps-2 pe-1 text-sm text-foreground"
              >
                <span className="truncate">{interest}</span>
                <button
                  type="button"
                  onClick={() => remove(interest)}
                  aria-label={t('userForm.interestRemove', { name: interest })}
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
            maxLength={MAX_INTEREST_LENGTH}
            placeholder={full ? t('userForm.interestsFull') : t('userForm.interestsPlaceholder')}
            onChange={(event) => {
              setText(event.target.value)
              setOpen(true)
              setActive(-1)
            }}
            onKeyDown={onKeyDown}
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
            aria-label={t('userForm.interestSuggestions')}
            hidden={!expanded}
            className="absolute start-0 top-full z-30 mt-2 max-h-56 w-full min-w-48 overflow-y-auto rounded-md border border-border bg-surface p-1 shadow-popover"
          >
            {options.map((option, index) => (
              <li
                key={option}
                id={`${listId}-${index}`}
                role="option"
                aria-selected={index === active}
                // Keeps the focus in the field, so that blur does not add the text first.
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
          {t('userForm.interestsHint')}
        </p>
      )}
    </div>
  )
}
