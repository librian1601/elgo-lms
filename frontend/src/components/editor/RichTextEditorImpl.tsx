import { Link } from '@tiptap/extension-link'
import { Placeholder } from '@tiptap/extension-placeholder'
import { Underline } from '@tiptap/extension-underline'
import { EditorContent, useEditor } from '@tiptap/react'
import type { Editor } from '@tiptap/react'
import { StarterKit } from '@tiptap/starter-kit'
import { useEffect, useMemo, useRef, useState } from 'react'
import { cn } from '../ui/cn.ts'
import { EditorToolbar } from './EditorToolbar.tsx'
import { CourseMediaImage } from './courseMediaImage.ts'
import { isSafeLinkHref } from './linkUrl.ts'
import type { RichTextSurfaceProps } from './types.ts'
import './richTextEditor.css'

/** The document as HTML, with an empty document (no text and no images) as ''. */
function documentHtml(editor: Editor): string {
  const html = editor.getHTML()
  if (editor.isEmpty && !html.includes('<img ')) {
    return ''
  }
  return html
}

/**
 * The Tiptap editor behind `RichTextEditor`. Import that instead: this module
 * and Tiptap load only when a rich text field is first shown.
 */
export function RichTextEditorImpl({
  id,
  value,
  onChange,
  labelledBy,
  describedBy,
  invalid,
  disabled,
  placeholder,
  onImageUpload,
  imageMaxBytes,
  compact,
}: RichTextSurfaceProps) {
  // The editor reads its content and extensions once, when it is created;
  // later values reach it through the effects below.
  const [initialValue] = useState(value)
  const lastValue = useRef(initialValue)

  const extensions = useMemo(
    () => [
      StarterKit.configure({
        // h1 is the page title. h4 is not on the toolbar but kept when present.
        heading: { levels: [2, 3, 4] },
        // Registered below from their own packages.
        link: false,
        underline: false,
        // It appends an empty paragraph on the first click, which would mark a
        // form the user has not touched as changed.
        trailingNode: false,
      }),
      Underline,
      Link.configure({
        openOnClick: false,
        autolink: true,
        linkOnPaste: true,
        defaultProtocol: 'https',
        isAllowedUri: (url) => isSafeLinkHref(url),
      }),
      // Read from the editable area, so that a new placeholder needs no new editor.
      Placeholder.configure({
        placeholder: ({ editor: current }) => current.view.dom.getAttribute('aria-placeholder') ?? '',
      }),
      CourseMediaImage,
    ],
    [],
  )

  const editorProps = useMemo(
    () => ({
      attributes: {
        id,
        role: 'textbox',
        'aria-multiline': 'true',
        ...(labelledBy !== undefined ? { 'aria-labelledby': labelledBy } : {}),
        ...(describedBy !== undefined ? { 'aria-describedby': describedBy } : {}),
        ...(invalid ? { 'aria-invalid': 'true' } : {}),
        ...(disabled ? { 'aria-disabled': 'true' } : {}),
        ...(placeholder !== '' ? { 'aria-placeholder': placeholder } : {}),
        // safe-content: authors see the typography readers will see.
        class: compact ? 'safe-content rte-content rte-content--compact' : 'safe-content rte-content',
      },
    }),
    [id, labelledBy, describedBy, invalid, disabled, placeholder, compact],
  )

  const editor = useEditor({
    extensions,
    content: initialValue,
    editable: !disabled,
    // Its rules ship in richTextEditor.css instead of a runtime <style>.
    injectCSS: false,
    editorProps,
  })

  // Reports the user's edits. Content set below passes emitUpdate: false, so a
  // value that came from outside is never echoed back.
  useEffect(() => {
    const report = () => {
      const html = documentHtml(editor)
      lastValue.current = html
      onChange(html)
    }
    editor.on('update', report)
    return () => {
      editor.off('update', report)
    }
  }, [editor, onChange])

  // A value that is not the editor's own last report replaces the document.
  useEffect(() => {
    if (value !== lastValue.current) {
      lastValue.current = value
      editor.commands.setContent(value, { emitUpdate: false })
    }
  }, [editor, value])

  useEffect(() => {
    if (editor.isEditable === disabled) {
      editor.setEditable(!disabled, false)
    }
  }, [editor, disabled])

  return (
    <div
      className={cn(
        'rounded-sm border transition-colors',
        disabled ? 'bg-surface-muted' : 'bg-surface',
        invalid ? 'border-danger' : 'border-border',
        'has-[.ProseMirror-focused]:border-primary has-[.ProseMirror-focused]:outline-2 has-[.ProseMirror-focused]:outline-offset-0 has-[.ProseMirror-focused]:outline-primary',
      )}
    >
      <EditorToolbar
        editor={editor}
        editorId={id}
        disabled={disabled}
        onImageUpload={onImageUpload}
        imageMaxBytes={imageMaxBytes}
        compact={compact}
      />
      <EditorContent editor={editor} />
    </div>
  )
}
