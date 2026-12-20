export type RichTextImageUploadHandler = (
  file: File,
) => Promise<{ readonly url: string }>

/** Props of the shared rich text field (`RichTextEditor`). */
export interface RichTextEditorProps {
  /** Shown above the editor. Omit it only when `aria-labelledby` names a label elsewhere. */
  readonly label?: string
  /** HTML. An empty document is the empty string. */
  readonly value: string
  /** Called with the new HTML on every edit by the user, never when `value` is set from outside. */
  readonly onChange: (html: string) => void
  /** Id of the editable area. */
  readonly id?: string
  readonly 'aria-labelledby'?: string
  readonly placeholder?: string
  readonly hint?: string
  readonly error?: string
  readonly disabled?: boolean
  /** When set, reveals an inline image button that uploads safe raster images. */
  readonly onImageUpload?: RichTextImageUploadHandler
  /** Optional course-level byte cap (clamped to 2 MiB max by the server). */
  readonly imageMaxBytes?: number
  /** Compact height and streamlined inline/media toolbar (e.g. MCQ options). */
  readonly compact?: boolean
}

/** What the field hands to the editor it loads lazily. */
export interface RichTextSurfaceProps {
  readonly id: string
  readonly value: string
  readonly onChange: (html: string) => void
  readonly labelledBy: string | undefined
  readonly describedBy: string | undefined
  readonly invalid: boolean
  readonly disabled: boolean
  readonly placeholder: string
  readonly onImageUpload?: RichTextImageUploadHandler
  readonly imageMaxBytes?: number
  readonly compact: boolean
}
