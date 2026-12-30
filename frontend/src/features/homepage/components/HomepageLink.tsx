import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { parseHref } from '../utils/links.ts'

export interface HomepageLinkProps {
  readonly href: string
  readonly className?: string
  readonly children: ReactNode
}

/**
 * A link an administrator entered: inside the app, to an anchor of the page, or
 * to another site in a new tab. An address that is none of these is no link.
 */
export function HomepageLink({ href, className, children }: HomepageLinkProps) {
  const target = parseHref(href)
  if (target === null) {
    return null
  }
  if (target.kind === 'internal') {
    return (
      <Link to={target.href} className={className}>
        {children}
      </Link>
    )
  }
  if (target.kind === 'anchor') {
    return (
      <a href={target.href} className={className}>
        {children}
      </a>
    )
  }
  return (
    <a href={target.href} target="_blank" rel="noopener noreferrer" className={className}>
      {children}
    </a>
  )
}
