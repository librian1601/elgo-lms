/*
 * The addresses a home page may use, by the same rules as the server
 * (modules/site/homepage_urls.go). The server decides what is stored; this
 * keeps a page from ever using another address, and lets the editor show a
 * problem or a video before anything is saved.
 */

const MAX_URL_LENGTH = 500
export const HOMEPAGE_MEDIA_PATH = '/api/v1/portal/homepage/media/'

const ANCHOR = /^#[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/
const MEDIA_FILE = /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}\.(?:png|jpg|webp)$/
const YOUTUBE_ID = /^[A-Za-z0-9_-]{11}$/
const VIMEO_ID = /^[0-9]{1,12}$/
const VIMEO_HASH = /^[0-9a-f]{6,40}$/

const YOUTUBE_PLAYER = 'https://www.youtube-nocookie.com/embed/'
const VIMEO_PLAYER = 'https://player.vimeo.com/video/'
const YOUTUBE_HOSTS = [
  'youtube.com',
  'www.youtube.com',
  'm.youtube.com',
  'youtube-nocookie.com',
  'www.youtube-nocookie.com',
]

export type HomepageHref =
  | { readonly kind: 'internal' | 'anchor' | 'external'; readonly href: string }
  | null

/** Browsers drop tabs and line breaks from a URL, and read a backslash as a slash. */
function hasUnsafeCharacters(raw: string): boolean {
  return /[\s\\\p{Cc}]/u.test(raw) || raw.length > MAX_URL_LENGTH
}

function parseWebUrl(raw: string): URL | null {
  if (hasUnsafeCharacters(raw) || !/^https?:\/\//i.test(raw)) {
    return null
  }
  try {
    const url = new URL(raw)
    return url.username !== '' || url.password !== '' ? null : url
  } catch {
    return null
  }
}

function isPortalPath(raw: string): boolean {
  if (hasUnsafeCharacters(raw) || !raw.startsWith('/')) {
    return false
  }
  const [path = ''] = raw.split(/[?#]/)
  try {
    const segments = decodeURIComponent(path).split('/').slice(1, -1)
    const last = decodeURIComponent(path).split('/').at(-1)
    return [...segments, last].every((part) => part !== '.' && part !== '..') && !segments.includes('')
  } catch {
    return false
  }
}

/** Where a link leads, or null if it must not be one. */
export function parseHref(raw: string): HomepageHref {
  const href = raw.trim()
  if (href.startsWith('#')) {
    return ANCHOR.test(href) ? { kind: 'anchor', href } : null
  }
  if (href.startsWith('/')) {
    return isPortalPath(href) ? { kind: 'internal', href } : null
  }
  return parseWebUrl(href) === null ? null : { kind: 'external', href }
}

/** The address to load an image from, or null. `origin` is where the API is. */
export function mediaSource(raw: string, origin: string): string | null {
  const url = raw.trim()
  if (url.startsWith(HOMEPAGE_MEDIA_PATH)) {
    return MEDIA_FILE.test(url.slice(HOMEPAGE_MEDIA_PATH.length)) ? `${origin}${url}` : null
  }
  return parseWebUrl(url)?.protocol === 'https:' ? url : null
}

function youTubeEmbed(id: string | undefined): string | null {
  return id !== undefined && YOUTUBE_ID.test(id) ? `${YOUTUBE_PLAYER}${id}` : null
}

function vimeoEmbed(id: string | undefined, hash: string | null | undefined): string | null {
  if (id === undefined || !VIMEO_ID.test(id)) {
    return null
  }
  if (hash === null || hash === undefined || hash === '') {
    return `${VIMEO_PLAYER}${id}`
  }
  return VIMEO_HASH.test(hash) ? `${VIMEO_PLAYER}${id}?h=${hash}` : null
}

/**
 * The player of a YouTube or Vimeo video, whichever way its address was copied,
 * or null for any other address. Only the video's id is kept.
 */
export function videoEmbedUrl(raw: string): string | null {
  const url = parseWebUrl(raw.trim())
  if (url === null || url.port !== '') {
    return null
  }
  const [first, second, ...rest] = url.pathname.replace(/^\/+|\/+$/g, '').split('/')
  if (rest.length > 0) {
    return null
  }
  if (url.hostname === 'youtu.be') {
    return second === undefined ? youTubeEmbed(first) : null
  }
  if (YOUTUBE_HOSTS.includes(url.hostname)) {
    if (first === 'watch' && second === undefined) {
      return youTubeEmbed(url.searchParams.get('v') ?? undefined)
    }
    return first === 'embed' || first === 'shorts' || first === 'live' ? youTubeEmbed(second) : null
  }
  if (url.hostname === 'vimeo.com' || url.hostname === 'www.vimeo.com') {
    return vimeoEmbed(first, second ?? url.searchParams.get('h'))
  }
  if (url.hostname === 'player.vimeo.com' && first === 'video') {
    return vimeoEmbed(second, url.searchParams.get('h'))
  }
  return null
}
