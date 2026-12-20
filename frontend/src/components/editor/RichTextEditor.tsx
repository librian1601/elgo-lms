import { lazy, Suspense, useId } from 'react'
import { useI18n } from '../../core/i18n/index.ts'
import type { RichTextEditorProps } from './types.ts'

export type { RichTextEditorProps } from './types.ts'

const RichTextEditorImpl = lazy(async () => {
  const module = await import('./RichTextEditorImpl.tsx')
  return { default: module.RichTextEditorImpl }
})

/**
 * A rich text field that writes HTML. Tiptap is in its own chunk, loaded the
 * first time a field is shown, so screens without one never download it.
 *
 * The HTML is not trusted anywhere: the server sanitizes it before storing it
 * and `SafeContent` sanitizes it again when it is shown.
 */
export function RichTextEditor({
  label,
  value,
  onChange,
  id,
  'aria-labelledby': labelledBy,
  placeholder,
  hint,
  error,
  disabled = false,
  onImageUpload,
  imageMaxBytes,
  compact = false,
}: RichTextEditorProps) {
  const generatedId = useId()
  const fieldId = id ?? generatedId
  const labelId = `${fieldId}-label`
  const errorId = error !== undefined && error !== '' ? `${fieldId}-error` : undefined
  const hintId = hint !== undefined && hint !== '' ? `${fieldId}-hint` : undefined

  return (
    <div className="space-y-1.5">
      {label !== undefined && (
        // Not a <label>: the editable area is not a form control it can point at.
        <p id={labelId} className="text-sm font-medium text-foreground">
          {label}
        </p>
      )}
      <Suspense fallback={<EditorSkeleton compact={compact} />}>
        <RichTextEditorImpl
          id={fieldId}
          value={value}
          onChange={onChange}
          labelledBy={label !== undefined ? labelId : labelledBy}
          describedBy={errorId ?? hintId}
          invalid={errorId !== undefined}
          disabled={disabled}
          placeholder={placeholder ?? ''}
          onImageUpload={onImageUpload}
          imageMaxBytes={imageMaxBytes}
          compact={compact}
        />
      </Suspense>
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

const TOOL_PLACEHOLDERS = ['a', 'b', 'c', 'd', 'e', 'f', 'g', 'h']

/** Holds the editor's place, at its size, while its chunk loads. */
function EditorSkeleton({ compact }: { readonly compact: boolean }) {
  const { t } = useI18n()
  return (
    <div role="status" aria-label={t('editor.loading')} className="rounded-sm border border-border bg-surface">
      <div className={compact ? 'flex h-8 items-center gap-1 border-b border-border px-2' : 'flex h-10 items-center gap-1.5 border-b border-border px-2.5'}>
        {(compact ? TOOL_PLACEHOLDERS.slice(0, 5) : TOOL_PLACEHOLDERS).map((key) => (
          <span key={key} className="h-5 w-5 rounded-sm bg-surface-muted" />
        ))}
      </div>
      <div className={compact ? 'min-h-17 space-y-2 px-3 py-2.5' : 'min-h-48 space-y-3 px-4 py-4'}>
        <span className="block h-3 w-3/4 rounded-sm bg-surface-muted" />
        {!compact && <span className="block h-3 w-2/3 rounded-sm bg-surface-muted" />}
        {!compact && <span className="block h-3 w-1/2 rounded-sm bg-surface-muted" />}
      </div>
    </div>
  )
}
