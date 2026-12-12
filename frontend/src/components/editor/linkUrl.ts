/*
 * Link targets the editor accepts. They match what the server keeps
 * (backend/internal/platform/sanitize): absolute http and https URLs and mailto
 * addresses. Anything else, javascript: and data: included, never becomes a
 * link, so the author sees it refused instead of silently dropped on save.
 */

const SCHEMES = new Set(['http:', 'https:', 'mailto:'])

// A scheme is letters before a colon that is not followed by a port number,
// so that "example.com:8080" still counts as a bare host.
const HAS_SCHEME = /^[a-z][a-z0-9+.-]*:(?!\d)/i
const BARE_EMAIL = /^[^\s@/:]+@[^\s@/:]+\.[^\s@/:]+$/
const CONTROL = /\p{Cc}/u

/** Whether an href is a link target the server keeps. */
export function isSafeLinkHref(href: string): boolean {
  if (CONTROL.test(href)) {
    return false
  }
  let url: URL
  try {
    url = new URL(href)
  } catch {
    return false
  }
  if (!SCHEMES.has(url.protocol)) {
    return false
  }
  if (url.protocol === 'mailto:') {
    return url.pathname !== ''
  }
  // A user name can hide the real destination (https://bank.com@evil.test).
  return url.hostname !== '' && url.username === '' && url.password === ''
}

/**
 * Turns what an author typed into a link target, or null when it cannot be
 * one. A bare address gets mailto:, a bare host gets https://.
 */
export function normalizeLinkUrl(input: string): string | null {
  const trimmed = input.trim()
  if (trimmed === '') {
    return null
  }
  let candidate = trimmed
  if (!HAS_SCHEME.test(trimmed)) {
    candidate = BARE_EMAIL.test(trimmed) ? `mailto:${trimmed}` : `https://${trimmed}`
  }
  if (!isSafeLinkHref(candidate)) {
    return null
  }
  return new URL(candidate).href
}
