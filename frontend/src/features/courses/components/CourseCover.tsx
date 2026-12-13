import { useState } from 'react'
import { cn } from '../../../components/ui/cn.ts'
import { useCourseImageSrc } from '../hooks/useCourseImageSrc.ts'

export type CourseCoverVariant = 'card' | 'banner'

export interface CourseCoverProps {
  readonly seed: string
  readonly code?: string
  readonly imageUrl?: string
  readonly isOpen?: boolean
  readonly alt?: string
  readonly variant?: CourseCoverVariant
  readonly className?: string
}

interface CoverTone {
  readonly bg: string
  readonly primary: string
  readonly secondary: string
}

const DEFAULT_TONE: CoverTone = {
  bg: 'var(--color-activity-page-bg)',
  primary: 'var(--color-primary)',
  secondary: 'var(--color-accent)',
}

const COVER_TONES: readonly CoverTone[] = [
  DEFAULT_TONE,
  {
    bg: 'var(--color-activity-assignment-bg)',
    primary: 'var(--color-activity-assignment-fg)',
    secondary: 'var(--color-primary)',
  },
  {
    bg: 'var(--color-activity-resource-bg)',
    primary: 'var(--color-activity-resource-fg)',
    secondary: 'var(--color-accent)',
  },
  {
    bg: 'var(--color-activity-quiz-bg)',
    primary: 'var(--color-activity-quiz-fg)',
    secondary: 'var(--color-primary)',
  },
  {
    bg: 'var(--color-surface-muted)',
    primary: 'var(--color-primary)',
    secondary: 'var(--color-accent)',
  },
]

const PATTERN_COUNT = 6

/** FNV-1a 32-bit hash for stable deterministic visuals per course. */
function hashSeed(input: string): number {
  let hash = 2166136261
  for (let i = 0; i < input.length; i += 1) {
    hash ^= input.charCodeAt(i)
    hash = Math.imul(hash, 16777619)
  }
  return hash >>> 0
}

