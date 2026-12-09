import { createContext, useContext, useLayoutEffect } from 'react'
import type { ReactNode } from 'react'

export interface ContextualSidebarRenderHelpers {
  readonly onNavigate: () => void
}

export interface ContextualSidebarConfig {
  readonly id: string
  readonly title: string
  readonly subtitle?: string
  readonly ariaLabel: string
  readonly render: (helpers: ContextualSidebarRenderHelpers) => ReactNode
}

export interface ContextualSidebarContextValue {
  readonly setSidebar: (config: ContextualSidebarConfig | null) => void
}

export const ContextualSidebarContext = createContext<ContextualSidebarContextValue | null>(null)

/**
 * Registers a contextual sidebar inside AppShell for the lifetime of the mounted layout/page.
 * Pages without a contextual sidebar (Home, Dashboard, My Courses) leave it unregistered.
 */
export function useContextualSidebar(config: ContextualSidebarConfig | null): void {
  const ctx = useContext(ContextualSidebarContext)

  useLayoutEffect(() => {
    if (ctx === null) {
      return
    }
    ctx.setSidebar(config)
    return () => {
      ctx.setSidebar(null)
    }
  }, [ctx, config])
}
