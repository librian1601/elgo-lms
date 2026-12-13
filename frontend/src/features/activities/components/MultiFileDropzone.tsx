import { Upload } from 'lucide-react'
import { useId, useRef, useState } from 'react'
import type { DragEvent } from 'react'
import { buttonClassName, cn } from '../../../components/ui/index.ts'

export interface MultiFileDropzoneProps {
  readonly label?: string
  readonly prompt: string
  readonly chooseLabel: string
  readonly hint?: string
  readonly error?: string
  readonly disabled?: boolean
  readonly onFiles: (files: readonly File[]) => void
}

/** Multi-file drag-and-drop zone with accessible keyboard focus ring. */
export function MultiFileDropzone({
  label,
  prompt,
  chooseLabel,
  hint,
  error,
  disabled = false,
  onFiles,
}: MultiFileDropzoneProps) {
  const inputId = useId()
  const inputRef = useRef<HTMLInputElement>(null)
  const [dragging, setDragging] = useState(false)
  const errorId = error !== undefined && error !== '' ? `${inputId}-error` : undefined
  const hintId = hint !== undefined && hint !== '' ? `${inputId}-hint` : undefined

  const emit = (fileList: FileList | null) => {
    if (disabled || fileList === null || fileList.length === 0) {
      return
    }
    onFiles(Array.from(fileList))
  }

  const handleDrop = (event: DragEvent<HTMLDivElement>) => {
    event.preventDefault()
    setDragging(false)
    emit(event.dataTransfer.files)
  }

  return (
    <div className="space-y-1.5">
      {label !== undefined && (
        <label htmlFor={inputId} className="block text-sm font-medium text-foreground">
          {label}
        </label>
      )}
      <div
        onDragOver={(event) => {
          event.preventDefault()
          if (!disabled) {
            setDragging(true)
          }
        }}
        onDragLeave={(event) => {
          const into = event.relatedTarget
          if (!(into instanceof Node) || !event.currentTarget.contains(into)) {
            setDragging(false)
          }
        }}
        onDrop={handleDrop}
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
          multiple
          disabled={disabled}
          aria-invalid={errorId !== undefined ? true : undefined}
          aria-describedby={errorId ?? hintId}
          className="peer sr-only"
          onChange={(event) => {
            emit(event.target.files)
            event.target.value = ''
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