function PatternArt({ pattern, tone }: { readonly pattern: number; readonly tone: CoverTone }) {
  switch (pattern) {
    case 0:
      // Contour topography
      return (
        <g fill="none" strokeLinecap="round">
          <path
            d="M-16 118c48-34 94-12 146-40s98-58 176-34 78 52 110 38"
            stroke={tone.primary}
            strokeOpacity="0.22"
            strokeWidth="1.5"
          />
          <path
            d="M-10 92c54-26 102-8 156-34s92-48 168-22 76 44 106 32"
            stroke={tone.primary}
            strokeOpacity="0.16"
            strokeWidth="1.5"
          />
          <path
            d="M0 142c58-28 112-10 164-38s96-46 164-24 68 38 96 28"
            stroke={tone.secondary}
            strokeOpacity="0.24"
            strokeWidth="1.5"
          />
          <circle cx="318" cy="46" r="22" fill={tone.secondary} fillOpacity="0.18" />
          <circle cx="318" cy="46" r="6" fill={tone.secondary} fillOpacity="0.55" />
        </g>
      )
    case 1:
      // Architectural studio grid
      return (
        <g fill="none">
          <path
            d="M64 0v140M128 0v140M192 0v140M256 0v140M320 0v140M0 36h400M0 72h400M0 108h400"
            stroke={tone.primary}
            strokeOpacity="0.12"
            strokeWidth="1"
          />
          <rect
            x="256"
            y="36"
            width="64"
            height="36"
            fill={tone.primary}
            fillOpacity="0.12"
          />
          <rect
            x="192"
            y="72"
            width="64"
            height="36"
            fill={tone.secondary}
            fillOpacity="0.18"
          />
          <circle
            cx="320"
            cy="72"
            r="26"
            stroke={tone.primary}
            strokeOpacity="0.28"
            strokeWidth="1.5"
          />
          <circle cx="192" cy="72" r="4" fill={tone.secondary} fillOpacity="0.6" />
        </g>
      )
    case 2:
      // Editorial layered arcs
      return (
        <g fill="none">
          <circle cx="332" cy="126" r="96" fill={tone.primary} fillOpacity="0.11" />
          <circle
            cx="332"
            cy="126"
            r="68"
            stroke={tone.primary}
            strokeOpacity="0.26"
            strokeWidth="1.5"
          />
          <circle cx="332" cy="126" r="40" fill={tone.secondary} fillOpacity="0.2" />
          <path
            d="M28 112a68 68 0 0 1 136 0"
            stroke={tone.primary}
            strokeOpacity="0.2"
            strokeWidth="1.5"
          />
          <path
            d="M52 112a44 44 0 0 1 88 0"
            stroke={tone.secondary}
            strokeOpacity="0.3"
            strokeWidth="1.5"
          />
        </g>
      )
    case 3:
      // Minimal parallel waves
      return (
        <g fill="none" strokeLinecap="round">
          <path
            d="M-20 44q55-22 110 0t110 0 110 0 110 0"
            stroke={tone.primary}
            strokeOpacity="0.16"
            strokeWidth="1.5"
          />
          <path
            d="M-20 68q55-22 110 0t110 0 110 0 110 0"
            stroke={tone.primary}
            strokeOpacity="0.24"
            strokeWidth="1.5"
          />
          <path
            d="M-20 92q55-22 110 0t110 0 110 0 110 0"
            stroke={tone.secondary}
            strokeOpacity="0.3"
            strokeWidth="1.5"
          />
          <path
            d="M-20 116q55-22 110 0t110 0 110 0 110 0"
            stroke={tone.primary}
            strokeOpacity="0.14"
            strokeWidth="1.5"
          />
          <circle cx="90" cy="44" r="5" fill={tone.secondary} fillOpacity="0.6" />
          <circle cx="310" cy="92" r="7" fill={tone.primary} fillOpacity="0.26" />
        </g>
      )
    case 4:
      // Drafting diagonal & botanical stem
      return (
        <g fill="none" strokeLinecap="round">
          <path
            d="M210 140L320 18M244 140L354 18M278 140L388 18"
            stroke={tone.primary}
            strokeOpacity="0.15"
            strokeWidth="1.5"
          />
          <path
            d="M300 132c0-44 16-74 44-96"
            stroke={tone.primary}
            strokeOpacity="0.32"
            strokeWidth="1.5"
          />
          <ellipse
            cx="322"
            cy="72"
            rx="18"
            ry="8"
            transform="rotate(-32 322 72)"
            fill={tone.primary}
            fillOpacity="0.18"
          />
          <ellipse
            cx="306"
            cy="96"
            rx="16"
            ry="7"
            transform="rotate(24 306 96)"
            fill={tone.secondary}
            fillOpacity="0.24"
          />
          <circle cx="348" cy="36" r="14" fill={tone.secondary} fillOpacity="0.22" />
        </g>
      )
    default:
      // Open folio geometric planes
      return (
        <g fill="none" strokeLinejoin="round">
          <path
            d="M224 28l74 14v84l-74-14V28Z"
            fill={tone.primary}
            fillOpacity="0.1"
            stroke={tone.primary}
            strokeOpacity="0.25"
            strokeWidth="1.4"
          />
          <path
            d="M372 28l-74 14v84l74-14V28Z"
            fill={tone.secondary}
            fillOpacity="0.14"
            stroke={tone.primary}
            strokeOpacity="0.25"
            strokeWidth="1.4"
          />
          <path d="M242 54l38 7M242 70l34 6M242 86l28 5" stroke={tone.primary} strokeOpacity="0.28" strokeWidth="1.4" strokeLinecap="round" />
          <path d="M354 54l-38 7M354 70l-30 6" stroke={tone.secondary} strokeOpacity="0.4" strokeWidth="1.4" strokeLinecap="round" />
          <circle cx="88" cy="48" r="24" fill={tone.primary} fillOpacity="0.08" />
        </g>
      )
  }
}

export function CourseCover({
  seed,
  code,
  imageUrl,
  isOpen = true,
  alt = '',
  variant = 'card',
  className,
}: CourseCoverProps) {
  const hash = hashSeed(seed)
  const pattern = hash % PATTERN_COUNT
  const tone = COVER_TONES[(hash >>> 4) % COVER_TONES.length] ?? DEFAULT_TONE
  const resolvedSrc = useCourseImageSrc(imageUrl, isOpen)
  const [failedSrc, setFailedSrc] = useState<string | null>(null)
  const showImage = resolvedSrc !== undefined && failedSrc !== resolvedSrc

  return (
    <div
      className={cn(
        'relative w-full overflow-hidden border-b border-border select-none',
        variant === 'banner' ? 'h-32 sm:h-40' : 'h-32',
        className,
      )}
      style={{ backgroundColor: tone.bg }}
    >
      {showImage ? (
        <img
          src={resolvedSrc}
          alt={alt}
          loading="lazy"
          decoding="async"
          onError={() => setFailedSrc(resolvedSrc)}
          className="h-full w-full object-cover"
        />
      ) : (
        <svg
          viewBox="0 0 400 140"
          preserveAspectRatio="xMidYMid slice"
          aria-hidden="true"
          focusable="false"
          className="h-full w-full"
        >
          <PatternArt pattern={pattern} tone={tone} />
        </svg>
      )}

      {code !== undefined && code !== '' && (
        <span
          translate="no"
          className="absolute start-3.5 bottom-3 inline-flex items-center rounded-sm border border-border bg-surface/90 px-2 py-0.5 font-mono text-xs font-medium tabular-nums text-foreground backdrop-blur-xs"
        >
          {code}
        </span>
      )}
    </div>
  )
}
