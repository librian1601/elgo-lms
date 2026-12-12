import { useEditorState } from '@tiptap/react'
import type { Editor } from '@tiptap/react'
import {
  Code,
  Heading2,
  Heading3,
  Italic,
  Link as LinkIcon,
  List,
  ListOrdered,
  Redo2,
  SquareCode,
  Strikethrough,
  TextQuote,
  Underline,
  Undo2,
} from 'lucide-react'
import { useState } from 'react'
import type { KeyboardEvent, ReactNode } from 'react'
import { useI18n } from '../../core/i18n/index.ts'
import { Button } from '../ui/Button.tsx'
import { cn } from '../ui/cn.ts'
import { Input } from '../ui/Input.tsx'
import { normalizeLinkUrl } from './linkUrl.ts'

interface Tool {
  readonly key: string
  readonly label: string
  readonly icon: ReactNode
  /** Set for toggles: whether the mark or block is on at the selection. */
  readonly pressed?: boolean
  readonly disabled?: boolean
  readonly run: () => void
}

const TOOL_CLASS = cn(
  'inline-flex h-8 w-8 shrink-0 cursor-pointer items-center justify-center rounded-sm text-text-muted transition-colors',
  'hover:bg-surface-muted hover:text-foreground',
  'aria-pressed:bg-surface-muted aria-pressed:text-primary',
  'focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-primary',
  'disabled:cursor-not-allowed disabled:opacity-40 disabled:hover:bg-transparent',
)

const ICON_CLASS = 'h-4 w-4'

export interface EditorToolbarProps {
  readonly editor: Editor
  /** Id of the editable area the toolbar formats. */
  readonly editorId: string
  readonly disabled: boolean
}

/**
 * The formatting bar above the editor. It is one tab stop: the arrow keys,
 * Home and End move between its buttons (WAI-ARIA toolbar pattern).
 */
