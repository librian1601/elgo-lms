import { Check, ChevronDown, Search } from 'lucide-react'
import { useId, useMemo, useState } from 'react'
import type { KeyboardEvent } from 'react'
import { cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { CategoryNode } from '../utils/categoryTree.ts'

export interface CategoryComboboxProps {
  readonly label: string
  readonly value: string
  readonly categories: readonly CategoryNode[]
  readonly onChange: (categoryId: string) => void
  readonly error?: string
  readonly required?: boolean
}

/**
 * Searchable category tree combobox for course creation and settings.
 * Displays full hierarchical paths and supports full keyboard navigation.
 */
export function CategoryCombobox({
  label,
  value,
  categories,
  onChange,
  error,
  required = false,
}: CategoryComboboxProps) {
  const { t } = useI18n()
  const inputId = useId()
  const listId = useId()
  const errId = useId()
  const selected = categories.find((node) => node.category.id === value)

  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [active, setActive] = useState(0)

  const filtered = useMemo(() => {
    const q = query.trim().toLocaleLowerCase()
    if (q === '') {
      return categories
    }
    return categories.filter(
      (node) =>
        node.path.toLocaleLowerCase().includes(q) ||
        node.category.name.toLocaleLowerCase().includes(q),
    )
  }, [categories, query])

  const displayValue = open ? query : (selected?.path ?? '')

  const choose = (node: CategoryNode) => {
    onChange(node.category.id)
    setQuery('')
    setOpen(false)
    setActive(0)
  }

  const handleKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'ArrowDown') {
      event.preventDefault()
      if (!open) {
        setOpen(true)
        setActive(0)
      } else if (filtered.length > 0) {
        setActive((prev) => (prev + 1) % filtered.length)
      }
    } else if (event.key === 'ArrowUp') {
      event.preventDefault()
      if (!open) {
        setOpen(true)
        setActive(Math.max(0, filtered.length - 1))
      } else if (filtered.length > 0) {
        setActive((prev) => (prev <= 0 ? filtered.length - 1 : prev - 1))
      }
    } else if (event.key === 'Enter' && open) {
      event.preventDefault()
      const picked = filtered[active]
      if (picked !== undefined) {
        choose(picked)
      }
    } else if (event.key === 'Escape' && open) {
      event.preventDefault()
      setOpen(false)
      setQuery('')
    }
  }

  const hasError = error !== undefined && error !== ''

  return (
    <div className="space-y-1.5">
      <label htmlFor={inputId} className="block text-sm font-medium text-foreground">
        {label}
        {required && (
          <span className="ms-0.5 text-danger" aria-hidden="true">
            *
          </span>
        )}
      </label>

      <div className="relative">
        <Search
          className="pointer-events-none absolute start-3 top-1/2 h-4 w-4 -translate-y-1/2 text-text-muted"
          aria-hidden="true"
        />
        <input
          id={inputId}
          name="category_id"
          role="combobox"
          aria-autocomplete="list"
          aria-expanded={open}
          aria-controls={listId}
          aria-activedescendant={
            open && filtered[active] !== undefined ? `${listId}-${active}` : undefined
          }
          aria-invalid={hasError ? true : undefined}
          aria-describedby={hasError ? errId : undefined}
          aria-required={required ? true : undefined}
          type="text"
          value={displayValue}
          placeholder={t('course.form.categorySearchPlaceholder')}
          autoComplete="off"
          onFocus={() => {
            setOpen(true)
            setQuery('')
            const idx = categories.findIndex((node) => node.category.id === value)
            setActive(idx >= 0 ? idx : 0)
          }}
          onChange={(event) => {
            setQuery(event.target.value)
            setOpen(true)
            setActive(0)
          }}
          onBlur={() => {
            setOpen(false)
            setQuery('')
          }}
          onKeyDown={handleKeyDown}
          className={cn(
            'block w-full rounded-sm border bg-surface py-2 ps-9 pe-9 text-sm text-foreground',
            'placeholder:text-text-muted focus:border-primary focus:outline-2 focus:outline-offset-0 focus:outline-primary/25',
            hasError ? 'border-danger' : 'border-border',
          )}
        />
        <ChevronDown
          aria-hidden="true"
          className={cn(
            'pointer-events-none absolute end-3 top-1/2 h-4 w-4 -translate-y-1/2 text-text-muted transition-transform duration-150 motion-reduce:transition-none',
            open && 'rotate-180',
          )}
        />

        <ul
          id={listId}
          role="listbox"
          aria-label={label}
          hidden={!open}
          className="absolute start-0 top-full z-30 mt-1.5 max-h-64 w-full overflow-y-auto rounded-md border border-border bg-surface p-1 shadow-popover"
        >
          {filtered.length === 0 ? (
            <li className="px-3 py-2 text-sm text-text-muted">{t('course.form.categoryNoMatch')}</li>
          ) : (
            filtered.map((node, index) => {
              const isSelected = node.category.id === value
              return (
                <li
                  key={node.category.id}
                  id={`${listId}-${index}`}
                  role="option"
                  aria-selected={isSelected}
                  onMouseDown={(event) => event.preventDefault()}
                  onClick={() => choose(node)}
                  className={cn(
                    'flex cursor-pointer items-center justify-between gap-2 rounded-sm px-2.5 py-2 text-sm text-foreground',
                    index === active ? 'bg-surface-muted' : 'hover:bg-surface-muted',
                  )}
                >
                  <span
                    className="min-w-0 truncate"
                    style={
                      query.trim() === '' && node.depth > 0
                        ? { paddingInlineStart: `${Math.min(node.depth, 5) * 0.75}rem` }
                        : undefined
                    }
                  >
                    {query.trim() === '' ? node.category.name : node.path}
                    {query.trim() === '' && node.depth > 0 && (
                      <span className="ms-2 text-xs text-text-muted">{node.path}</span>
                    )}
                  </span>
                  {isSelected && (
                    <Check className="h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
                  )}
                </li>
              )
            })
          )}
        </ul>
      </div>

      {hasError && (
        <p id={errId} role="alert" className="text-xs text-danger">
          {error}
        </p>
      )}
    </div>
  )
}
