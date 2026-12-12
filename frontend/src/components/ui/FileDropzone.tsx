import { Upload } from 'lucide-react'
import { useId, useRef, useState } from 'react'
import type { DragEvent } from 'react'
import { buttonClassName } from './buttonStyles.ts'
import { cn } from './cn.ts'

export interface FileDropzoneProps {
  readonly label: string
  /** What to do, shown in the zone: drop a file or choose one. */
  readonly prompt: string
  readonly chooseLabel: string
  readonly accept: string
  readonly hint?: string
  readonly error?: string
  readonly disabled?: boolean
  /** Called with the file dropped or chosen; checking it is the caller's job. */
  readonly onFile: (file: File) => void
}

/** A zone to drop one file on, with a button to choose it instead. */
export function FileDropzone({
  label,
  prompt,
  chooseLabel,
  accept,
  hint,
  error,
  disabled = false,
  onFile,
}: FileDropzoneProps) {
  const inputId = useId()
  const inputRef = useRef<HTMLInputElement>(null)
  const [dragging, setDragging] = useState(false)
  const errorId = error !== undefined && error !== '' ? `${inputId}-error` : undefined
  const hintId = hint !== undefined && hint !== '' ? `${inputId}-hint` : undefined

  const drop = (event: DragEvent<HTMLDivElement>) => {
    event.preventDefault()
    setDragging(false)
    const file = event.dataTransfer.files.item(0)
    if (!disabled && file !== null) {
      onFile(file)
    }
  }

  return (
    <div className="space-y-1.5">
      <label htmlFor={inputId} className="block text-sm font-medium text-foreground">
        {label}
      </label>
      <div
        onDragOver={(event) => {
          event.preventDefault()
          if (!disabled) {
            setDragging(true)
          }
        }}
        onDragLeave={(event) => {
          // Moving onto the zone's own text or button is not leaving it.
          const into = event.relatedTarget
          if (!(into instanceof Node) || !event.currentTarget.contains(into)) {
            setDragging(false)
          }
        }}
        onDrop={drop}
        className={cn(
          'flex flex-col items-center gap-3 rounded-sm border border-dashed px-4 py-6 text-center transition-colors',
          dragging ? 'border-primary bg-surface-muted' : 'bg-surface',
          errorId !== undefined ? 'border-danger' : !dragging && 'border-border',
          disabled && 'opacity-60',
        )}
      >
        <Upload className="h-5 w-5 text-text-muted" aria-hidden="true" />
        <p className="text-sm text-text-muted">{prompt}</p>
        <input
          ref={inputRef}
          id={inputId}
          type="file"
          accept={accept}
          disabled={disabled}
          aria-invalid={errorId !== undefined ? true : undefined}
          aria-describedby={errorId ?? hintId}
          className="peer sr-only"
          onChange={(event) => {
            const file = event.target.files?.item(0) ?? null
            // Cleared so that choosing the same file again is noticed.
            event.target.value = ''
            if (file !== null) {
              onFile(file)
            }
          }}
        />
        <button
          type="button"
          disabled={disabled}
          tabIndex={-1}
          aria-hidden="true"
          onClick={() => inputRef.current?.click()}
          className={buttonClassName(
            'secondary',
            'sm',
            // The input is hidden, so its keyboard focus shows on the button.
            'peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-primary',
          )}
        >
          {chooseLabel}
        </button>
      </div>
      {hintId !== undefined && errorId === undefined && (
        <p id={hintId} className="text-xs text-text-muted">
          {hint}
        </p>
      )}
      {errorId !== undefined && (
        <p id={errorId} role="alert" className="text-xs text-danger">
          {error}
        </p>
      )}
    </div>
  )
}