export function EditorToolbar({ editor, editorId, disabled }: EditorToolbarProps) {
  const { t } = useI18n()
  const state = useEditorState({
    editor,
    selector: ({ editor: current }) => ({
      bold: current.isActive('bold'),
      italic: current.isActive('italic'),
      underline: current.isActive('underline'),
      strike: current.isActive('strike'),
      heading2: current.isActive('heading', { level: 2 }),
      heading3: current.isActive('heading', { level: 3 }),
      bulletList: current.isActive('bulletList'),
      orderedList: current.isActive('orderedList'),
      blockquote: current.isActive('blockquote'),
      code: current.isActive('code'),
      codeBlock: current.isActive('codeBlock'),
      link: current.isActive('link'),
      canUndo: current.can().undo(),
      canRedo: current.can().redo(),
    }),
  })
  const [focusKey, setFocusKey] = useState('bold')
  const [linkOpen, setLinkOpen] = useState(false)

  const chain = () => editor.chain().focus()

  const groups: readonly (readonly Tool[])[] = [
    [
      {
        key: 'bold',
        label: t('editor.bold'),
        // Lucide has no bold glyph; a bold letter reads the same.
        icon: (
          <span aria-hidden="true" className="text-sm leading-none font-bold">
            B
          </span>
        ),
        pressed: state.bold,
        run: () => chain().toggleBold().run(),
      },
      {
        key: 'italic',
        label: t('editor.italic'),
        icon: <Italic className={ICON_CLASS} aria-hidden="true" />,
        pressed: state.italic,
        run: () => chain().toggleItalic().run(),
      },
      {
        key: 'underline',
        label: t('editor.underline'),
        icon: <Underline className={ICON_CLASS} aria-hidden="true" />,
        pressed: state.underline,
        run: () => chain().toggleUnderline().run(),
      },
      {
        key: 'strike',
        label: t('editor.strike'),
        icon: <Strikethrough className={ICON_CLASS} aria-hidden="true" />,
        pressed: state.strike,
        run: () => chain().toggleStrike().run(),
      },
    ],
    [
      {
        key: 'heading2',
        label: t('editor.heading2'),
        icon: <Heading2 className={ICON_CLASS} aria-hidden="true" />,
        pressed: state.heading2,
        run: () => chain().toggleHeading({ level: 2 }).run(),
      },
      {
        key: 'heading3',
        label: t('editor.heading3'),
        icon: <Heading3 className={ICON_CLASS} aria-hidden="true" />,
        pressed: state.heading3,
        run: () => chain().toggleHeading({ level: 3 }).run(),
      },
    ],
    [
      {
        key: 'bulletList',
        label: t('editor.bulletList'),
        icon: <List className={ICON_CLASS} aria-hidden="true" />,
        pressed: state.bulletList,
        run: () => chain().toggleBulletList().run(),
      },
      {
        key: 'orderedList',
        label: t('editor.orderedList'),
        icon: <ListOrdered className={ICON_CLASS} aria-hidden="true" />,
        pressed: state.orderedList,
        run: () => chain().toggleOrderedList().run(),
      },
      {
        key: 'blockquote',
        label: t('editor.blockquote'),
        icon: <TextQuote className={ICON_CLASS} aria-hidden="true" />,
        pressed: state.blockquote,
        run: () => chain().toggleBlockquote().run(),
      },
    ],
    [
      {
        key: 'code',
        label: t('editor.code'),
        icon: <Code className={ICON_CLASS} aria-hidden="true" />,
        pressed: state.code,
        run: () => chain().toggleCode().run(),
      },
      {
        key: 'codeBlock',
        label: t('editor.codeBlock'),
        icon: <SquareCode className={ICON_CLASS} aria-hidden="true" />,
        pressed: state.codeBlock,
        run: () => chain().toggleCodeBlock().run(),
      },
      {
        key: 'link',
        label: t('editor.link'),
        icon: <LinkIcon className={ICON_CLASS} aria-hidden="true" />,
        pressed: state.link || linkOpen,
        run: () => setLinkOpen((open) => !open),
      },
    ],
    [
      {
        key: 'undo',
        label: t('editor.undo'),
        icon: <Undo2 className={ICON_CLASS} aria-hidden="true" />,
        disabled: !state.canUndo,
        run: () => chain().undo().run(),
      },
      {
        key: 'redo',
        label: t('editor.redo'),
        icon: <Redo2 className={ICON_CLASS} aria-hidden="true" />,
        disabled: !state.canRedo,
        run: () => chain().redo().run(),
      },
    ],
  ]

  const enabled = (tool: Tool) => !disabled && tool.disabled !== true
  const tools = groups.flat()
  // The one button Tab reaches: the last one used, unless it is disabled now.
  const tabStop =
    tools.find((tool) => tool.key === focusKey && enabled(tool))?.key ?? tools.find(enabled)?.key

  return (
    <>
      <div
        role="toolbar"
        aria-label={t('editor.toolbar')}
        aria-controls={editorId}
        className="flex flex-wrap items-center gap-0.5 border-b border-border px-1.5 py-1"
        onKeyDown={moveFocus}
      >
        {groups.map((group, index) => (
          <div key={group[0]?.key ?? index} className="flex items-center gap-0.5">
            {index > 0 && (
              <span role="separator" aria-orientation="vertical" className="mx-1 h-5 w-px bg-border" />
            )}
            {group.map((tool) => (
              <button
                key={tool.key}
                type="button"
                data-tool=""
                className={TOOL_CLASS}
                aria-label={tool.label}
                title={tool.label}
                aria-pressed={tool.pressed}
                disabled={!enabled(tool)}
                tabIndex={tool.key === tabStop ? 0 : -1}
                onFocus={() => setFocusKey(tool.key)}
                // Keeps the caret and selection in the document while clicking.
                onMouseDown={(event) => event.preventDefault()}
                onClick={tool.run}
              >
                {tool.icon}
              </button>
            ))}
          </div>
        ))}
      </div>
      {linkOpen && !disabled && (
        <LinkBar editor={editor} hasLink={state.link} onClose={() => setLinkOpen(false)} />
      )}
    </>
  )
}

