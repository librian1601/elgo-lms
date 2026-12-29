import { QrCode } from 'lucide-react'
import { useCallback, useRef } from 'react'
import type { CSSProperties, KeyboardEvent, PointerEvent } from 'react'
import { cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { elementName, sampleText } from '../labels.ts'
import type { SampleValues } from '../labels.ts'
import type { CertificateElement, CertificateFontFamily, CertificateOrientation } from '../types.ts'
import {
  TEXT_LINE_HEIGHT,
  dragElement,
  fontSizeToPageWidthPct,
  nudgeElement,
  pageAspectRatio,
} from '../utils/certificateTemplate.ts'

/** Pixels the pointer must travel before a press becomes a drag. */
const DRAG_THRESHOLD = 3

/*
 * System faces whose widths are close to the Go fonts in the PDF, so that text
 * wraps at about the same place. The interface font is clearly narrower.
 */
const FONT_STYLES: Readonly<Record<CertificateFontFamily, CSSProperties>> = {
  sans: { fontFamily: '"Helvetica Neue", Arial, sans-serif' },
  sans_bold: { fontFamily: '"Helvetica Neue", Arial, sans-serif', fontWeight: 700 },
  mono: { fontFamily: 'var(--font-mono)' },
}

interface DragState {
  readonly pointerId: number
  readonly startX: number
  readonly startY: number
  readonly origin: CertificateElement
  moved: boolean
}

export interface CertificateCanvasProps {
  readonly orientation: CertificateOrientation
  readonly elements: readonly CertificateElement[]
  readonly selectedId: string | null
  readonly sample: SampleValues
  readonly background: Blob | undefined
  /** False while a background exists but is not loaded, so the frame does not flash. */
  readonly showFrame: boolean
  readonly onSelect: (id: string | null) => void
  readonly onChange: (element: CertificateElement) => void
}

function BackgroundImage({ blob }: { readonly blob: Blob }) {
  // The object URL lives exactly as long as the <img> that shows it.
  const attach = useCallback(
    (image: HTMLImageElement) => {
      const url = URL.createObjectURL(blob)
      image.src = url
      return () => URL.revokeObjectURL(url)
    },
    [blob],
  )
  return (
    <img
      ref={attach}
      alt=""
      draggable={false}
      className="pointer-events-none absolute inset-0 h-full w-full object-fill"
    />
  )
}

/** The double line the PDF draws when there is no background image. */
function Frame({ orientation }: { readonly orientation: CertificateOrientation }) {
  const width = orientation === 'landscape' ? 297 : 210
  const inset = (mm: number): CSSProperties => ({ inset: `${(mm / width) * 100}cqw` })
  return (
    <>
      <span
        aria-hidden="true"
        className="pointer-events-none absolute border-2 border-foreground"
        style={inset(9)}
      />
      <span
        aria-hidden="true"
        className="pointer-events-none absolute border border-foreground"
        style={inset(11.5)}
      />
    </>
  )
}

/**
 * The certificate page to scale. Elements are placed in percentages of the page
 * and text is sized in container units, so the picture is the same at any width.
 */
export function CertificateCanvas({
  orientation,
  elements,
  selectedId,
  sample,
  background,
  showFrame,
  onSelect,
  onChange,
}: CertificateCanvasProps) {
  const { t, formatNumber } = useI18n()
  const pageRef = useRef<HTMLDivElement>(null)
  const dragRef = useRef<DragState | null>(null)

  const startDrag = (event: PointerEvent<HTMLButtonElement>, element: CertificateElement): void => {
    if (event.button !== 0) {
      return
    }
    event.currentTarget.setPointerCapture(event.pointerId)
    onSelect(element.id)
    dragRef.current = {
      pointerId: event.pointerId,
      startX: event.clientX,
      startY: event.clientY,
      origin: element,
      moved: false,
    }
  }

  const drag = (event: PointerEvent<HTMLButtonElement>): void => {
    const state = dragRef.current
    const page = pageRef.current
    if (state === null || page === null || state.pointerId !== event.pointerId) {
      return
    }
    const deltaX = event.clientX - state.startX
    const deltaY = event.clientY - state.startY
    if (!state.moved && Math.hypot(deltaX, deltaY) < DRAG_THRESHOLD) {
      return
    }
    state.moved = true
    onChange(dragElement(state.origin, deltaX, deltaY, page.getBoundingClientRect()))
  }

  const endDrag = (event: PointerEvent<HTMLButtonElement>): void => {
    if (dragRef.current?.pointerId === event.pointerId) {
      dragRef.current = null
    }
  }

  const nudge = (event: KeyboardEvent<HTMLButtonElement>, element: CertificateElement): void => {
    const moved = nudgeElement(element, event.key, event.shiftKey)
    if (moved !== null) {
      event.preventDefault()
      onChange(moved)
    }
  }

  return (
    // The page is paper: white with the light tokens in both color modes, like the PDF.
    <div
      ref={pageRef}
      data-theme="light"
      role="group"
      aria-label={t('certificates.editor.canvasAria')}
      onPointerDown={(event) => {
        if (event.target === event.currentTarget) {
          onSelect(null)
        }
      }}
      className={cn(
        'relative mx-auto w-full overflow-hidden border border-border bg-package-canvas text-foreground shadow-card select-none',
        orientation === 'portrait' && 'max-w-xl',
      )}
      style={{ aspectRatio: pageAspectRatio(orientation), containerType: 'inline-size' }}
    >
      {background !== undefined ? (
        <BackgroundImage blob={background} />
      ) : (
        showFrame && <Frame orientation={orientation} />
      )}
      {elements.map((element) => {
        const selected = element.id === selectedId
        if (!element.visible && !selected) {
          return null
        }
        const isQr = element.key === '{{qr_code}}'
        return (
          <button
            key={element.id}
            type="button"
            aria-pressed={selected}
            aria-label={t('certificates.editor.elementAria', {
              name: elementName(element, t),
              x: formatNumber(element.x_pct),
              y: formatNumber(element.y_pct),
            })}
            onPointerDown={(event) => startDrag(event, element)}
            onPointerMove={drag}
            onPointerUp={endDrag}
            onPointerCancel={endDrag}
            onFocus={() => onSelect(element.id)}
            onKeyDown={(event) => nudge(event, element)}
            className={cn(
              'absolute flex cursor-move touch-none items-start outline-offset-0',
              selected
                ? 'z-10 outline-2 outline-primary'
                : 'outline-1 outline-transparent outline-dashed hover:outline-text-muted',
              !element.visible && 'opacity-40',
            )}
            style={{
              left: `${element.x_pct}%`,
              top: `${element.y_pct}%`,
              width: `${element.width_pct}%`,
              ...(isQr ? { aspectRatio: 1 } : { minHeight: `${element.height_pct}%` }),
            }}
          >
            {isQr ? (
              <QrCode className="h-full w-full" strokeWidth={1.25} aria-hidden="true" />
            ) : (
              <span
                translate="no"
                className="block w-full break-words whitespace-pre-wrap"
                style={{
                  ...FONT_STYLES[element.font_family],
                  color: element.color,
                  fontSize: `${fontSizeToPageWidthPct(element.font_size, orientation)}cqw`,
                  lineHeight: TEXT_LINE_HEIGHT,
                  textAlign: element.align,
                }}
              >
                {sampleText(element, sample, t)}
              </span>
            )}
          </button>
        )
      })}
    </div>
  )
}
