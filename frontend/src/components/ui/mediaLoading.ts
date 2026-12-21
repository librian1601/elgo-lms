/*
 * Loading states of images inside sanitized content (SafeContent): a skeleton
 * while an image loads, the image once it has, and a reload button when it
 * fails, without reloading the page.
 *
 * The sanitized HTML is not React's to render, so the states live on DOM
 * nodes made here. Everything added is built with createElement and
 * textContent, never from markup, and only the application's own classes are
 * set: nothing from the content reaches an attribute or a handler.
 *
 * The state functions are plain, so that Node tests can load this module; the
 * DOM is touched only when trackImage runs.
 */
import { buttonClassName } from './buttonStyles.ts'
import { cn } from './cn.ts'

export type MediaState = 'loading' | 'loaded' | 'error'

export type MediaEvent =
  /** The image element fired load. */
  | 'load'
  /** The image element fired error, or its authorized download failed. */
  | 'error'
  /** The participant asked to load it again. */
  | 'retry'

/** What an image element says about itself when tracking begins. */
export interface ImageSnapshot {
  readonly complete: boolean
  readonly naturalWidth: number
  readonly hasSource: boolean
  /** Its real source is still being fetched (authorized course media). */
  readonly pending: boolean
}

export function initialMediaState(image: ImageSnapshot): MediaState {
  // An image that already shows something stays shown, even while a fresh
  // copy downloads (a token refresh fetches course media again).
  if (image.complete && image.naturalWidth > 0) {
    return 'loaded'
  }
  if (image.pending || !image.hasSource) {
    return 'loading'
  }
  return image.complete ? 'error' : 'loading'
}

export function nextMediaState(state: MediaState, event: MediaEvent): MediaState {
  switch (event) {
    case 'load':
      return 'loaded'
    case 'error':
      // A good image on screen is not taken away by a failed refresh.
      return state === 'loaded' ? 'loaded' : 'error'
    case 'retry':
      return 'loading'
  }
}

export interface MediaLabels {
  readonly loading: string
  readonly failed: string
  readonly retry: string
}

export interface TrackImageOptions {
  readonly labels: MediaLabels
  /** The real source is still being fetched; errors of the placeholder source are ignored. */
  readonly pending: boolean
  /** Loads the image again; resolves when a new source is set, rejects when it cannot be. */
  readonly reload: () => Promise<void>
}

export interface ImageTracker {
  /** The authorized download of the real source finished, or failed. */
  settle(outcome: 'ready' | 'failed'): void
  /** Takes the image back out of its frame and removes the listeners. */
  destroy(): void
}

// No line height of its own, so the frame is as tall as the image it holds.
const FRAME = 'safe-media relative inline-block max-w-full align-middle leading-0'
// While loading or failed, a frame without a size of its own keeps room for
// the image, so the text around it does not jump when it arrives.
const FRAME_EMPTY = 'min-h-28 min-w-48'
const SKELETON = cn(
  'absolute inset-0 flex items-center justify-center overflow-hidden rounded-sm',
  'border border-border bg-surface-muted px-3 text-xs leading-normal text-text-muted',
  'animate-pulse motion-reduce:animate-none',
)
const FAILED = cn(
  'absolute inset-0 flex flex-col items-center justify-center gap-2 overflow-hidden rounded-sm',
  'border border-border bg-surface-muted px-3 py-2 text-center text-xs leading-normal text-text-muted',
)
const IMAGE_HIDDEN = 'opacity-0'
const IMAGE_FADE = 'transition-opacity duration-200 motion-reduce:transition-none'

function hasSizeHint(img: HTMLImageElement): boolean {
  return img.getAttribute('width') !== null && img.getAttribute('height') !== null
}

/**
 * Puts an image of sanitized content in a frame that shows its loading state.
 * Call destroy before the content changes or the component unmounts.
 */
export function trackImage(img: HTMLImageElement, options: TrackImageOptions): ImageTracker {
  const { labels } = options
  let pending = options.pending
  let state = initialMediaState({
    complete: img.complete,
    naturalWidth: img.naturalWidth,
    hasSource: (img.getAttribute('src') ?? '') !== '',
    pending,
  })

  const frame = document.createElement('span')
  frame.className = FRAME
  const skeleton = document.createElement('span')
  skeleton.className = SKELETON
  skeleton.textContent = labels.loading
  const failed = document.createElement('span')
  failed.className = FAILED
  const failedText = document.createElement('span')
  failedText.textContent = labels.failed
  const retry = document.createElement('button')
  retry.type = 'button'
  retry.className = buttonClassName('secondary', 'sm')
  retry.textContent = labels.retry
  failed.append(failedText, retry)

  img.replaceWith(frame)
  frame.append(img, skeleton, failed)
  img.classList.add(...IMAGE_FADE.split(' '))

  const render = () => {
    frame.dataset.mediaState = state
    frame.setAttribute('aria-busy', state === 'loading' ? 'true' : 'false')
    const empty = state !== 'loaded' && (state === 'error' || !hasSizeHint(img))
    for (const name of FRAME_EMPTY.split(' ')) {
      frame.classList.toggle(name, empty)
    }
    img.classList.toggle(IMAGE_HIDDEN, state !== 'loaded')
    skeleton.hidden = state !== 'loading'
    failed.hidden = state !== 'error'
  }

  const apply = (event: MediaEvent) => {
    state = nextMediaState(state, event)
    render()
  }

  const onLoad = () => {
    pending = false
    apply('load')
  }
  const onError = () => {
    // While the authorized copy downloads, the plain source may fail: ignore it.
    if (!pending) {
      apply('error')
    }
  }
  const onRetry = (event: MouseEvent) => {
    // Inside an answer option, the click must not choose the option.
    event.preventDefault()
    event.stopPropagation()
    pending = true
    apply('retry')
    options.reload().then(
      () => {
        pending = false
      },
      () => {
        pending = false
        apply('error')
      },
    )
  }

  img.addEventListener('load', onLoad)
  img.addEventListener('error', onError)
  retry.addEventListener('click', onRetry)
  render()

  return {
    settle(outcome) {
      pending = false
      if (outcome === 'failed') {
        apply('error')
      } else if (img.complete && img.naturalWidth > 0) {
        apply('load')
      }
    },
    destroy() {
      img.removeEventListener('load', onLoad)
      img.removeEventListener('error', onError)
      retry.removeEventListener('click', onRetry)
      img.classList.remove(IMAGE_HIDDEN, ...IMAGE_FADE.split(' '))
      if (frame.isConnected) {
        frame.replaceWith(img)
      }
    },
  }
}

/** Points an image at its source again, so that a failed load is retried. */
export function reloadSource(img: HTMLImageElement): Promise<void> {
  const src = img.getAttribute('src')
  if (src === null || src === '') {
    return Promise.reject(new Error('the image has no source'))
  }
  img.removeAttribute('src')
  img.setAttribute('src', src)
  return Promise.resolve()
}