function moveFocus(event: KeyboardEvent<HTMLDivElement>) {
  const buttons = Array.from(
    event.currentTarget.querySelectorAll<HTMLButtonElement>('button[data-tool]:not(:disabled)'),
  )
  const current = buttons.findIndex((button) => button === event.target)
  if (current < 0) {
    return
  }
  const rtl = getComputedStyle(event.currentTarget).direction === 'rtl'
  const forward = rtl ? 'ArrowLeft' : 'ArrowRight'
  const backward = rtl ? 'ArrowRight' : 'ArrowLeft'
  let next: number
  switch (event.key) {
    case forward:
      next = (current + 1) % buttons.length
      break
    case backward:
      next = (current - 1 + buttons.length) % buttons.length
      break
    case 'Home':
      next = 0
      break
    case 'End':
      next = buttons.length - 1
      break
    default:
      return
  }
  event.preventDefault()
  buttons[next]?.focus()
}

interface LinkBarProps {
  readonly editor: Editor
  readonly hasLink: boolean
  readonly onClose: () => void
}

/**
 * Sets the link of the selection. Not a <form>: the editor usually sits inside
 * one, so Enter and Escape are handled here and never submit the page.
 */
function LinkBar({ editor, hasLink, onClose }: LinkBarProps) {
  const { t } = useI18n()
  const [draft, setDraft] = useState(() => {
    const href: unknown = editor.getAttributes('link')['href']
    return typeof href === 'string' ? href : ''
  })
  const [error, setError] = useState<string>()

  const close = () => {
    onClose()
    editor.commands.focus()
  }

  const apply = () => {
    const href = normalizeLinkUrl(draft)
    if (href === null) {
      setError(t('editor.linkInvalid'))
      return
    }
    if (editor.state.selection.empty && !editor.isActive('link')) {
      // Nothing selected: the address itself becomes the link text.
      editor
        .chain()
        .focus()
        .insertContent({ type: 'text', text: draft.trim(), marks: [{ type: 'link', attrs: { href } }] })
        .run()
    } else {
      editor.chain().focus().extendMarkRange('link').setLink({ href }).run()
    }
    onClose()
  }

  const remove = () => {
    editor.chain().focus().extendMarkRange('link').unsetLink().run()
    onClose()
  }

  return (
    <div className="flex flex-wrap items-start gap-2 border-b border-border px-3 py-2.5">
      <div className="min-w-56 flex-1">
        <Input
          label={t('editor.linkUrl')}
          // Not type="url": the browser would then validate it when the page's
          // own form is submitted. normalizeLinkUrl checks it instead.
          type="text"
          inputMode="url"
          value={draft}
          onChange={(event) => {
            setDraft(event.target.value)
            setError(undefined)
          }}
          onKeyDown={(event) => {
            if (event.key === 'Enter') {
              event.preventDefault()
              apply()
            } else if (event.key === 'Escape') {
              event.preventDefault()
              close()
            }
          }}
          placeholder={t('editor.linkPlaceholder')}
          error={error}
          maxLength={2048}
          autoComplete="off"
          spellCheck={false}
          autoFocus
        />
      </div>
      <div className="flex items-center gap-2 pt-6">
        <Button variant="primary" size="sm" onClick={apply}>
          {t('editor.linkApply')}
        </Button>
        {hasLink && (
          <Button variant="ghost-danger" size="sm" onClick={remove}>
            {t('editor.linkRemove')}
          </Button>
        )}
        <Button variant="ghost" size="sm" onClick={close}>
          {t('common.cancel')}
        </Button>
      </div>
    </div>
  )
}
