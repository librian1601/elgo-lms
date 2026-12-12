import DOMPurify from 'dompurify'
import { Marked } from 'marked'

/*
 * The only path from stored markdown or HTML to the DOM. The server sanitizes
 * HTML before storing it (platform/sanitize), but keeps markdown as written
 * and holds HTML stored before that, so everything is sanitized here too.
 */

// An allowlist of document markup. No style, class or id: author content must
// not restyle, cover or impersonate the application around it.
const ALLOWED_TAGS = [
  'a', 'abbr', 'b', 'blockquote', 'br', 'caption', 'code', 'dd', 'del', 'details', 'div', 'dl',
  'dt', 'em', 'figcaption', 'figure', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'hr', 'i', 'img', 'ins',
  'kbd', 'li', 'mark', 'ol', 'p', 'pre', 'q', 's', 'samp', 'small', 'span', 'strong', 'sub',
  'summary', 'sup', 'table', 'tbody', 'td', 'tfoot', 'th', 'thead', 'tr', 'u', 'ul', 'var',
]

const ALLOWED_ATTR = [
  'align', 'alt', 'colspan', 'dir', 'height', 'href', 'lang', 'open', 'rowspan', 'src', 'start',
  'title', 'width',
]

// A private instance, so that its hooks never affect another user of DOMPurify.
const purifier = DOMPurify(window)

purifier.addHook('afterSanitizeAttributes', (node) => {
  if (node.tagName === 'A') {
    const href = node.getAttribute('href')
    if (href !== null && !href.startsWith('#')) {
      node.setAttribute('target', '_blank')
      node.setAttribute('rel', 'noopener noreferrer nofollow')
    }
  } else if (node.tagName === 'IMG') {
    node.setAttribute('loading', 'lazy')
    node.setAttribute('referrerpolicy', 'no-referrer')
  }
})

export function sanitizeHtml(html: string): string {
  return purifier.sanitize(html, {
    ALLOWED_TAGS,
    ALLOWED_ATTR,
    ALLOW_DATA_ATTR: false,
    ALLOW_ARIA_ATTR: false,
  })
}

const markdown = new Marked({
  gfm: true,
  renderer: {
    // Form controls are not allowed, so task list boxes become characters.
    checkbox: ({ checked }) => (checked ? '☑ ' : '☐ '),
  },
})

export function markdownToSafeHtml(source: string): string {
  return sanitizeHtml(markdown.parse(source, { async: false }))
}
